package conga

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/conga-sh/conga/internal/appname"
	"github.com/conga-sh/conga/internal/casing"
	"github.com/conga-sh/conga/internal/coerce"
	"github.com/conga-sh/conga/internal/completion"
	"github.com/conga-sh/conga/internal/completion/wire"
	"github.com/conga-sh/conga/internal/cond"
	"github.com/conga-sh/conga/internal/configdata"
	"github.com/conga-sh/conga/internal/configengine"
	"github.com/conga-sh/conga/internal/container"
	"github.com/conga-sh/conga/internal/dotenv"
	"github.com/conga-sh/conga/internal/envx"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/help"
	"github.com/conga-sh/conga/internal/pathx"
	"github.com/conga-sh/conga/internal/sentinel"
	"github.com/conga-sh/conga/internal/slicex"
	"github.com/conga-sh/conga/internal/spec"
	"github.com/conga-sh/conga/internal/termwidth"
	"github.com/conga-sh/conga/internal/tokenizer"
	"github.com/conga-sh/conga/predict"
)

const (
	// UsageSummary formats usage errors with a concise 1-2 line command syntax
	// guide followed by a hint to run --help. This is the default error display mode.
	UsageSummary UsageOnErrorMode = iota

	// UsageFull formats usage errors with the error message followed by the complete
	// command help screen, including flags, arguments, and subcommands.
	UsageFull

	// UsageHint formats usage errors with only the error message followed by a
	// single-line "Run '<command> --help' for more information." hint, without
	// syntax details.
	UsageHint

	// UsageSilence formats usage errors with only the bare error message, omitting all
	// usage instructions and help hints.
	UsageSilence
)

const (
	mapEntryErrorKey   mapEntryErrorKind = iota // key coercion failed
	mapEntryErrorValue                          // value coercion failed
)

// UsageOnErrorMode specifies how command usage and help hints are formatted
// on standard error when a user supplies invalid command-line input.
//
// When an input error violates a specific value constraint (such as range, length,
// enum, or type coercion), CONGA treats the failure as self-describing and renders
// only the specific error message to keep output readable, regardless of the
// configured mode. Syntax errors, unknown flags, and missing required inputs render
// contextual guidance according to the active mode.
type UsageOnErrorMode int

// App manages the configuration, parsing, and execution lifecycle of a
// command-line application rooted in struct T.
//
// The command struct T (or its selected subcommand) executes by implementing
// [Runner].
//
// An App is constructed with [New], configured through chained builder
// methods, and executed with [App.Run] (passing the default signal-canceling
// context to [Runner.Run]) or [App.RunContext] (passing the caller's context).
//
// An App executes once; calling [App.Run] or [App.RunContext] a second time
// panics. Builder methods must be called before execution begins.
//
// See https://docs.conga.sh/explanation/lifecycle/.
type App[T any] struct {
	appCore

	// rootTarget is the command struct instance the schema binds to: the
	// instance supplied through New, or the engine-allocated instance created
	// on the first schema build.
	rootTarget *T
}

// New returns an [App] builder for the root command struct T.
//
// Calling New[T]() without arguments is the standard pattern. CONGA manages
// the root struct lifecycle: it instantiates T, binds flags and arguments to its
// fields, and executes its [Runner.Run] method.
//
// Passing an existing root instance binds that instance instead of
// allocating a fresh one, so callers can inspect bound container
// values after execution completes.
//
// Panics:
//   - If root contains more than one pointer.
//   - If the supplied pointer is nil.
func New[T any](root ...*T) *App[T] {
	if len(root) > 1 {
		panic("conga: New accepts at most one root instance")
	}

	app := &App[T]{}
	app.applyDefaults()

	if len(root) == 1 {
		if root[0] == nil {
			panic("conga: New requires a non-nil root instance")
		}

		app.rootTarget = root[0]
		app.rootInstance = root[0]
	}

	return app
}

// Name sets the root application binary name.
//
// The configured name appears in generated usage syntax, help headers, version
// strings, and error prefixes. When omitted, CONGA falls back to the invoked binary
// name derived from os.Args[0].
func (a *App[T]) Name(name string) *App[T] {
	a.name = name

	return a
}

// Description sets the long-form application overview, rendered at the top of
// the root command's help screen below the usage header.
//
// A subcommand supplies its own long-form overview by implementing
// [DescriptionProvider], and its one-line synopsis with the summary tag.
//
// See https://docs.conga.sh/how-to/customize-help-screens/.
func (a *App[T]) Description(desc string) *App[T] {
	a.description = desc

	return a
}

// Examples sets application usage examples displayed on the root help screen.
//
// Examples appear in a dedicated "Examples:" section on --help. Indented lines
// are preserved as formatted code or command lines:
//
//	app.Examples(`  # Start server on custom port
//	  myapp --port 9000
//
//	  # Run with verbose logging
//	  myapp -v`)
//
// See https://docs.conga.sh/how-to/customize-help-screens/.
func (a *App[T]) Examples(examples string) *App[T] {
	a.examples = examples

	return a
}

// HelpFooter sets text rendered at the bottom of every help screen, after the flags,
// arguments, and subcommands. It applies to the root command and all subcommands.
//
// See https://docs.conga.sh/how-to/customize-help-screens/.
func (a *App[T]) HelpFooter(footer string) *App[T] {
	a.helpFooter = footer

	return a
}

// Deprecated marks the entire application as deprecated.
//
// Each run that reaches the command lifecycle first prints a warning containing
// the reason text to standard error. Execution continues normally; deprecation
// warnings are non-fatal. A help screen (--help) shows the same warning as a
// banner above the usage line, on standard output with the rest of the screen.
// --version and --why print no warning.
//
// Declare the deprecation with this method, not a Deprecated method on the root
// struct, which fails schema compilation. To deprecate an individual optional
// flag or subcommand, use the deprecated struct tag.
func (a *App[T]) Deprecated(reason string) *App[T] {
	a.deprecated = reason

	return a
}

// Version sets the application version string.
//
// The version renders when the user passes the built-in --version flag, when
// running a mounted [VersionCommand], or when calling [Session.Version]. The
// name shown is the configured application name, falling back to the invoked
// binary name when no name was configured with [App.Name].
//
// When omitted, CONGA falls back to the Go module version recorded in the
// binary, or "dev" when the module version is unavailable. An embedded VCS
// commit hash and timestamp are appended to the rendered summary when present.
//
// The summary line takes the form
//
//	<app> has version <version> built with <goversion>
//
// For example:
//
//	Version("2.1.0")  --version  =>  myapp has version 2.1.0 built with go1.24.0
func (a *App[T]) Version(version string) *App[T] {
	a.version = version

	return a
}

// EnvPrefix sets the default environment variable prefix for derived flag bindings.
//
// CONGA appends a trailing underscore when the prefix lacks one, so the prefix MYAPP
// becomes MYAPP_. Flags without an explicit env tag derive their variable name from the
// prefix and the uppercase flag name, with hyphens replaced by underscores. A field
// declaring an env tag uses that name verbatim and ignores any prefix:
//
//	EnvPrefix("MYAPP")  --database-url  =>  MYAPP_DATABASE_URL
//	EnvPrefix("MYAPP")  env:"PORT"      =>  PORT
//
// An envprefix tag on a subcommand replaces this prefix for its own flags. The tag
// is used as written, so it may repeat the application prefix or not:
//
//	EnvPrefix("MYAPP")  envprefix:"MYAPP_WORKER"  --concurrency  =>  MYAPP_WORKER_CONCURRENCY
//	EnvPrefix("MYAPP")  envprefix:"WORKER"        --concurrency  =>  WORKER_CONCURRENCY
//
// The prefix does not apply to a [Features] container. To bind environment
// variables for feature toggles, declare an env or envprefix tag on the container.
//
// Environment variable bindings outrank configuration file values and defaults, but
// yield to explicit command-line flags.
//
// See https://docs.conga.sh/how-to/bind-environment-variables/.
func (a *App[T]) EnvPrefix(prefix string) *App[T] {
	a.setEnvPrefix(prefix)

	return a
}

// Dotenv enables loading environment variables from .env files into the process environment.
//
// When called without arguments, Dotenv probes for .env followed by .env.local in the
// current working directory, loading both if present. When explicit paths are supplied,
// CONGA loads only the specified files in the given order.
//
// Files apply in order: a key defined in more than one file takes the value from the
// last file that defines it, so .env.local overrides .env. Variables already present
// in the process environment are never overwritten and outrank every file.
//
// Files must use KEY=VALUE syntax. Empty lines and lines starting with # are ignored;
// optional export prefixes and surrounding single or double quotes are stripped.
//
// Variables are written into the process environment through the setenv
// function configured by [App.SetenvFunc], which defaults to [os.Setenv].
//
// Dotenv files enforce a strict 16MB file size limit to prevent unbounded memory allocation.
// Files exceeding the limit or missing explicit paths cause execution to halt with an error,
// which is not a [UsageError].
//
// See https://docs.conga.sh/how-to/load-env-files/.
func (a *App[T]) Dotenv(paths ...string) *App[T] {
	a.dotenvPaths = paths
	a.dotenvLoader = dotenv.LoadWithOrigins

	return a
}

// ConfigOptions sets how CONGA discovers and merges config files. Options come
// from the [ConfigOption] constructors: [ConfigPaths], [ConfigExplicit], and
// [ConfigCascading], each declaring one resolution rule.
//
// Config files also require a registered decoder (see [App.RegisterDecoder]).
// A [Bootstrapper] may supply additional configuration programmatically via
// [Bootstrap.SetConfig], which composes with these options.
//
// See https://docs.conga.sh/how-to/manage-config-files/.
func (a *App[T]) ConfigOptions(options ...ConfigOption) *App[T] {
	a.setConfigOptions(options...)

	return a
}

// RegisterDecoder registers a decoder for a configuration file extension:
//
//	app.RegisterDecoder(".yaml", yaml.Decode)
//
// The extension is normalized automatically: leading asterisks and dots are
// stripped, whitespace is trimmed, and characters are converted to lowercase.
// For example, ".yaml", "yaml", and "*.YAML" are all equivalent.
//
// The decoder callback receives the raw file bytes and returns them as a typed
// decoder.Object, with source positions when the format exposes them (see
// [ConfigDecoder]). Registering an extension that was previously registered
// overwrites the earlier registration.
//
// Decoders for JSON, YAML, TOML, and HCL ship with CONGA in the decoder/json,
// decoder/yaml, decoder/toml, and decoder/hcl packages.
//
// See https://docs.conga.sh/reference/decoders/.
func (a *App[T]) RegisterDecoder(extension string, decoder ConfigDecoder) *App[T] {
	a.registerDecoder(extension, decoder)

	return a
}

// AllowTags adds struct tag keys that tag validation accepts.
//
// CONGA inspects all struct tags on command fields when the schema is compiled.
// Unknown tag keys (such as misspelled hlp or deflt), invalid constraint
// combinations, or tags applied to unsupported field types cause [App.Run] or
// [App.RunContext] to return a schema error.
//
// Common third-party tags (json, yaml, validate, db, and others listed in the
// package documentation) are permitted by default; register any others your
// structs carry (for example bson or a custom annotation):
//
//	type ServerCLI struct {
//		Port  conga.OptionalFlag[int]    `default:"8080" help:"Listening port" short:"p"`
//		Token conga.RequiredFlag[string] `help:"API access token" audit:"mask"`
//	}
//
//	app := conga.New[ServerCLI]().AllowTags("audit")
//
// Registered keys are ignored by the schema builder on all commands, subcommands,
// and nested structs; multiple calls append to the permitted tag set. Keys are
// matched exactly, so a misspelling of a registered key is still rejected.
func (a *App[T]) AllowTags(tags ...string) *App[T] {
	a.allowedTags = append(a.allowedTags, tags...)

	return a
}

// Predictor registers a named completion predictor for shell autocompletion.
//
// Command struct fields reference registered predictors using the predictor struct tag.
//
// Panics:
//   - If name is empty.
//   - If name matches a reserved built-in predictor name or alias (file, dirs,
//     executables, symlinks, none).
//   - If a predictor with the same name has already been registered.
//
// See https://docs.conga.sh/how-to/compute-completion-candidates/.
func (a *App[T]) Predictor(name string, predictor predict.Predictor) *App[T] {
	a.registerPredictor(name, predictor)

	return a
}

// EnableCompletion activates shell completion: script generation for Bash, Zsh,
// Fish, PowerShell, Elvish, and Nushell, plus the hidden __complete wire
// protocol. A mounted [CompletionCommand] requires it.
//
// The generated scripts and the wire protocol read the application-prefixed
// description, alias, and bare-space-flag toggles, for example
// TASK_COMPLETION_DESCRIPTIONS for an app named task. Pass
// [CompletionEnvPrefix] to override the derived prefix.
//
// See https://docs.conga.sh/how-to/enable-shell-completion/.
func (a *App[T]) EnableCompletion(opts ...CompletionOption) *App[T] {
	a.enableCompletion(opts...)

	return a
}

// DisableHelpFlag stops CONGA from injecting the built-in --help flag, freeing
// that name for your own flags. [Session.Help], error-driven usage summaries, and
// an explicit [HelpCommand] still work.
//
// See https://docs.conga.sh/reference/builtins/.
func (a *App[T]) DisableHelpFlag() *App[T] {
	a.helpDisabled = true

	return a
}

// DisableVersionFlag stops CONGA from injecting the built-in --version flag,
// freeing that name for your own flags. [Session.Version], version metadata in
// --why reports, and an explicit [VersionCommand] still work.
//
// See https://docs.conga.sh/reference/builtins/.
func (a *App[T]) DisableVersionFlag() *App[T] {
	a.versionDisabled = true

	return a
}

// HelpShortFlag assigns a short rune to the built-in --help flag, so it renders
// and parses as e.g. "-h, --help". It is opt-in because a short rune can
// collide with an application flag; a collision is rejected at schema build.
// The zero value keeps --help long-only, and the rune stays inert when
// [App.DisableHelpFlag] disables the built-in, leaving the "help" name and the
// rune free for your own flags.
//
// See https://docs.conga.sh/reference/builtins/.
func (a *App[T]) HelpShortFlag(short rune) *App[T] {
	a.helpShort = short

	return a
}

// VersionShortFlag assigns a short rune to the built-in --version flag, so it
// renders and parses as e.g. "-V, --version". It is opt-in because a short rune
// can collide with an application flag; a collision is rejected at schema build.
// The zero value keeps --version long-only, and the rune stays inert when
// [App.DisableVersionFlag] disables the built-in, leaving the "version" name
// and the rune free for your own flags.
//
// See https://docs.conga.sh/reference/builtins/.
func (a *App[T]) VersionShortFlag(short rune) *App[T] {
	a.versionShort = short

	return a
}

// EnableFeatures activates feature toggles and gated command/flag execution.
// Applications declaring a [conga.Features] container or feature struct tags
// require it.
//
// Example:
//
//	app := conga.New[CLI]().
//		EnableFeatures()
//
// See https://docs.conga.sh/how-to/gate-behind-features/.
func (a *App[T]) EnableFeatures() *App[T] {
	a.installFeatureHooks()

	return a
}

// EnableWhy activates the built-in --why flag. When passed, CONGA skips
// command execution and prints a provenance report to standard output showing
// where every flag value originated (CLI, environment, configuration file, or
// struct default).
//
// When a configuration file fails to load or binding fails, which includes a
// missing or conflicting flag, [App.Run] returns the error the run without --why
// gives, after printing the report. The report marks a flag whose value failed
// as invalid, and a flag that an unread configuration file could have set as
// unknown. For a [VersionCommand] or [CompletionCommand], App.Run prints the
// report and returns nil.
//
// An error that stops the run before there is a report, such as an unknown flag
// or a failing Bootstrap hook, is returned alone. Validators do not run.
//
// By default, [App.EnableWhy] links only the human-readable text table
// renderer, keeping the binary footprint lean and dead-code eliminating the
// RFC 8259 JSON serialization pipeline. Pass [WhyOptionJSON] to opt into
// machine-readable provenance reports:
//
//	app.EnableWhy(conga.WhyOptionJSON())
//
// See https://docs.conga.sh/how-to/inspect-value-provenance/.
func (a *App[T]) EnableWhy(opts ...WhyOption) *App[T] {
	a.enableWhy(opts...)

	return a
}

// Use mounts one or more builder bindings onto the app.
//
// Bindings are functions with signature func(*App[T]). Each runs immediately
// in the given order, registering types and predictors through the App builder
// (RegisterLocation, for example, calls [App.RegisterType] with a completion
// predictor), and nil bindings are skipped:
//
//	app.Use(network.RegisterInterface, timezone.RegisterLocation)
//
// See https://docs.conga.sh/reference/domain-types/.
func (a *App[T]) Use(bindings ...func(*App[T])) *App[T] {
	for _, binding := range bindings {
		if binding != nil {
			binding(a)
		}
	}

	return a
}

// RegisterType registers a parser and optional completion predictor
// for custom type U on the application builder.
//
// The parser, a [TypeParser], converts raw string input from flags, arguments, environment
// variables, or config files into an instance of type U. A returned error is the cause of
// the coercion failure and stays reachable through [errors.Is] and [errors.As].
//
// If type U was previously registered, the new parser and predictor overwrite the
// existing registration.
//
// Slices and maps bind element by element and entry by entry, so register the
// element, key, or value type, not the collection type. A slice or map type
// that implements [encoding.TextUnmarshaler] or [ContextAwareTextUnmarshaler]
// (such as net.IP) binds as one value through its own unmarshaler and needs no
// registration.
//
// Panics:
//   - If the receiver App is nil.
//   - If parser is nil.
//   - If U is a slice or map type.
//
// See https://docs.conga.sh/how-to/add-custom-flag-types/.
func (a *App[T]) RegisterType[U any](parser TypeParser[U], opts ...RegistrationOption) *App[T] {
	if a == nil {
		panic("conga: RegisterType requires a non-nil app")
	}

	if parser == nil {
		panic("conga: RegisterType requires a non-nil parser")
	}

	targetType := reflect.TypeFor[U]()
	wrapped := func(raw string) (any, error) {
		return parser(raw)
	}

	a.registerTypeWithOptions(targetType, wrapped, opts)

	return a
}

// RunContext executes the application lifecycle using the provided context.
//
// Resolution and binding run first: dotenv loading (if configured via
// [App.Dotenv]), tokenization, configuration file resolution, then flag and
// argument coercion from the CLI, environment, and configuration sources.
// Constraints are then enforced in this order: struct tag constraints, the leaf
// command's [Runner] contract, and domain-type [SelfValidator] checks.
//
// The lifecycle runs in five stages on the matched leaf command:
//
//  1. Validate: [Validator.Validate] hooks run top-down. A failure returns an
//     error immediately; no PreRun, Run, PostRun, or Finally hook executes,
//     because no command has been initialized yet.
//  2. PreRun: [PreRunner.PreRun] hooks run top-down to initialize resources.
//  3. Run: [Runner.Run] executes on the leaf.
//  4. PostRun: [PostRunner.PostRun] hooks run bottom-up, only after Run succeeds.
//  5. Finally: [Finalizer.Finally] hooks run bottom-up unconditionally for every
//     initialized command, receiving the halting error or nil.
//
// An error from any stage between PreRun and PostRun skips the remaining
// stages and jumps straight to Finally. When Finally hooks also fail, the run's
// error decides the outcome and the Finally errors are suppressed alongside it
// (printed by [App.Exit] and reachable via [DiagnosticOf], while [errors.Is],
// [errors.As], and [App.ExitCode] inspect the primary error only). When stages
// succeeded and one Finally hook fails, that error is returned as is. When more
// than one fails, the first becomes the primary error and the rest are
// suppressed. If a stage panics, Finally runs with a non-nil error, any hook
// errors are written to stderr, and the panic then continues.
//
// RunContext propagates the provided context to every lifecycle hook but does not
// itself poll for cancellation; a hook that observes cancellation can return
// ctx.Err(), which then flows through Finally cleanup like any other error. Standard
// streams are snapshotted when execution begins; subsequent builder mutations do not
// affect the running session.
//
// The built-in subcommands ([HelpCommand], [VersionCommand],
// [CompletionCommand]) bypass the lifecycle, so ancestor hooks never
// execute for them.
//
// Returns:
//   - nil on successful execution or when handling built-in flags (--help, --version, --why).
//     --why returns a configuration or binding error, after its report.
//   - A schema error if the struct tags or command schema are invalid.
//   - A [*UsageError] if command-line input is invalid.
//   - An error that is not a [*UsageError] if configuration or .env loading
//     fails, or if a value from the environment, a configuration file, or a
//     default tag does not bind.
//   - The error returned by [Runner.Run] or a lifecycle hook as is, or
//     ctx.Err() on cancellation. When [Finalizer.Finally] hooks also fail,
//     the run's error and the suppressed Finally errors are returned together.
//
// A returned error's Error() is line 1 alone, so callers that print or log err
// should pass it to [App.Exit], or to [DiagnosticOf] to read its origins, note,
// and hint by the chain rule, render its plain multi-line form, or log it with
// [log/slog]. [App.UsageBlock] and [App.ExitCode] give the usage block and the
// exit status [App.Exit] uses.
//
// RunContext never terminates the process; it returns every failure to the
// caller. [App.Exit] maps a returned error to an exit code.
//
// Panics:
//   - If ctx is nil.
//   - If the App has already been executed: an App instance runs exactly once.
func (a *App[T]) RunContext(ctx context.Context) error {
	a.ensureRoot()

	return a.runContext(ctx)
}

// Run executes the application, passing a default context to the command's
// [Runner.Run] method and lifecycle hooks.
//
// Under Run, a first SIGINT, SIGTERM, or SIGHUP cancels the context (unless the
// signal was ignored when Run started), and [Finalizer.Finally] runs once the
// active hook returns. A second SIGINT or SIGTERM ends the process at once, as
// SIGKILL does, unless the signal was ignored when Run started or the program
// registered its own handler for it with [os/signal.Notify]. Further hangups
// are ignored while cleanup runs.
//
// Run cancels the run on SIGHUP. A command that handles SIGHUP itself, for
// example to reload its configuration, should run under [App.RunContext] with
// its own context.
//
// On Windows, Ctrl-C and Ctrl-Break cancel the context like SIGINT, and closing
// the console, logging off, or shutting down cancel it like SIGTERM. Windows
// ends the process a few seconds after a console close, logoff, or shutdown,
// whether or not Finally has finished.
//
// For callers supplying their own context, use [App.RunContext].
//
// Returns nil on success or when a built-in flag was handled, and otherwise the
// failing error as [App.RunContext] does.
//
// Panics:
//   - If the App has already been executed: an App instance runs exactly once.
//
// See https://docs.conga.sh/explanation/lifecycle/.
func (a *App[T]) Run() error {
	a.ensureRoot()

	return a.run()
}

// Args overrides the command-line argument slice parsed by the application.
// Defaults to os.Args[1:].
//
//	app.Args([]string{"--port", "9000", "server"})
//
// See https://docs.conga.sh/how-to/test-a-command/.
func (a *App[T]) Args(args []string) *App[T] {
	a.args = args
	a.argsExplicitlySet = true

	return a
}

// UsageOnError configures how command syntax and help guidance are formatted on
// standard error when command-line input parsing or validation fails.
//
// By default, CONGA uses [UsageSummary]. See [UsageOnErrorMode] for details on
// available presentation modes.
//
// See https://docs.conga.sh/explanation/error-reporting/.
func (a *App[T]) UsageOnError(mode UsageOnErrorMode) *App[T] {
	a.usageMode = mode

	return a
}

// Stdin redirects the standard input stream reader for the application.
//
// The stream defaults to [os.Stdin]. It is passed to commands via [Session.Stdin] and
// feeds [File] and [FileContent] fields declaring the stdin tag.
//
// The stream reader is snapshotted when [App.Run] or [App.RunContext] begins; mutations
// made after execution starts do not affect the active session. Passing a nil reader
// is a no-op.
func (a *App[T]) Stdin(reader io.Reader) *App[T] {
	if reader != nil {
		a.stdin = reader
	}

	return a
}

// Stdout redirects the standard output stream writer for the application.
//
// The stream defaults to [os.Stdout]. It is passed to commands via [Session.Stdout] and
// is used by built-in help, version, and --why renderers, as well as [File] containers
// declaring the stdout tag and writing to the - path.
//
// The stream writer is snapshotted when [App.Run] or [App.RunContext] begins; mutations
// made after execution starts do not affect the active session. Passing a nil writer
// is a no-op.
func (a *App[T]) Stdout(writer io.Writer) *App[T] {
	if writer != nil {
		a.stdout = writer
	}

	return a
}

// Stderr redirects the standard error stream writer for the application.
//
// The stream defaults to [os.Stderr]. It is passed to commands via [Session.Stderr] and
// is used for diagnostics, deprecation notices, synopses and usage blocks, and [App.Exit].
//
// The stream writer is snapshotted when [App.Run] or [App.RunContext] begins; mutations
// made after execution starts do not affect the active session. Passing a nil writer
// is a no-op.
func (a *App[T]) Stderr(writer io.Writer) *App[T] {
	if writer != nil {
		a.stderr = writer
	}

	return a
}

// SetenvFunc overrides the function [App.Dotenv] calls to set environment
// variables loaded from .env files. Defaults to [os.Setenv]. Passing a nil
// function is a no-op.
//
// Pass testing.T.Setenv in tests so variables loaded from .env files are
// restored automatically when the test completes:
//
//	app := conga.New[CLI]().
//		Dotenv(envPath).
//		SetenvFunc(t.Setenv)
func (a *App[T]) SetenvFunc(setenv func(key, value string)) *App[T] {
	if setenv != nil {
		a.setenvFunc = setenv
	}

	return a
}

// ExitFunc overrides the function [App.Exit] calls to terminate the
// process. Defaults to [os.Exit]. Passing a nil handler is a no-op.
//
//	var exitCode int
//	app.ExitFunc(func(code int) { exitCode = code })
func (a *App[T]) ExitFunc(exitHandler func(code int)) *App[T] {
	if exitHandler != nil {
		a.exitFunc = exitHandler
	}

	return a
}

// Exit prints err and terminates the process with the exit status
// [App.ExitCode] returns for it, using the configured exit function (see
// [App.ExitFunc], defaults to [os.Exit]).
//
// Exit accepts the error returned by [App.Run] or [App.RunContext].
//
// All post-run cleanup ([PostRunner.PostRun] and [Finalizer.Finally] hooks)
// completes before [App.Run] returns, so Exit runs only after teardown
// finishes.
//
// Exit prints "<app>: error: " and line 1, the error's text, followed by
// indented lines in a fixed order:
//
//	tool: error: invalid duration "30" for flag --timeout
//	  from: environment variable TOOL_TIMEOUT
//	  note: accepted units: ns, us (or µs), ms, s, m, h
//
// One "from:" line names each origin, a "note:" line gives more detail on the
// issue, and a "hint:" line says what to do about it. An error supplies them
// through the [Originer], [Noter] and [Hinter] methods. Exit reads them by the
// chain rule, the same rule [DiagnosticOf] applies. For each piece the
// outermost error in the chain with a non-empty value supplies it, so a
// wrapper's own hint replaces CONGA's and the text a wrapper adds to line 1
// does not matter. An error whose text is empty prints no lines at all.
//
// An error with Unwrap() []error whose text is its members' texts joined by
// newlines (an [errors.Join] of them) prints each member on its own, with its
// own lines. A nested join is flattened, and a join that another error wraps
// prints as one error.
//
// The labels are colored when stderr is a terminal: "error:" bold red, "from:"
// and "note:" dim, "hint:" bold cyan. CONGA_COLOR (a boolean) forces color on
// or off, even when stderr is not a terminal, and outranks NO_COLOR (any
// non-empty value turns color off) and CLICOLOR=0 (off). Without any of them,
// TERM=dumb turns color off.
//
// Exit maps err as follows:
//   - A nil err exits with status 0 and no output.
//   - An internal completion failure prints its message as is and exits 2.
//   - When [App.Run]'s own signal handler caught a signal and the outermost
//     [ExitCoder] is not an author's own type (there is none, or it is an
//     [*os/exec.ExitError] or a [*UsageError]), Exit exits with 128 plus the
//     caught signal number and prints no usage block. A primary error wrapping
//     [context.Canceled] or an [*os/exec.ExitError] killed by a signal or
//     exiting 128 plus the caught signal is omitted. Any other primary error and
//     any suppressed [Finalizer.Finally] errors print as usual.
//   - A [*UsageError] exits 2 and prints the lines above, then a blank line and
//     the usage block [UsageOnErrorMode] asks for. Value errors (a value that
//     does not convert or violates a constraint) print their lines with no usage
//     block in every mode, and a missing subcommand prints the full help of its command under
//     [UsageSummary] and [UsageFull]. The block prints once, after every line,
//     and only when the [*UsageError] is the error that sets the exit code.
//   - Any other [ExitCoder] exits with its code and prints the lines. A
//     code outside 1 to 255 exits 1. An [*os/exec.ExitError] exits with the
//     child's code, or 128 plus the signal number when a signal killed the
//     child. On Windows the child's code passes through unchanged.
//   - Any other error, including configuration, .env, bootstrap, and schema
//     failures and errors returned by hooks, exits 1 and prints the lines.
//
// When [Finalizer.Finally] hooks failed alongside a primary error, each error
// prints on its own line, primary first, while only the primary error participates
// in exit-code and usage-block selection.
//
// Only the outermost [ExitCoder] in err's chain counts, so an author wrapper
// with its own ExitCode method wins over an error it wraps. In a join the first
// member with an ExitCode method sets the code. A [*UsageError] with an empty
// message still prints its usage block.
//
// See https://docs.conga.sh/explanation/error-reporting/.
func (a *App[T]) Exit(err error) {
	a.exitWith(err)
}

// ExitCode returns the exit status [App.Exit] uses for err, by the rules
// [App.Exit] lists, without printing anything or exiting. A program that
// reports errors itself exits with it:
//
//	if err := app.RunContext(ctx); err != nil {
//		slog.Error("run failed", "err", conga.DiagnosticOf(err))
//		os.Exit(app.ExitCode(err))
//	}
func (a *App[T]) ExitCode(err error) int {
	return a.exitCodeOf(err)
}

// UsageBlock returns the text [App.Exit] prints after err's lines, or "" when it
// prints none. It applies Exit's whole rule. An internal completion failure or a
// run canceled by [App.Run]'s own signal handler has no block. Otherwise the
// outermost [ExitCoder] must be a [*UsageError], and its command chain, the
// kind of failure, the App's [UsageOnErrorMode] and the App's help options
// decide the text, so a nested app's [*UsageError] returned by an outer app
// follows the outer app's mode.
//
// The text has no leading blank line and no trailing newline. Exit prints a
// blank line before it only when it printed error lines, and a newline after
// it. A program that reports errors itself does the same:
//
//	if err := app.RunContext(ctx); err != nil {
//		text := conga.DiagnosticOf(err).Render()
//		if text != "" {
//			fmt.Fprintln(os.Stderr, text)
//		}
//
//		if block := app.UsageBlock(err); block != "" {
//			if text != "" {
//				fmt.Fprintln(os.Stderr)
//			}
//
//			fmt.Fprintln(os.Stderr, block)
//		}
//
//		os.Exit(app.ExitCode(err))
//	}
//
// UsageBlock reads the App's settings at call time and leaves the App
// unchanged.
func (a *App[T]) UsageBlock(err error) string {
	return a.usageBlockOf(err)
}

// RegistrationOption configures a custom type registration on [App.RegisterType].
// [WithPredictor] is currently the only constructor.
type RegistrationOption func(*typeRegistration)

// WithPredictor attaches a shell autocompletion predictor to a registered custom type.
//
// Flags and positional arguments using this type automatically inherit the predictor
// for shell autocompletion, unless overridden by an explicit predictor struct tag.
func WithPredictor(p predict.Predictor) RegistrationOption {
	return func(r *typeRegistration) {
		r.hasPredictor = true
		r.predictor = p
	}
}

// mapEntryErrorKind identifies which side of a KEY=VALUE entry failed coercion.
type mapEntryErrorKind uint8

// mapEntryError is the root cause for typed map entry coercion failures.
type mapEntryError struct {
	key   string
	kind  mapEntryErrorKind
	cause error // inner coercion failure of the key or value
}

func (e *mapEntryError) Error() string {
	if e.cause == nil {
		panic("conga: invariant violation: mapEntryError requires a non-nil cause")
	}

	switch e.kind {
	case mapEntryErrorKey:
		return fmt.Sprintf("key %q: %s", e.key, e.cause)
	case mapEntryErrorValue:
		return fmt.Sprintf("value for key %q: %s", e.key, e.cause)
	default:
		return fmt.Sprintf("invalid map entry for key %q: %s", e.key, e.cause)
	}
}

func (e *mapEntryError) Unwrap() error {
	return e.cause
}

type typeRegistration struct {
	parser       coerce.TypeParser[any]
	hasPredictor bool
	predictor    predict.Predictor
}

// configResolution memoizes the outcome of the run's single configuration
// resolution: the loaded files, any programmatic document origins, the winning
// file source, the resolution failure (bootstrap, extraction, load, or document
// overlay), and the candidate paths probed. Document scopes stay on the stored
// configuration values rather than in this resolution summary.
type configResolution struct {
	loadedFiles     []configdata.File
	documentOrigins []string
	loadedSource    ValueSource
	err             error
	candidates      []string
	skipped         []string
	// failure is the configuration file failure behind err, when err is one.
	// It drives the --why report's failure row.
	failure *configengine.Failure
}

func (r *configResolution) loadedPaths() []string {
	if len(r.loadedFiles) == 0 {
		return nil
	}

	return slicex.Map(r.loadedFiles, func(file configdata.File) string {
		return file.Path
	})
}

func (r *configResolution) configOrigins() []string {
	if len(r.loadedFiles) == 0 && len(r.documentOrigins) == 0 {
		return nil
	}

	origins := make([]string, 0, len(r.loadedFiles)+len(r.documentOrigins))
	for _, file := range r.loadedFiles {
		origins = append(origins, file.Path)
	}

	return append(origins, r.documentOrigins...)
}

// configFiles is the file half of a configuration resolution: the loaded files
// and their source, the decoded values, the candidate paths probed, and the
// named targets skipped because a higher-precedence named source won.
type configFiles struct {
	files      []configdata.File
	data       *configdata.Data
	source     ValueSource
	candidates []string
	skipped    []string
	failure    *configengine.Failure
}

// appCore holds every non-generic configuration and execution field for an
// App, isolating engine code from per-type generic instantiation.
type appCore struct {
	name               string
	description        string
	examples           string
	helpFooter         string
	deprecated         string
	deprecationNotices []string
	version            string
	envPrefix          string
	configOptions      []ConfigOption
	configSettings     spec.ConfigSettings
	configRegistry     *configengine.Registry
	configEngine       configEngineFactory
	dotenvPaths        []string
	// dotenvLoader loads the static [App.Dotenv] paths. It is a field so the
	// dotenv subsystem stays unreferenced at link time for applications that
	// never call [App.Dotenv].
	dotenvLoader func(setenv func(key, value string), origins map[string]string, mustExist bool, paths ...string) error
	// dotenvOrigins maps each environment key loaded from a .env file to its
	// source path. It is shared across the static and bootstrap dotenv phases
	// and across invocations on the same App, so a later .env load may override
	// an earlier one while host environment keys stay protected.
	dotenvOrigins      map[string]string
	setenvFunc         func(key, value string)
	configData         *configdata.Data
	configResolution   *configResolution
	args               []string
	argsExplicitlySet  bool
	usageMode          UsageOnErrorMode
	stdout             io.Writer
	stderr             io.Writer
	stdin              io.Reader
	exitFunc           func(code int)
	allowedTags        []string
	predictors         map[string]predict.Predictor
	typeRegistry       map[reflect.Type]typeRegistration
	helpDisabled       bool
	versionDisabled    bool
	helpShort          rune
	versionShort       rune
	helpOptions        help.Options
	completionShells   []string
	completionSettings completionSettings
	// inferPredictor performs type-based predictor inference during schema
	// build. Completion installs it; nil keeps the inference machinery
	// (including its filesystem probes) unreferenced at link time.
	inferPredictor func(targetType reflect.Type, tags spec.FieldTags) *spec.PredictorSpec
	// featurePredictor builds the completion predictor for feature map keys.
	// Completion installs it; nil keeps the predictor package unreferenced when
	// completion is disabled.
	featurePredictor func(name string, values map[string][]string, descriptions map[string]string) *spec.PredictorSpec
	// configKeyCheck is the config key overlap check, installed with the config
	// engine so that other programs don't link it (see validateConfigKeys).
	configKeyCheck func(*spec.Command) error
	// The following feature hooks are method expressions: they receive the
	// executing appCore as their first argument. Nil means the subsystem is
	// disabled and unreferenced, so its packages drop at link time.
	whyHooks                   *whyHooks
	defaultPredictors          func(app *appCore)
	mountCompletion            func(app *appCore, cmd *spec.Command)
	handleCompletionInvocation func(app *appCore, ctx context.Context) error
	completionHelp             func(app *appCore, cmdChain []*spec.Command, completionValue string, withHelp bool) (bool, error)
	renderCompletionScript     func(app *appCore, cmdChain []*spec.Command, shell string) (bool, error)
	checkCompletionShell       func(cmdChain []*spec.Command, shell string) error
	featurePreparer            func(app *appCore, ctx context.Context, featureBinding featureState, invocation parsedInvocation, request builtinRequest) ([]prunedFlag, error)
	dropGatedSuggestion        func(app *appCore, err error, flagValues map[*spec.Flag][]string) error
	bootstrapGatedOff          func(app *appCore, invocation parsedInvocation, supplied bootstrapResult, chain []*spec.Command) bool
	processFeatures            func(builder any, structField reflect.StructField, fieldHandle any, classification container.Classification) error
	validateFeatures           func(root *spec.Command) error
	parseFeatureTag            func(feature string, required bool) (string, error)
	rootInstance               any
	rootCommand                *spec.Command
	executed                   bool
	initialized                bool
	caughtSignal               atomic.Int64
}

func (a *appCore) setEnvPrefix(prefix string) {
	if prefix != "" && !strings.HasSuffix(prefix, "_") {
		prefix += "_"
	}

	a.envPrefix = prefix
}

func (a *appCore) setConfigOptions(options ...ConfigOption) {
	a.configOptions = append(a.configOptions, options...)
	a.configSettings = foldConfigOptions(a.configOptions)
	a.installConfigEngine()
}

func (a *appCore) registerDecoder(extension string, decoder ConfigDecoder) {
	a.installConfigEngine()
	a.configRegistry.Register(extension, decoder)
}

func (a *appCore) registerPredictor(name string, predictor predict.Predictor) {
	a.applyDefaults()

	if name == "" {
		panic("conga: predictor name cannot be empty")
	}

	if spec.IsReservedPredictorName(name) {
		panic(fmt.Sprintf("conga: cannot register predictor %q: reserved built-in predictor name", name))
	}

	if _, exists := a.predictors[name]; exists {
		panic(fmt.Sprintf("conga: predictor %q is already registered", name))
	}

	a.predictors[name] = predictor
}

func (a *appCore) enableCompletion(opts ...CompletionOption) {
	var settings completionSettings

	for _, opt := range opts {
		if opt != nil {
			opt.applyCompletion(&settings)
		}
	}

	a.completionSettings = settings
	a.completionShells = completion.SupportedShells()
	a.installCompletionHooks()
}

func (a *appCore) enableWhy(opts ...WhyOption) {
	var settings whySettings

	for _, opt := range opts {
		if opt != nil {
			opt.applyWhy(&settings)
		}
	}

	a.installWhyRenderer(settings)
}

func (a *appCore) registerTypeWithOptions(targetType reflect.Type, parser coerce.TypeParser[any], opts []RegistrationOption) {
	rejectCollectionRegistration(targetType)

	reg := typeRegistration{
		parser: parser,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(&reg)
		}
	}

	a.registerType(targetType, reg)
}

func (a *appCore) runContext(ctx context.Context) error {
	a.applyDefaults()

	a.initDefaults()

	// Pin the wrap width so every screen this run renders shares it.
	a.helpOptions = a.resolvedHelpOptions()

	if ctx == nil {
		panic("conga: nil Context")
	}

	if a.handleCompletionInvocation != nil && a.isCompletionInvocation() {
		return a.handleCompletionInvocation(a, ctx)
	}

	if a.executed {
		panic("conga: App already executed")
	}

	a.executed = true

	if a.dotenvLoader != nil {
		if err := a.dotenvLoader(a.setenvFunc, a.dotenvOriginMap(), len(a.dotenvPaths) > 0, a.dotenvPaths...); err != nil {
			return err
		}
	}

	session, handled, err := a.prepare(ctx)
	if err != nil {
		return err
	}

	if handled {
		return nil
	}

	for _, notice := range a.deprecationNotices {
		fmt.Fprintln(session.Stderr(), notice)
	}

	return executeLifecycle(ctx, session)
}

func (a *appCore) run() error {
	ctx, stop := a.notifySignals()
	defer stop()

	return a.runContext(ctx)
}

func (a *appCore) exitWith(err error) {
	a.applyDefaults()

	code := a.exitCodeOf(err)

	if err == nil {
		a.exit(code)

		return
	}

	if completionErr, ok := errors.AsType[*completionError](err); ok {
		fmt.Fprintln(a.stderr, completionErr)
		a.exit(code)

		return
	}

	coder, _ := errors.AsType[ExitCoder](err)
	sig := int(a.caughtSignal.Load())
	text := writeErrorMembers(a.stderr, a.name, exitMembers(err, sig, coder))

	if block := a.usageBlockOf(err); block != "" {
		if text != "" {
			fmt.Fprintln(a.stderr)
		}

		fmt.Fprintln(a.stderr, block)
	}

	a.exit(code)
}

func (a *appCore) exitCodeOf(err error) int {
	if err == nil {
		return 0
	}

	if completionErr, ok := errors.AsType[*completionError](err); ok {
		return completionErr.ExitCode()
	}

	coder, hasCoder := errors.AsType[ExitCoder](err)
	if sig := int(a.caughtSignal.Load()); sig != 0 && !isAuthorExitCoder(coder) {
		return 128 + sig
	}

	if !hasCoder {
		return 1
	}

	return exitCodeOf(coder)
}

func (a *appCore) usageBlockOf(err error) string {
	if err == nil {
		return ""
	}

	if _, ok := errors.AsType[*completionError](err); ok {
		return ""
	}

	if a.caughtSignal.Load() != 0 {
		return ""
	}

	coder, ok := errors.AsType[ExitCoder](err)
	if !ok {
		return ""
	}

	usage, ok := coder.(*UsageError)
	if !ok || usage.shape == usageShapeLineOnly || len(usage.cmdChain) == 0 {
		return ""
	}

	return a.usageBlockText(usage, a.resolvedHelpOptions())
}

// dotenvOriginMap returns the App's shared dotenv origins map, allocating it on
// first use.
func (a *appCore) dotenvOriginMap() map[string]string {
	if a.dotenvOrigins == nil {
		a.dotenvOrigins = make(map[string]string)
	}

	return a.dotenvOrigins
}

// installConfigEngine lazily creates the decoder registry and installs the
// resolution engine factory. It is called exclusively from the config builder
// methods, so minimal applications never reference the engine package.
func (a *appCore) installConfigEngine() {
	if a.configRegistry == nil {
		a.configRegistry = configengine.NewRegistry()
	}

	a.configKeyCheck = spec.ValidateConfigKeyOverlaps

	if a.configEngine == nil {
		a.configEngine = engineConfigResolver
	}
}

// configurationView returns the installed engine view, or the zero view when
// the application is not config-capable.
func (a *appCore) configurationView(cmd *spec.Command) configView {
	if a.configEngine == nil {
		return emptyConfigView{envPrefix: a.envPrefix}
	}

	return a.configEngine(a.name, a.envPrefix, a.configRegistry, cmd)
}

func (a *appCore) completeForShell(ctx context.Context, targetShell string, args []string) (predict.Result, string) {
	a.initDefaults()

	// Completion shares the normal run's environment view: .env files load
	// before resolution so env-sourced values (including feature gates) are
	// visible to candidate generation. Failures are tolerated: completion is
	// an observation, and the real run surfaces the error through the regular
	// pipeline (matching the tolerated bootstrap failures below).
	if a.dotenvLoader != nil {
		//nolint:errcheck // completion tolerates dotenv failures like bootstrap failures
		_ = a.dotenvLoader(a.setenvFunc, a.dotenvOriginMap(), len(a.dotenvPaths) > 0, a.dotenvPaths...)
	}

	cmd, err := a.buildSpec()
	if err != nil {
		return predict.None().Invoke(predict.Context{}), ""
	}

	targetShell = cond.SetOrDefaultFunc(targetShell, detectShell)

	completionSession := completion.NewSession(targetShell, cmd.CompletionEnvPrefix)

	patchedArgs, err := completionSession.Patch(args)
	if errors.Is(err, sentinel.ErrRedirectTarget) {
		// A redirect target ("cloudctl deploy > <cursor>") completes
		// filenames in the shell. Falling back to the raw arguments would
		// leak subcommand candidates, so short-circuit with the zero-candidate
		// framing, which the bash driver renders as the default directive
		// (docs/completion-wire-protocol.md §8). Other patch errors keep the
		// pass-through behavior below.
		invoked := predict.None().Invoke(predict.Context{})

		return invoked, completionSession.Format("", invoked)
	}

	normArgs := cond.If(err == nil && len(patchedArgs) > 0, patchedArgs, args)
	if len(normArgs) == 0 {
		normArgs = []string{""}
	}

	route, line := spec.ParseTokens(cmd, tokenizer.Tokenize(normArgs[:len(normArgs)-1]))

	invocation := parsedInvocation{
		root:       cmd,
		leaf:       route.Leaf(),
		cmdChain:   route.Chain,
		flagValues: line.Flags,
		posTokens:  line.Positionals,
		dashTokens: line.Dash,
		rawTokens:  line.Raw,
	}

	// Bootstrap runs as an observation: bind bootstrap fields tolerantly, run
	// the Bootstrapper hooks above the first gated-off command, then restore
	// container snapshots before candidate generation. Errors are tolerated
	// because the real run surfaces them.
	bootResult := a.runBootstrap(ctx, configRequest{
		invocation:        invocation,
		tolerateBootstrap: true,
	})
	if bootResult.restore != nil {
		bootResult.restore()
	}

	if a.featurePreparer != nil {
		if featureBinding := featureStateOfCommand(cmd); featureBinding != nil {
			configData := a.lenientConfigData(invocation, bootResult, cmd)

			featureBinding.pruneForCompletion(cmd, line.Flags, &bindingState{
				ConfigData:            configData,
				TypeParsers:           a.collectTypeParsers(),
				TolerateFeatureErrors: true,
			})
		}
	}

	opts := spec.CompleteOptions{
		RegisteredPredictors: a.predictors,
	}

	invoked := spec.Complete(cmd, normArgs, opts)
	toComplete := normArgs[len(normArgs)-1]

	formatted := completionSession.Format(toComplete, invoked)

	return invoked, formatted
}

// lenientConfigData loads the configuration data that resolves gates without
// reporting errors: to prune completion candidates and to decide whether a
// Bootstrap hook runs. A document supplied by the bootstrap phase is overlaid
// onto the file-based tier; a bootstrap or overlay failure discards the data
// entirely.
func (a *appCore) lenientConfigData(invocation parsedInvocation, bootResult bootstrapResult, cmd *spec.Command) *configdata.Data {
	configData := a.loadLenientConfigData(invocation)

	if !bootResult.configSet {
		return configData
	}

	if configData == nil {
		configData = configdata.New()
	}

	if bootResult.err != nil {
		return nil
	}

	if _, err := overlayBootstrapDocument(bootResult, cmd, configData); err != nil {
		return nil
	}

	return configData
}

// loadLenientConfigData resolves the file-based configuration tier, returning
// nil when it does not load.
func (a *appCore) loadLenientConfigData(invocation parsedInvocation) *configdata.Data {
	if a.configEngine == nil {
		return nil
	}

	flagTargets, err := flagConfigTargets(invocation.root, invocation.flagValues)
	if err != nil {
		return nil
	}

	_, values, _, err := a.configurationView(invocation.root).Resolve(flagTargets, invocation.root)
	if err != nil {
		return nil
	}

	return values
}

// applyDefaults installs the engine defaults a fresh App starts from: the
// standard process streams, the process exit function, and the internal
// registries. It is idempotent; New calls it eagerly and the execution entry
// points call it again, so a zero-value App behaves like New[T]().
func (a *appCore) applyDefaults() {
	if a.initialized {
		return
	}

	a.initialized = true

	if a.stdout == nil {
		a.stdout = os.Stdout
	}

	if a.stderr == nil {
		a.stderr = os.Stderr
	}

	if a.stdin == nil {
		a.stdin = os.Stdin
	}

	if a.exitFunc == nil {
		a.exitFunc = os.Exit
	}

	if a.predictors == nil {
		a.predictors = make(map[string]predict.Predictor)
	}

	if a.configData == nil {
		a.configData = configdata.New()
	}

	if a.typeRegistry == nil {
		a.typeRegistry = make(map[reflect.Type]typeRegistration)
	}
}

func (a *appCore) initDefaults() {
	a.name = cond.SetOrDefaultFunc(a.name, getAppName)

	if !a.argsExplicitlySet {
		if len(os.Args) > 1 {
			a.args = os.Args[1:]
		} else {
			a.args = []string{}
		}
	}
}

// resolvedHelpOptions returns a copy of the help options with the wrap width
// resolved, leaving the App unchanged. A COLUMNS override wins. Otherwise the
// configured stdout ([os.Stdout] when none is set yet) is probed when it is a
// terminal, and otherwise the engine default width applies.
func (a *appCore) resolvedHelpOptions() help.Options {
	var stdoutFile *os.File
	if file, ok := cmp.Or[io.Writer](a.stdout, os.Stdout).(*os.File); ok {
		stdoutFile = file
	}

	options := a.helpOptions
	options.Width = termwidth.Resolve(stdoutFile)

	return options
}

func (a *appCore) initDefaultPredictors() {
	if _, ok := a.predictors["shell"]; !ok {
		items := slicex.Map(completion.ShellDescriptions(), func(info completion.ShellInfo) predict.Item {
			return predict.NewItem(info.Name, info.Description)
		})

		a.predictors["shell"] = predict.Items(items...)
	}
}

func (a *appCore) registerType(targetType reflect.Type, reg typeRegistration) {
	if a.typeRegistry == nil {
		a.typeRegistry = make(map[reflect.Type]typeRegistration)
	}

	a.typeRegistry[targetType] = reg
}

func (a *appCore) collectTypeParsers() coerce.Registry {
	if len(a.typeRegistry) == 0 {
		return nil
	}

	parsers := make(coerce.Registry, len(a.typeRegistry))
	for registeredType, registration := range a.typeRegistry {
		parsers[registeredType] = registration.parser
	}

	return parsers
}

func (a *appCore) collectTypePredictors() map[reflect.Type]predict.Predictor {
	if len(a.typeRegistry) == 0 {
		return nil
	}

	predictors := make(map[reflect.Type]predict.Predictor)

	for registeredType, registration := range a.typeRegistry {
		if registration.hasPredictor {
			predictors[registeredType] = registration.predictor
		}
	}

	if len(predictors) == 0 {
		return nil
	}

	return predictors
}

// validateConfigKeys runs the config key overlap check for an app with a config
// engine, or with a ConfigFile field, which gets the check even without an
// engine.
func (a *appCore) validateConfigKeys(cmd *spec.Command) error {
	if a.configKeyCheck != nil {
		return a.configKeyCheck(cmd)
	}

	if cmd.ConfigFileFlag == nil {
		return nil
	}

	if handle, ok := cmd.ConfigFileFlag.Handle.(configKeyValidator); ok {
		return handle.validateConfigKeys(cmd)
	}

	return nil
}

func (a *appCore) buildSpec() (*spec.Command, error) {
	if a.defaultPredictors != nil {
		a.defaultPredictors(a)
	}

	decoderExtensions := a.configRegistry.Extensions()

	typeParsers := a.collectTypeParsers()

	opts := spec.Options{
		AllowedTags:          a.allowedTags,
		RegisteredPredictors: a.predictors,
		TypePredictors:       a.collectTypePredictors(),
		ClassifyContainer:    classifyContainer,
		IsContainerType:      isContainerType,
		IsBootstrapper:       isBootstrapper,
		ReadsWhileParsing:    readsWhileParsing,
		IsPathType:           isPathType,
		IsRunner:             isRunner,
		ValidateCommandHooks: validateCommandHooks,
		ConfigDecoders:       decoderExtensions,
		ConfigFilePatterns: slicex.Map(decoderExtensions, func(extension string) string {
			return "*" + extension
		}),
		ConfigSettings:            a.configSettings,
		ValidateConfigKeys:        a.validateConfigKeys,
		DisableHelp:               a.helpDisabled,
		DisableVersion:            a.versionDisabled,
		HelpShort:                 a.helpShort,
		VersionShort:              a.versionShort,
		DisableWhy:                a.whyHooks == nil,
		WhyJSONEnabled:            a.whyHooks != nil && a.whyHooks.jsonFormatter != nil,
		DisableCompletion:         a.mountCompletion == nil,
		CompletionShells:          a.completionShells,
		InferPredictor:            a.inferPredictor,
		FeaturePredictor:          a.featurePredictor,
		ValidateTextRangeBound:    validateTextRangeBound,
		ValidateTagValue:          tagValueValidator(typeParsers),
		ValidateValueType:         valueTypeValidator(typeParsers),
		HasTypeParser:             typeParserLookup(typeParsers),
		EnvPrefix:                 a.envPrefix,
		ProcessFeatures:           a.processFeatures,
		ValidateFeatureReferences: a.validateFeatures,
		ParseFeatureTag:           a.parseFeatureTag,
	}

	cmd, err := spec.Build(a.rootInstance, a.name, opts)
	if err != nil {
		return nil, err
	}

	if a.mountCompletion != nil {
		envPrefix, err := a.resolvedCompletionEnvPrefix()
		if err != nil {
			return nil, err
		}

		cmd.CompletionEnvPrefix = envPrefix
		a.mountCompletion(a, cmd)
	}

	if a.description != "" {
		cmd.Description = strings.TrimSpace(a.description)
	}

	if a.examples != "" {
		cmd.Examples = strings.TrimSpace(a.examples)
	}

	if a.helpFooter != "" {
		cmd.HelpFooter = a.helpFooter
	}

	if a.deprecated != "" {
		cmd.Deprecated = a.deprecated
	}

	if a.version != "" {
		cmd.Version = a.version
	}

	a.rootCommand = cmd

	return cmd, nil
}

// resolvedCompletionEnvPrefix returns the normalized environment-variable
// prefix naming the completion sideband toggles: the explicit
// [CompletionEnvPrefix] option when set, otherwise the application name
// (which always resolves to the invoked binary name or "app"). The prefix
// carries a trailing underscore so callers concatenate the variable suffix
// directly. POSIX shells cannot assign a variable name that begins with a
// digit: a derived prefix in that shape gains a leading underscore (an
// application named 7z reads _7Z_COMPLETION_DESCRIPTIONS), while an explicit
// [CompletionEnvPrefix] value in that shape is rejected as an author mistake.
func (a *appCore) resolvedCompletionEnvPrefix() (string, error) {
	prefix := a.completionSettings.envPrefix
	explicit := prefix != ""

	if !explicit {
		prefix = cond.SetOrDefaultFunc(a.name, getAppName)
	}

	normalized := casing.UpperSnake(prefix)
	normalized = strings.Map(func(r rune) rune {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			return r
		}

		return -1
	}, normalized)

	normalized = strings.Trim(normalized, "_")
	if normalized == "" {
		normalized = "APP"
	} else if normalized[0] >= '0' && normalized[0] <= '9' {
		if explicit {
			return "", spec.CompletionEnvPrefixError(normalized + "_")
		}

		normalized = "_" + normalized
	}

	return normalized + "_", nil
}

func (a *appCore) mountCompletionSubcommand(cmd *spec.Command) {
	if cmd.HasCompletionCommand() {
		return
	}

	if cmd.HasUserSubcommands() {
		compCmd := spec.NewCompletionCommand("completion", spec.DefaultCompletionCommandHelp, &CompletionCommand{}, nil, false, a.completionShells)
		compCmd.InheritBuiltinVisibilityFrom(cmd)
		cmd.Subcommands = append(cmd.Subcommands, compCmd)
	}
}

// prepareFeatures resolves feature gating before builtin rendering: it resolves
// configuration, binds and materializes the feature map, prunes inactive flags
// and subcommands, and rejects a gated flag supplied on the command line (a
// usage error even under --help, symmetric with a gated subcommand). The help
// command counts as its flag; version and completion commands count as theirs
// unless --why is given.
// A lone --version or version command skips configuration. Gated input is not
// rejected then, or while configuration does not resolve. It returns the pruned
// flags.
func (a *appCore) prepareFeatures(ctx context.Context, featureBinding featureState, invocation parsedInvocation, request builtinRequest) ([]prunedFlag, error) {
	var configOrigins []string

	continuation := false

	// A built-in command counts as its flag, so that a broken configuration
	// cannot stop it either. --why is excluded for version and completion
	// because its report shows that configuration.
	request.hasHelp = request.hasHelp || invocation.leaf.IsHelpCmd

	if !request.hasWhy {
		request.hasVersion = request.hasVersion || invocation.leaf.IsVersionCmd
		request.hasCompletion = request.hasCompletion || invocation.leaf.IsCompletionCmd
	}

	if !request.versionOnly() {
		resolution := a.resolveConfig(ctx, configRequest{
			invocation:        invocation,
			tolerateBootstrap: request.toleratesFeatureErrors(),
		})
		configOrigins = resolution.configOrigins()

		if !request.toleratesConfigErrors() {
			if err := resolution.err; err != nil {
				return nil, err
			}
		}

		continuation = a.whyContinuesPastConfigFailure(request.hasWhy && !request.hasHelp)
	}

	// A --why report over a failed configuration file binds without the
	// partial configuration data. a.configData keeps it for every other
	// consumer (help and completion feature gating included).
	configData := a.configData

	if continuation {
		configData = nil
	}

	featureBindingState := &bindingState{
		ConfigData:            configData,
		ConfigOrigins:         configOrigins,
		DotenvOrigins:         a.dotenvOrigins,
		TypeParsers:           a.collectTypeParsers(),
		TolerateFeatureErrors: request.toleratesFeatureErrors(),
		WantMapProvenance:     true,
		GatesIncomplete:       request.versionOnly() || a.configResolution != nil && a.configResolution.err != nil,
	}

	pruned, err := featureBinding.resolveFeatures(invocation.root, invocation.cmdChain, invocation.flagValues, featureBindingState)
	if err != nil && a.configResolution != nil && a.configResolution.err != nil {
		// The run stops at the bootstrap or configuration failure before it
		// reads features.
		return nil, a.configResolution.err
	}

	return pruned, err
}

// clearGatedSuggestion clears the "did you mean" hint of an unknown-flag or
// unknown-command error when the suggested flag or subcommand is gated off, so
// the hint never points at a member the run would reject (#161). The parser
// and router suggest before features resolve, so the gates are resolved here
// leniently, as completion does: defaults, environment, configuration, and the
// command-line flags in flagValues. Bootstrap does not run on this path. When
// configuration fails to resolve, the original error and its hint are kept.
func (a *appCore) clearGatedSuggestion(err error, flagValues map[*spec.Flag][]string) error {
	unknown, ok := errors.AsType[*UsageError](err)
	if !ok || unknown.suggestion == "" || len(unknown.cmdChain) == 0 {
		return err
	}

	root := unknown.cmdChain[0]
	if featureStateOfCommand(root) == nil {
		return err
	}

	if unknown.suggestionFeature == "" {
		return err
	}

	var configData *configdata.Data

	if a.configEngine != nil {
		flagTargets, targetErr := flagConfigTargets(root, flagValues)
		if targetErr != nil {
			return err
		}

		_, values, _, resolveErr := a.configurationView(root).Resolve(flagTargets, root)
		if resolveErr != nil {
			return err
		}

		configData = values
	}

	binding := &bindingState{
		ConfigData:            configData,
		TypeParsers:           a.collectTypeParsers(),
		TolerateFeatureErrors: true,
	}

	gates := completionFeatureGates(root, flagValues, binding)
	if spec.MatchFeature(unknown.suggestionFeature, gates) {
		return err
	}

	cleared := *unknown
	cleared.suggestion = ""
	cleared.suggestionFeature = ""

	return &cleared
}

// gatedOffBeforeBootstrap reports whether a feature gate in chain, the selected
// path down to a command whose Bootstrap hook is about to run, is off. It
// resolves the gates leniently, as completion does, from the sources available
// at this point, including the document supplied by the hooks above.
func (a *appCore) gatedOffBeforeBootstrap(invocation parsedInvocation, supplied bootstrapResult, chain []*spec.Command) bool {
	gated := func(cmd *spec.Command) bool { return cmd.Feature != "" }
	if !slices.ContainsFunc(chain, gated) {
		return false
	}

	binding := &bindingState{
		ConfigData:            a.lenientConfigData(invocation, supplied, invocation.root),
		TypeParsers:           a.collectTypeParsers(),
		TolerateFeatureErrors: true,
	}
	gates := completionFeatureGates(invocation.root, invocation.flagValues, binding)

	return validateSubcommandFeatures(chain, gates) != nil
}

func (a *appCore) prepareNonBuiltinExecution(ctx context.Context, session *Session, invocation parsedInvocation, featureBinding featureState, prunedFlags []prunedFlag, whyReport bool) error {
	resolution := a.resolveConfig(ctx, configRequest{invocation: invocation})
	if session != nil {
		session.candidateFiles = resolution.candidates
		session.skippedFiles = resolution.skipped
		session.loadedFiles = resolution.loadedPaths()
		session.documentOrigins = resolution.documentOrigins
	}

	// A --why report over a failed configuration file continues binding with
	// no configuration data (and no pruned-config rejection, which reads the
	// partial data). A later binding failure does not replace the kept one.
	continuation := a.whyContinuesPastConfigFailure(whyReport)

	if err := resolution.err; err != nil && !continuation {
		return err
	}

	failures := session.whyFailures
	configData := a.configData

	var configErr error

	if continuation {
		configData, configErr = nil, resolution.err
	} else {
		configErr = a.rejectPrunedFeatureConfig(featureBinding, prunedFlags)
	}

	if err := failures.keep(configErr); err != nil {
		return err
	}

	state := &bindingState{
		Session:           session,
		WantMapProvenance: a.whyHooks != nil,
		ConfigData:        configData,
		ConfigOrigins:     resolution.configOrigins(),
		DotenvOrigins:     a.dotenvOrigins,
		TypeParsers:       a.collectTypeParsers(),
		Stdin:             session.stdin,
		Stdout:            session.stdout,
		StdinClaim:        &session.stdinClaim,
		Failures:          failures,
	}

	err := resolveFlags(invocation.cmdChain, invocation.flagValues, state)
	session.flagOrigins = state.Origins

	if err != nil {
		return err
	}

	if cmd := invocation.root; cmd.ConfigFileFlag != nil && !flagStateOf(cmd.ConfigFileFlag.Handle).IsSet() {
		if paths := resolution.loadedPaths(); len(paths) > 0 {
			flagStateOf(cmd.ConfigFileFlag.Handle).setValue(paths, resolution.loadedSource, strings.Join(paths, ", "))
		}
	}

	a.collectDeprecationNotices(invocation.cmdChain)

	if err := validateFlagValueConstraints(invocation.cmdChain, state); err != nil {
		return err
	}

	err = validateFlagGroupConstraints(invocation.cmdChain, flagGroupNaming{
		spellings: invocation.flagSpellings,
		origins:   state.Origins,
	})
	if err := failures.keep(err); err != nil {
		return err
	}

	// Missing inputs come last, so an invalid or conflicting flag value
	// fails before a missing input.
	return failures.keep(missingInputsError(invocation.cmdChain, invocation.posTokens))
}

// rejectPrunedFeatureConfig rejects configuration keys for flags a disabled
// feature pruned, when the app gates flags behind features.
func (a *appCore) rejectPrunedFeatureConfig(featureBinding featureState, prunedFlags []prunedFlag) error {
	if a.featurePreparer == nil || featureBinding == nil {
		return nil
	}

	return featureBinding.rejectPrunedConfig(prunedFlags, a.configData)
}

func (a *appCore) prepare(ctx context.Context) (*Session, bool, error) {
	cmd, err := a.buildSpec()
	if err != nil {
		return nil, false, err
	}

	tokens := tokenizer.Tokenize(a.args)

	route, line := spec.ParseTokens(cmd, tokens)
	cmdChain, leaf := route.Chain, route.Leaf()
	markChainSelected(cmdChain)

	if helpCommand, ok := getCmdTarget(leaf).(*HelpCommand); ok && route.Help {
		helpCommand.path = route.HelpPath
	}

	err = checkLine(&route, &line)
	if leaf.IsCompletionCmd {
		bindCompletionCommandShell(leaf, line.Positionals[line.LeadingOperands:])
	}

	if err != nil {
		err = commandLineError(cmdChain, err)

		if a.dropGatedSuggestion != nil {
			err = a.dropGatedSuggestion(a, err, line.Flags)
		}

		return nil, false, err
	}

	// The session is born before value binding so the whole decode pipeline
	// (config resolution, flag and argument coercion) reads engine state
	// (the standard streams) from one consistent run context.
	session := &Session{
		root:        getCmdTarget(cmdChain[0]),
		stdout:      a.stdout,
		stderr:      a.stderr,
		stdin:       a.stdin,
		cmdChain:    cmdChain,
		appName:     a.name,
		appVersion:  a.version,
		helpOptions: a.helpOptions,
	}

	if a.whyHooks != nil {
		a.whyHooks.bindSession(session)
	}

	invocation := parsedInvocation{
		root:            cmd,
		leaf:            leaf,
		cmdChain:        cmdChain,
		flagValues:      line.Flags,
		flagSpellings:   line.Spellings,
		posTokens:       line.Positionals,
		leadingOperands: line.LeadingOperands,
		dashTokens:      line.Dash,
		rawTokens:       line.Raw,
	}

	handled, err := a.bindInvocation(ctx, session, invocation)
	if err != nil {
		return nil, false, commandLineError(cmdChain, err)
	}

	if handled {
		return nil, true, nil
	}

	return session, false, nil
}

// bindInvocation binds every value the invocation uses, from the command line,
// the environment, configuration files, and defaults, handles a built-in
// request, and runs the validators. It reports whether a built-in request
// handled the run. Failures come back as the binder reported them. prepare
// reports those from the command line as a [UsageError].
func (a *appCore) bindInvocation(ctx context.Context, session *Session, invocation parsedInvocation) (bool, error) {
	request := scanBuiltinRequest(invocation.flagValues)
	if invocation.leaf.IsHelpCmd {
		request.hasWhy = false
	}

	if request.hasWhy && a.whyHooks != nil {
		session.whyFailures = &reportFailures{}
	}

	featureBinding, prunedFlags, err := a.resolveFeatureState(ctx, invocation, request)
	if err != nil {
		return false, err
	}

	// Featureless applications defer configuration resolution below builtin
	// detection, so help and version never pay configuration I/O or fail on
	// resolution errors (e.g. a missing env-sourced config path). --why is not
	// exempt: it runs the regular binding pipeline, so it resolves
	// configuration and surfaces resolution, coercion, and feature errors.
	if handled, err := a.handleBuiltinRequest(session, request, invocation.flagValues); handled || err != nil {
		return handled, err
	}

	// A branch declares no arguments, so an operand typed before the command name
	// belongs to no command.
	if invocation.leadingOperands > 0 {
		return false, handleUnexpectedPositional(invocation.cmdChain, invocation.posTokens[0])
	}

	if request.hasWhy {
		if err := a.checkBuiltinOperands(invocation, request); err != nil {
			return false, err
		}
	}

	if a.shouldPrepareNonBuiltinExecution(invocation.leaf, request) {
		if err := a.prepareNonBuiltinExecution(ctx, session, invocation, featureBinding, prunedFlags, request.hasWhy); err != nil {
			return false, err
		}
	}

	if request.hasWhy && a.whyHooks != nil {
		return a.handleWhyRequest(session, invocation, request)
	}

	if err := a.bindArguments(session, invocation); err != nil {
		return false, err
	}

	bindSpecialArgs(invocation.leaf, invocation.dashTokens, invocation.rawTokens)

	return false, a.validateExecution(ctx, session, invocation.leaf, invocation.cmdChain)
}

// bindArguments binds invocation's positional arguments. The help and completion
// commands read their own operands, so theirs are only counted.
func (a *appCore) bindArguments(session *Session, invocation parsedInvocation) error {
	if invocation.leaf.IsHelpCmd || invocation.leaf.IsCompletionCmd {
		return validateBuiltinCommandOperands(invocation)
	}

	return a.argResolver(session, invocation).resolve(invocation.leaf, invocation.posTokens)
}

// checkBuiltinOperands rejects, before the --why report, the operands that a
// built-in command or --completion rejects in a run of its own.
func (a *appCore) checkBuiltinOperands(invocation parsedInvocation, request builtinRequest) error {
	shell := request.completionValue

	switch leaf := invocation.leaf; {
	case leaf.IsCompletionCmd:
		if err := validateBuiltinCommandOperands(invocation); err != nil {
			return err
		}

		if command, ok := getCmdTarget(leaf).(*CompletionCommand); ok {
			shell = command.shell
		}
	case leaf.IsBuiltin():
		if err := rejectUnusedArguments(invocation); err != nil {
			return err
		}
	}

	// Only an app with completion enabled can name a shell.
	if shell == "" {
		return nil
	}

	return a.checkCompletionShell(invocation.cmdChain, shell)
}

// handleWhyRequest renders the --why report and returns the first failure that
// configuration loading or binding gave, if any. Arguments bind only when
// nothing has failed yet, as in the run, so a failed line never waits for
// standard input. An argument no command declares returns its error with no
// report. A built-in command's own run binds nothing, so its report returns no
// binding error.
func (a *appCore) handleWhyRequest(session *Session, invocation parsedInvocation, request builtinRequest) (bool, error) {
	failures := session.whyFailures

	if !invocation.leaf.IsBuiltin() && failures.first == nil {
		unused, err := a.argResolver(session, invocation).bindAll(invocation.leaf, invocation.posTokens)
		if err == nil && len(unused) > 0 {
			return false, handleUnexpectedPositional(invocation.cmdChain, unused[0])
		}

		failures.first = err
	}

	a.whyHooks.render(session, request.whyValue)

	if invocation.leaf.IsBuiltin() {
		return true, nil
	}

	return true, failures.first
}

// argResolver returns the resolver that binds invocation's arguments.
func (a *appCore) argResolver(session *Session, invocation parsedInvocation) argResolver {
	return argResolver{
		cmdChain: invocation.cmdChain,
		state: &bindingState{
			TypeParsers: a.collectTypeParsers(),
			Stdin:       session.stdin,
			Stdout:      session.stdout,
			StdinClaim:  &session.stdinClaim,
		},
	}
}

// shouldPrepareNonBuiltinExecution reports whether the regular binding
// pipeline runs for this invocation. Built-in commands skip it, except when
// --why needs the bound containers to render a complete provenance report.
func (a *appCore) shouldPrepareNonBuiltinExecution(leaf *spec.Command, request builtinRequest) bool {
	return !leaf.IsBuiltin() || (request.hasWhy && a.whyHooks != nil)
}

func (a *appCore) validateExecution(ctx context.Context, session *Session, leaf *spec.Command, cmdChain []*spec.Command) error {
	if err := validateRunnableContract(leaf, cmdChain); err != nil {
		return err
	}

	if !leaf.IsBuiltin() {
		if err := validateCustomValues(ctx, cmdChain, session); err != nil {
			return err
		}
	}

	return runValidators(ctx, session, cmdChain)
}

func (a *appCore) resolveFeatureState(ctx context.Context, invocation parsedInvocation, request builtinRequest) (featureState, []prunedFlag, error) {
	if a.featurePreparer == nil {
		return nil, nil, nil
	}

	featureBinding := featureStateOfCommand(invocation.root)
	if featureBinding == nil {
		return nil, nil, nil
	}

	pruned, err := a.featurePreparer(a, ctx, featureBinding, invocation, request)
	if err != nil {
		return nil, nil, err
	}

	return featureBinding, pruned, nil
}

// handleBuiltinRequest renders a built-in flag request, and otherwise binds
// the version command's --json value when the routed leaf is the version
// command. The value is coerced only after the built-in flags render, so
// --help wins over a bad --json value as everywhere else.
func (a *appCore) handleBuiltinRequest(session *Session, request builtinRequest, flagValues map[*spec.Flag][]string) (bool, error) {
	if handled, err := a.handleBuiltinFlags(session, request); handled || err != nil {
		return handled, err
	}

	leaf := session.cmdChain[len(session.cmdChain)-1]
	if !leaf.IsVersionCmd {
		return false, nil
	}

	return false, bindVersionCommandJSON(leaf, flagValues)
}

func (a *appCore) handleBuiltinFlags(session *Session, request builtinRequest) (bool, error) {
	cmdChain := session.cmdChain

	if handled, err := a.handleCompletionBuiltin(session, request); handled || err != nil {
		return handled, err
	}

	if request.hasHelp {
		fmt.Fprintln(a.stdout, session.Help())

		return true, nil
	}

	if request.hasVersion {
		a.renderVersionBuiltin()

		return true, nil
	}

	// Completion script generation (e.g. app --completion zsh)
	if !request.hasWhy && request.hasCompletion && request.completionValue != "" && a.renderCompletionScript != nil {
		return a.renderCompletionScript(a, cmdChain, request.completionValue)
	}

	return false, nil
}

func (a *appCore) handleCompletionBuiltin(session *Session, request builtinRequest) (bool, error) {
	cmdChain := session.cmdChain

	// Completion flag + --help (e.g. app --completion zsh --help or app --completion --help)
	if request.hasCompletion && request.hasHelp && a.completionHelp != nil {
		return a.completionHelp(a, cmdChain, request.completionValue, true)
	}

	// Bare completion flag (e.g. app --completion)
	if request.hasCompletion && request.completionValue == "" && a.completionHelp != nil {
		return a.completionHelp(a, cmdChain, "", false)
	}

	return false, nil
}

// renderVersionBuiltin prints the version summary to stdout under the
// configured application name, falling back to the invoked binary name when no
// name was configured.
func (a *appCore) renderVersionBuiltin() {
	appName := cond.SetOrDefaultFunc(a.name, getAppName)

	fmt.Fprintln(a.stdout, help.VersionSummary(appName, a.version))
}

// renderCompletionHelp renders the completion help screen: the per-shell
// screen for --completion <shell> --help, or the generic screen for a bare
// --completion.
func (a *appCore) renderCompletionHelp(cmdChain []*spec.Command, completionValue string, withHelp bool) (bool, error) {
	var compCmd *spec.Command

	if withHelp {
		builtCmd, err := buildCompletionHelpCommand(cmdChain, completionValue, a.completionShells)
		if err != nil {
			return false, err
		}

		compCmd = builtCmd
	} else {
		compCmd = buildBareCompletionHelpCommand(cmdChain, a.completionShells)
	}

	helpChain := append(slices.Clone(cmdChain), compCmd)
	fmt.Fprintln(a.stdout, help.FormatWith(helpChain, a.helpOptions))

	return true, nil
}

// renderCompletionScriptBuiltin generates the shell completion script for the
// requested shell, mapping unknown shell names to a usage error.
func (a *appCore) renderCompletionScriptBuiltin(cmdChain []*spec.Command, shell string) (bool, error) {
	parsedShell, err := completion.ParseShell(shell)
	if err != nil {
		return false, usageErrorFrom(cmdChain, err)
	}

	if err := generateCompletionScript(parsedShell, cmdChain[0], a.stdout); err != nil {
		return false, err
	}

	return true, nil
}

// collectDeprecationNotices gathers provenance-aware deprecation warnings for
// the resolved command chain. Application and subcommand notices are emitted
// unconditionally; flag notices only when the flag was explicitly provided via
// CLI, environment, or configuration (defaults are never warned about). A
// ConfigFile flag is warned about only when CLI or environment named its file,
// because no configuration key can set it.
func (a *appCore) collectDeprecationNotices(cmdChain []*spec.Command) {
	a.deprecationNotices = nil

	if len(cmdChain) == 0 {
		return
	}

	a.collectAppDeprecationNotice(cmdChain)
	a.collectSubcommandDeprecationNotices(cmdChain)
	a.collectFlagDeprecationNotices(cmdChain)
}

func (a *appCore) collectAppDeprecationNotice(cmdChain []*spec.Command) {
	root := cmdChain[0]
	if root.Deprecated == "" {
		return
	}

	a.deprecationNotices = append(a.deprecationNotices,
		fmt.Sprintf("WARNING: %s is deprecated: %s", root.Name, root.Deprecated))
}

func (a *appCore) collectSubcommandDeprecationNotices(cmdChain []*spec.Command) {
	for _, cmd := range cmdChain[1:] {
		if cmd.Deprecated == "" {
			continue
		}

		notice := fmt.Sprintf("WARNING: command '%s' is deprecated: %s", commandPath(cmdChain, cmd), cmd.Deprecated)
		a.deprecationNotices = append(a.deprecationNotices, notice)
	}
}

func (a *appCore) collectFlagDeprecationNotices(cmdChain []*spec.Command) {
	seen := make(map[*spec.Flag]bool)

	for index, cmd := range cmdChain {
		for _, flagSpec := range cmd.Flags {
			if flagSpec.Deprecated == "" || seen[flagSpec] || flagSpec.Handle == nil {
				continue
			}

			if !flagStateOf(flagSpec.Handle).Changed() {
				continue
			}

			a.appendFlagDeprecationNotice(flagSpec, cmdChain[:index+1])
			seen[flagSpec] = true
		}
	}
}

// appendFlagDeprecationNotice records the warning for a deprecated flag the
// run set; ownerChain runs from the root to the command declaring it.
func (a *appCore) appendFlagDeprecationNotice(flagSpec *spec.Flag, ownerChain []*spec.Command) {
	detail := flagSpec.Name
	if state := flagStateOf(flagSpec.Handle); state != nil {
		if d := state.SourceDetail(); d != "" {
			detail = d
		}
	}

	switch flagStateOf(flagSpec.Handle).Source() {
	case SourceCLI:
		a.deprecationNotices = append(a.deprecationNotices,
			fmt.Sprintf("WARNING: flag '%s' is deprecated: %s", detail, flagSpec.Deprecated))
	case SourceEnv:
		a.deprecationNotices = append(a.deprecationNotices,
			fmt.Sprintf("WARNING: environment variable '%s' is deprecated: %s", detail, flagSpec.Deprecated))
	case SourceConfig:
		// No config key can set a ConfigFile. This source means that the run
		// loaded configuration the user didn't name.
		if flagSpec.IsConfigFile {
			return
		}

		// The container detail names the origin file (or bootstrap document
		// origin label), so the warning derives the key from the declaration:
		// the key path a config file writes for the flag.
		configKey := spec.ConfigKeyPath(flagSpec, ownerChain)
		a.deprecationNotices = append(a.deprecationNotices,
			fmt.Sprintf("WARNING: config key '%s' is deprecated: %s", configKey, flagSpec.Deprecated))
	case SourceDefault, SourceNone:
		// Defaulted or unset values are never warned about.
	}
}

func (a *appCore) isCompletionInvocation() bool {
	return len(a.args) > 0 && a.args[0] == "__complete"
}

func (a *appCore) handleComplete(ctx context.Context) (err error) {
	defer func() {
		// A panic mid-completion previously tore through the caller and
		// corrupted the user's terminal line; recover into the documented
		// internal-error contract (docs/completion-wire-protocol.md):
		// diagnostic on stderr, exit 2, no stdout payload.
		if recovered := recover(); recovered != nil {
			err = &completionError{cause: fmt.Sprintf("%v", recovered)}
		}
	}()

	stdout := a.stdout

	var targetShell string

	wordsToComplete := []string{""}

	if len(a.args) > 1 {
		targetShell = a.args[1]
	}

	if len(a.args) > 2 {
		wordsToComplete = a.args[2:]
	}

	_, formatted := a.completeForShell(ctx, targetShell, wordsToComplete)

	if _, err := fmt.Fprint(stdout, formatted); err != nil {
		return &completionError{cause: err.Error()}
	}

	return nil
}

// usageBlockText renders the usage block for usage under the configured
// [UsageOnErrorMode], without surrounding blank lines.
func (a *appCore) usageBlockText(usage *UsageError, options help.Options) string {
	cmdChain := usage.cmdChain

	switch a.usageMode {
	case UsageSummary:
		if usage.shape == usageShapeFullHelp {
			return help.FormatWith(cmdChain, options)
		}

		synopsis := help.Synopsis(cmdChain)
		if hint := help.Hint(cmdChain); hint != "" {
			return synopsis + "\n\n" + hint
		}

		return synopsis
	case UsageFull:
		return help.FormatWith(cmdChain, options)
	case UsageHint:
		return help.Hint(cmdChain)
	default:
		return ""
	}
}

// resolveConfig resolves the run's configuration once, memoizing the
// outcome on the App. It runs the bootstrap phase, resolves and loads
// configuration files for config-capable applications, then overlays any
// programmatic document supplied by [Bootstrap.SetConfig] key by key so the
// document wins the keys it names while file keys it does not name survive.
// Feature-capable applications resolve configuration before builtin rendering
// (gating needs the config tier) and the --why report reuses the memo. The
// bootstrap phase reads the files itself before each hook at or below a gated
// command, to decide whether that hook runs.
func (a *appCore) resolveConfig(ctx context.Context, request configRequest) *configResolution {
	if a.configResolution != nil {
		return a.configResolution
	}

	bootstrap := a.runBootstrap(ctx, request)
	files, filesErr := a.resolveConfigFiles(request.invocation)

	var (
		documentOrigins []string
		overlayErr      error
	)

	if bootstrap.configSet && bootstrap.err == nil {
		documentOrigins, overlayErr = overlayBootstrapDocument(bootstrap, request.invocation.root, files.data)
	}

	a.configData = files.data

	a.configResolution = &configResolution{
		loadedFiles:     files.files,
		documentOrigins: documentOrigins,
		loadedSource:    files.source,
		candidates:      files.candidates,
		skipped:         files.skipped,
		// The failure is kept only when it is the error returned, so a
		// non-nil failure means the resolution failed on a config file.
		failure: cond.If(bootstrap.err == nil, files.failure, nil),
		// A bootstrap failure outranks a file failure, which outranks an overlay failure.
		err: cmp.Or(bootstrap.err, filesErr, overlayErr),
	}

	return a.configResolution
}

// resolveConfigFiles resolves and loads the configuration files for an
// invocation. The returned files are valid alongside a non-nil error: they
// carry the candidates and any values loaded before the failure, for --why.
func (a *appCore) resolveConfigFiles(invocation parsedInvocation) (configFiles, error) {
	cmd := invocation.root
	view := a.configurationView(cmd)
	files := configFiles{data: configdata.New()}

	flagTargets, err := flagConfigTargets(cmd, invocation.flagValues)
	if err != nil {
		files.candidates = view.CandidatePaths(nil, cmd)

		return files, err
	}

	files.candidates = view.CandidatePaths(flagTargets, cmd)
	files.skipped = view.SkippedTargets(flagTargets, cmd)

	if len(flagTargets) == 0 {
		if _, envKey, err := view.EnvTargets(cmd); err != nil {
			return files, a.envTargetsError(cmd, envKey, err)
		}
	}

	resolvedFiles, values, source, err := view.Resolve(flagTargets, cmd)
	files.files, files.source = resolvedFiles, source

	if values != nil {
		files.data = values
	}

	if err != nil {
		if a.whyHooks != nil && a.whyHooks.failureOf != nil {
			if failure, ok := a.whyHooks.failureOf(err); ok {
				files.failure = &failure
			}
		}
	}

	return files, err
}

// envTargetsError reports err, the failure to split the configuration
// environment variable envKey into paths. With a config-file flag it is a
// conversion failure of that flag; without one it names the variable. A
// variable loaded from a .env file names the file.
func (a *appCore) envTargetsError(cmd *spec.Command, envKey string, err error) error {
	dotenvFile := a.dotenvOrigins[envKey]

	if cmd.ConfigFileFlag != nil {
		return &conversionError{
			field:  cmd.ConfigFileFlag,
			origin: envValueOrigin(envKey, dotenvFile),
			cause:  err,
		}
	}

	failure := &inputError{msg: err.Error() + " for environment variable " + envKey, cause: err}
	if dotenvFile != "" {
		failure.origins = []string{".env file " + pathx.Quote(dotenvFile)}
	}

	return failure
}

// installCompletionHooks binds the completion hook fields and help renderers
// to a. It is reached exclusively through Completion, so applications that
// never enable completion keep the subsystem unreferenced.
func (a *appCore) installCompletionHooks() {
	a.inferPredictor = spec.InferPredictorFromType
	a.featurePredictor = func(name string, values map[string][]string, descriptions map[string]string) *spec.PredictorSpec {
		return &spec.PredictorSpec{
			Kind: spec.PredictorKindPredictable,
			Name: name,
			Build: func() predict.Predictor {
				return predict.KeyValueDescribed(values, descriptions)
			},
		}
	}
	a.defaultPredictors = (*appCore).initDefaultPredictors
	a.mountCompletion = (*appCore).mountCompletionSubcommand
	a.handleCompletionInvocation = (*appCore).handleComplete
	a.completionHelp = (*appCore).renderCompletionHelp
	a.renderCompletionScript = (*appCore).renderCompletionScriptBuiltin
	a.checkCompletionShell = checkCompletionShellName
	a.helpOptions.CompletionInstructions = help.RenderCompletionInstructions
	a.helpOptions.CompletionFooter = func(cmdChain []*spec.Command, useFlag bool, width int) string {
		return help.RenderCompletionFooter(cmdChain, useFlag, completion.DetectCurrentShell, width)
	}
}

// installFeatureHooks binds feature reflection and resolution to a. It is reached
// exclusively through EnableFeatures, so applications that never enable features
// keep the feature machinery unreferenced.
func (a *appCore) installFeatureHooks() {
	a.featurePreparer = (*appCore).prepareFeatures
	a.dropGatedSuggestion = (*appCore).clearGatedSuggestion
	a.bootstrapGatedOff = (*appCore).gatedOffBeforeBootstrap
	a.processFeatures = spec.ProcessFeaturesField
	a.validateFeatures = spec.ValidateFeatureReferences
	a.parseFeatureTag = spec.ParseFeatureTag
	a.helpOptions.FeaturesSection = help.RenderFeatures
}

func (a *appCore) exit(code int) {
	if a.exitFunc != nil {
		a.exitFunc(code)
	}
}

// notifySignals installs [App.Run]'s signal handler for non-ignored SIGINT,
// SIGTERM, and SIGHUP signals. The first signal stops the SIGINT/SIGTERM
// channel before cancelling the context while leaving SIGHUP caught so repeat
// hangups do not interrupt cleanup. The returned stop function tears down both
// channels, waits for the handler goroutine to exit, and cancels the returned
// context.
func (a *appCore) notifySignals() (context.Context, func()) {
	termChannel := notifyActiveSignals(syscall.SIGINT, syscall.SIGTERM)
	hupChannel := notifyActiveSignals(syscall.SIGHUP)

	if termChannel == nil && hupChannel == nil {
		return context.WithCancel(context.Background())
	}

	ctx, cancel := context.WithCancelCause(context.Background())
	done := make(chan struct{})
	finished := make(chan struct{})

	go func() {
		defer close(finished)

		a.handleSignals(termChannel, hupChannel, done, cancel)
	}()

	stop := func() {
		stopSignalChannel(termChannel)
		stopSignalChannel(hupChannel)
		close(done)
		<-finished
		cancel(nil)
	}

	return ctx, stop
}

func (a *appCore) handleSignals(
	termChannel chan os.Signal,
	hupChannel <-chan os.Signal,
	done <-chan struct{},
	cancel context.CancelCauseFunc,
) {
	var sig os.Signal

	select {
	case sig = <-termChannel:
	case sig = <-hupChannel:
	case <-done:
		return
	}

	a.recordCaughtSignal(sig)
	stopSignalChannel(termChannel)
	cancel(signalCancelError{sig: sig})

	if hupChannel == nil {
		return
	}

	for {
		select {
		case <-hupChannel:
		case <-done:
			return
		}
	}
}

func (a *appCore) recordCaughtSignal(sig os.Signal) {
	syscallSig, ok := sig.(syscall.Signal)
	if ok && syscallSig > 0 {
		a.caughtSignal.Store(int64(syscallSig))
	}
}

// configView is the root package's view over the configuration resolution
// engine: the subset of the engine the always-reachable pipeline consumes. It
// deliberately mentions no configengine type so the engine package is reachable
// only through the factory installed by installConfigEngine.
type configView interface {
	Resolve(flagTargets []string, cmd *spec.Command) ([]configdata.File, *configdata.Data, ValueSource, error)
	EnvTargets(cmd *spec.Command) ([]string, string, error)
	CandidatePaths(flagPaths []string, cmd *spec.Command) []string
	SkippedTargets(flagTargets []string, cmd *spec.Command) []string
	EffectiveSearchPaths() []string
	ProbedFiles(candidate string, extensions []string) []string
	ConfigExamples(candidates []string, tiers []string, extensions []string) []string
}

// configEngineFactory builds the per-command engine view. The App's live fields
// are passed on every call so a factory installed before Name or ConfigOptions
// always resolves with the final values.
type configEngineFactory func(name string, envPrefix string, registry *configengine.Registry, cmd *spec.Command) configView

// emptyConfigView is the engine view for applications that never installed a
// configuration engine: it rejects named configuration targets with a
// decoder-required error and surfaces the environment targets, but loads and
// probes nothing.
type emptyConfigView struct {
	envPrefix string
}

func (view emptyConfigView) Resolve(flagTargets []string, cmd *spec.Command) ([]configdata.File, *configdata.Data, ValueSource, error) {
	if len(flagTargets) > 0 {
		subject := cmd.ConfigFileFlag.Subject()

		return nil, nil, SourceNone, newDecoderRequiredError(subject)
	}

	targets, envKey, err := view.EnvTargets(cmd)
	if err != nil {
		return nil, nil, SourceNone, err
	}

	if len(targets) > 0 {
		return nil, nil, SourceNone, newDecoderRequiredError(valueOrigin{source: SourceEnv, name: envKey}.describe())
	}

	return nil, nil, SourceNone, nil
}

func (view emptyConfigView) EnvTargets(cmd *spec.Command) ([]string, string, error) {
	return configengine.EnvTargets(view.envPrefix, cmd, false)
}

func (view emptyConfigView) CandidatePaths(flagPaths []string, cmd *spec.Command) []string {
	if len(flagPaths) > 0 {
		return slicex.Map(flagPaths, pathx.Expand)
	}

	if envPaths := configengine.EnvCandidates(view.envPrefix, cmd, false); len(envPaths) > 0 {
		return envPaths
	}

	return nil
}

// SkippedTargets reports nothing: a config-incapable application rejects any
// named target before a lower one could be skipped.
func (emptyConfigView) SkippedTargets(_ []string, _ *spec.Command) []string { return nil }

func (emptyConfigView) EffectiveSearchPaths() []string { return nil }

func (emptyConfigView) ProbedFiles(_ string, _ []string) []string { return nil }

func (emptyConfigView) ConfigExamples(_ []string, _ []string, _ []string) []string { return nil }

// signalCancelError is the context cancellation cause installed by [App.Run]
// when the process receives a signal. It formats like [signal.NotifyContext]
// and unwraps to [context.Canceled].
type signalCancelError struct {
	sig os.Signal
}

func (e signalCancelError) Error() string {
	return e.sig.String() + " signal received"
}

func (e signalCancelError) Unwrap() error {
	return context.Canceled
}

func (a *App[T]) ensureRoot() {
	if a.rootTarget == nil {
		a.rootTarget = new(T)
	}

	a.rootInstance = a.rootTarget
}

func (a *App[T]) buildSpec() (*spec.Command, error) {
	a.ensureRoot()

	return a.appCore.buildSpec()
}

func validateBuiltinCommandOperands(invocation parsedInvocation) error {
	operands := invocation.posTokens
	if len(operands) > 1 && (invocation.leaf.Shell != "" || operands[0] == "") {
		return handleUnexpectedPositional(invocation.cmdChain, operands[1])
	}

	return nil
}

// rejectUnusedArguments reports the first positional token left over after
// matching invocation.leaf.Args, without converting any value.
func rejectUnusedArguments(invocation parsedInvocation) error {
	tokens := invocation.posTokens
	for _, arg := range invocation.leaf.Args {
		if arg.IsSlice || arg.IsMap || len(tokens) == 0 {
			return nil
		}

		tokens = tokens[1:]
	}

	if len(tokens) > 0 {
		return handleUnexpectedPositional(invocation.cmdChain, tokens[0])
	}

	return nil
}

// checkCompletionShellName reports a shell name that no completion driver serves.
func checkCompletionShellName(cmdChain []*spec.Command, shell string) error {
	if _, err := completion.ParseShell(shell); err != nil {
		return usageErrorFrom(cmdChain, err)
	}

	return nil
}

// newDecoderRequiredError is the config-incapable rejection of the named
// configuration target.
func newDecoderRequiredError(target string) error {
	return &decoderRequiredError{target: target}
}

func exitMembers(err error, sig int, coder ExitCoder) []error {
	if sig == 0 || isAuthorExitCoder(coder) {
		return errorMembers(err)
	}

	return flattenErrorMembers(err, func(member error) bool {
		return isSilentSignalPrimary(member, sig)
	})
}

// writeErrorMembers renders members with the resolved app-name prefix and
// color detection to writer, returning the rendered text.
func writeErrorMembers(writer io.Writer, appName string, members []error) string {
	name := cond.SetOrDefaultFunc(appName, getAppName)
	text := errlines.Render(members, name+": ", envx.ColorEnabled(writer))
	fmt.Fprint(writer, text)

	return text
}

func isAuthorExitCoder(coder ExitCoder) bool {
	if coder == nil {
		return false
	}

	switch coder.(type) {
	case *exec.ExitError, *UsageError:
		return false
	default:
		return true
	}
}

func isSilentSignalPrimary(err error, sig int) bool {
	if errors.Is(err, context.Canceled) {
		return true
	}

	coder, _ := errors.AsType[ExitCoder](err)

	exitErr, ok := coder.(*exec.ExitError)
	if !ok {
		return false
	}

	if _, signaled := childSignalCode(exitErr); signaled {
		return true
	}

	return exitErr.ExitCode() == 128+sig
}

func childSignalCode(exitErr *exec.ExitError) (int, bool) {
	if exitErr.ProcessState == nil {
		return 0, false
	}

	if signaled, ok := exitErr.Sys().(interface {
		Signaled() bool
		Signal() syscall.Signal
	}); ok && signaled.Signaled() {
		return 128 + int(signaled.Signal()), true
	}

	return 0, false
}

// exitCodeOf maps the outermost [ExitCoder] of a failure to a process exit
// code. A code outside 1 to 255 becomes 1. An [*os/exec.ExitError] reports the
// child's code, 128 plus the signal number for a child killed by a signal, and
// an unchanged code on Windows. A hand-built one with no process state has no
// code and becomes 1.
func exitCodeOf(coder ExitCoder) int {
	if exitErr, ok := coder.(*exec.ExitError); ok {
		if exitErr.ProcessState == nil {
			return 1
		}

		if code, signaled := childSignalCode(exitErr); signaled {
			return code
		}

		if runtime.GOOS == "windows" {
			return exitErr.ExitCode()
		}
	}

	code := coder.ExitCode()
	if code < 1 || code > 255 {
		return 1
	}

	return code
}

// validateTextRangeBound parses a range bound with the owning field's declared
// tags for domain types that implement [ContextAwareTextUnmarshaler]. It backs
// spec.Options.ValidateTextRangeBound, so schema build rejects range bounds that
// are invalid under the field's tags (for example a decimal bound on a
// units:"binary" [ByteSize] field). Types that ignore tags fall through to the
// default UnmarshalText-bound parser.
func validateTextRangeBound(targetType reflect.Type, tags FieldTags, raw string) error {
	candidate := reflect.New(targetType).Interface()

	unmarshaler, ok := candidate.(ContextAwareTextUnmarshaler)
	if !ok {
		return nil
	}

	return unmarshaler.UnmarshalTextWithContext([]byte(raw), DecodeContext{Tags: tags})
}

// tagValueValidator backs spec.Options.ValidateTagValue with parseTagValue,
// the function the binder reads enum values with.
func tagValueValidator(parsers coerce.Registry) func(reflect.Type, spec.FieldTags, string) error {
	return func(targetType reflect.Type, tags spec.FieldTags, raw string) error {
		_, err := parseTagValue(raw, targetType, parsers, tags)

		return err
	}
}

// engineConfigResolver adapts configengine.Resolver to configView. It is
// referenced only from installConfigEngine, so it is dropped together with the
// uncalled builder methods that install it.
func engineConfigResolver(name string, envPrefix string, registry *configengine.Registry, cmd *spec.Command) configView {
	return configengine.Resolver{
		AppName:   name,
		EnvPrefix: envPrefix,
		Settings:  rootConfigSettings(cmd),
		Registry:  registry,
	}
}

// flagConfigTargets extracts the CLI-supplied configuration file paths for the
// root config-file flag: the split values of a multi-valued flag, or the last
// value of a single-valued one. Supplying the flag without naming a path (an
// empty or blank value, or an empty item) is rejected with a conversion error.
func flagConfigTargets(cmd *spec.Command, flagValues map[*spec.Flag][]string) ([]string, error) {
	if cmd == nil || cmd.ConfigFileFlag == nil {
		return nil, nil
	}

	values, ok := flagValues[cmd.ConfigFileFlag]
	if !ok || len(values) == 0 {
		return nil, nil
	}

	targets, err := configFileTargets(cmd.ConfigFileFlag, values)
	if err != nil {
		return nil, &conversionError{
			field:  cmd.ConfigFileFlag,
			value:  strings.Join(values, ","),
			origin: fromCommandLine,
			cause:  err,
		}
	}

	return targets, nil
}

// configFileTargets splits a config-file flag's values into trimmed paths. A
// multi-value flag splits each value by its separator, and a single-value flag
// takes its last value as one path. An empty or blank value, or an empty item,
// fails.
func configFileTargets(flagSpec *spec.Flag, values []string) ([]string, error) {
	if !flagSpec.IsSlice {
		return coerce.SplitItems(values[len(values)-1], "none", true)
	}

	var targets []string

	for _, value := range values {
		items, err := coerce.SplitItems(value, flagSpec.Sep, true)
		if err != nil {
			return nil, err
		}

		targets = append(targets, items...)
	}

	return targets, nil
}

// rootConfigSettings returns the app-level configuration settings carried by
// the root command, tolerating a nil command for defensive callers.
func rootConfigSettings(cmd *spec.Command) spec.ConfigSettings {
	if cmd == nil {
		return spec.ConfigSettings{}
	}

	return cmd.ConfigSettings
}

func getAppName() string {
	if name, ok := appname.Binary(); ok {
		return name
	}

	return "app"
}

// isRunner reports whether a command struct value implements [Runner]; it
// backs spec.Options.IsRunner during schema build.
func isRunner(target any) bool {
	_, ok := target.(Runner)

	return ok
}

// validateCommandHooks rejects command structs that implement a lifecycle
// interface on their value type rather than their pointer type, whether via a
// value receiver, an embedded pointer, or an embedded interface. Value-embedded
// mixins with pointer-receiver hooks only implement the interface on *T and
// stay allowed. Origin-specific diagnostics are reported by conga-lint, while
// runtime schema build returns a single generic error to avoid retaining
// interface reflection metadata in minimal binaries.
func validateCommandHooks(target any, structName string) error {
	valueType := reflect.TypeOf(target)
	if valueType == nil || valueType.Kind() != reflect.Pointer || valueType.Elem().Kind() != reflect.Struct {
		return nil
	}

	if method := valueHookMethod(reflect.Zero(valueType.Elem()).Interface()); method != "" {
		return spec.ValueTypeHookError(structName, method)
	}

	return nil
}

func valueHookMethod(value any) string {
	switch value.(type) {
	case Runner:
		return "Run"
	case Bootstrapper:
		return "Bootstrap"
	case Validator:
		return "Validate"
	case PreRunner:
		return "PreRun"
	case PostRunner:
		return "PostRun"
	case Finalizer:
		return "Finally"
	default:
		return ""
	}
}

// generateCompletionScript renders the completion driver script for shell and
// the root command of a command chain, writing it to output. The invoked
// binary name overrides the root command name when the binary was installed
// or invoked under a different name.
func generateCompletionScript(shell completion.Shell, rootCmd *spec.Command, output io.Writer) error {
	cmdName := rootCmd.Name
	if invoked, ok := appname.Binary(); ok {
		cmdName = invoked
	}

	script, err := completion.Generate(shell, completion.DriverOptions{
		CommandName: cmdName,
		Aliases:     rootCmd.Aliases,
		EnvPrefix:   rootCmd.CompletionEnvPrefix,
	})
	if err != nil {
		return err
	}

	_, err = io.WriteString(output, script)

	return err
}

func commandPath(cmdChain []*spec.Command, cmd *spec.Command) string {
	var names []string

	for _, c := range cmdChain {
		if c.Name != "" {
			names = append(names, c.Name)
		}

		if c == cmd {
			break
		}
	}

	return strings.Join(names, " ")
}

func detectShell() string {
	if shell := wire.Shell(); shell != "" {
		return shell
	}

	if cur, ok := completion.DetectCurrentShell(); ok {
		return string(cur.Shell)
	}

	return ""
}

func notifyActiveSignals(signals ...os.Signal) chan os.Signal {
	var active []os.Signal

	for _, sig := range signals {
		if !signal.Ignored(sig) {
			active = append(active, sig)
		}
	}

	if len(active) == 0 {
		return nil
	}

	channel := make(chan os.Signal, 1)
	signal.Notify(channel, active...)

	return channel
}

func stopSignalChannel(channel chan os.Signal) {
	if channel != nil {
		signal.Stop(channel)
	}
}
