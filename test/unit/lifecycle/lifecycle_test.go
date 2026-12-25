package lifecycle_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/decoder/json"
	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/errlines"
)

var (
	// Golden help screen for a config file that enables a feature before a later file fails to parse.
	//go:embed testdata/lifecycle/broken_layer_help.golden
	goldenLifecycleBrokenLayerHelp string

	// Golden help screen of a deprecated app.
	//go:embed testdata/lifecycle/docclaims_deprecated_app_help.golden
	goldenLifecycleDocclaimsDeprecatedAppHelp string

	// Golden help screens for implicit-command routing scenarios.
	//go:embed testdata/lifecycle/docclaims_env_prefix_help.golden
	goldenLifecycleDocclaimsEnvPrefixHelp string

	//go:embed testdata/lifecycle/implicit_child_flag_help.golden
	goldenLifecycleImplicitChildFlagHelp string

	//go:embed testdata/lifecycle/implicit_help_short_cluster_help.golden
	goldenLifecycleImplicitHelpShortClusterHelp string

	//go:embed testdata/lifecycle/implicit_help_short_value_parent_help.golden
	goldenLifecycleImplicitHelpShortValueParentHelp string

	//go:embed testdata/lifecycle/implicit_root_help.golden
	goldenLifecycleImplicitRootHelp string

	//go:embed testdata/lifecycle/implicit_run_help.golden
	goldenLifecycleImplicitRunHelp string

	//go:embed testdata/lifecycle/implicit_short_cluster_parent_help.golden
	goldenLifecycleImplicitShortClusterParentHelp string

	// Golden Exit output for suppressed Finally errors and an unknown flag.
	//go:embed testdata/lifecycle/joined_primary_and_suppressed.golden
	goldenLifecycleJoinedPrimaryAndSuppressed string

	//go:embed testdata/lifecycle/multiple_teardown_errors.golden
	goldenLifecycleMultipleTeardownErrors string

	//go:embed testdata/lifecycle/no_dedupe_suppressed.golden
	goldenLifecycleNoDedupeSuppressed string

	//go:embed testdata/lifecycle/stdio_exit_unknown_flag.golden
	goldenLifecycleStdioExitUnknownFlag string

	//go:embed testdata/lifecycle/suppressed_coder_and_usage.golden
	goldenLifecycleSuppressedCoderAndUsage string

	// Golden --why reports for implicit-command and group-error scenarios.
	//go:embed testdata/lifecycle/why_group_env_conflict.golden
	goldenLifecycleWhyGroupEnvConflict string

	//go:embed testdata/lifecycle/why_implicit_child_flag.golden
	goldenLifecycleWhyImplicitChildFlag string
)

// TrackedLifecycleRoot is a multi-level hierarchy struct for tracking exact hook execution order.
type TrackedLifecycleRoot struct {
	FailValidate conga.OptionalFlag[bool]
	FailPreRun   conga.OptionalFlag[bool] `name:"fail-root-pre"`
	FailPostRun  conga.OptionalFlag[bool] `name:"fail-root-post"`
	FailFinally  conga.OptionalFlag[bool] `name:"fail-root-finally"`

	Cluster conga.Command[TrackedClusterCmd] `summary:"Cluster commands"`

	Logs []string
}

func (r *TrackedLifecycleRoot) Validate(ctx context.Context, session *conga.Session) error {
	r.Logs = append(r.Logs, "Root.Validate")
	if r.FailValidate.Get() {
		return errors.New("root validation failed")
	}

	return nil
}

func (r *TrackedLifecycleRoot) PreRun(ctx context.Context, session *conga.Session) error {
	r.Logs = append(r.Logs, "Root.PreRun")
	if r.FailPreRun.Get() {
		return errors.New("root prerun failed")
	}

	return nil
}

func (r *TrackedLifecycleRoot) PostRun(ctx context.Context, session *conga.Session) error {
	r.Logs = append(r.Logs, "Root.PostRun")
	if r.FailPostRun.Get() {
		return errors.New("root postrun failed")
	}

	return nil
}

func (r *TrackedLifecycleRoot) Finally(ctx context.Context, session *conga.Session, err error) error {
	r.Logs = append(r.Logs, fmt.Sprintf("Root.Finally(err=%v)", err != nil))
	if r.FailFinally.Get() {
		return errors.New("root finally failed")
	}

	return nil
}

type TrackedClusterCmd struct {
	FailPreRun  conga.OptionalFlag[bool] `name:"fail-cluster-pre"`
	FailPostRun conga.OptionalFlag[bool] `name:"fail-cluster-post"`
	FailFinally conga.OptionalFlag[bool] `name:"fail-cluster-finally"`

	Node conga.Command[TrackedNodeCmd] `summary:"Node commands"`
}

func (c *TrackedClusterCmd) Validate(ctx context.Context, session *conga.Session) error {
	root := session.Root[TrackedLifecycleRoot]()
	if root != nil {
		root.Logs = append(root.Logs, "Cluster.Validate")
	}

	return nil
}

func (c *TrackedClusterCmd) PreRun(ctx context.Context, session *conga.Session) error {
	root := session.Root[TrackedLifecycleRoot]()
	if root != nil {
		root.Logs = append(root.Logs, "Cluster.PreRun")
	}

	if c.FailPreRun.Get() {
		return errors.New("cluster prerun failed")
	}

	return nil
}

func (c *TrackedClusterCmd) PostRun(ctx context.Context, session *conga.Session) error {
	root := session.Root[TrackedLifecycleRoot]()
	if root != nil {
		root.Logs = append(root.Logs, "Cluster.PostRun")
	}

	if c.FailPostRun.Get() {
		return errors.New("cluster postrun failed")
	}

	return nil
}

func (c *TrackedClusterCmd) Finally(ctx context.Context, session *conga.Session, err error) error {
	root := session.Root[TrackedLifecycleRoot]()
	if root != nil {
		root.Logs = append(root.Logs, fmt.Sprintf("Cluster.Finally(err=%v)", err != nil))
	}

	if c.FailFinally.Get() {
		return errors.New("cluster finally failed")
	}

	return nil
}

type TrackedNodeCmd struct {
	FailPreRun  conga.OptionalFlag[bool] `name:"fail-node-pre"`
	FailRun     conga.OptionalFlag[bool] `name:"fail-node-run"`
	FailPostRun conga.OptionalFlag[bool] `name:"fail-node-post"`
	FailFinally conga.OptionalFlag[bool] `name:"fail-node-finally"`

	Target conga.RequiredArg[string]

	capturedPath   string
	capturedActive string
}

func (n *TrackedNodeCmd) Validate(ctx context.Context, session *conga.Session) error {
	root := session.Root[TrackedLifecycleRoot]()
	if root != nil {
		root.Logs = append(root.Logs, "Node.Validate")
	}

	return nil
}

func (n *TrackedNodeCmd) PreRun(ctx context.Context, session *conga.Session) error {
	root := session.Root[TrackedLifecycleRoot]()
	if root != nil {
		root.Logs = append(root.Logs, "Node.PreRun")
	}

	if n.FailPreRun.Get() {
		return errors.New("node prerun failed")
	}

	return nil
}

func (n *TrackedNodeCmd) Run(ctx context.Context, session *conga.Session) error {
	n.capturedPath = session.Path()
	n.capturedActive = session.Name()

	root := session.Root[TrackedLifecycleRoot]()
	if root != nil {
		root.Logs = append(root.Logs, "Node.Run")
	}

	if n.FailRun.Get() {
		return errors.New("node run failed")
	}

	return nil
}

func (n *TrackedNodeCmd) PostRun(ctx context.Context, session *conga.Session) error {
	root := session.Root[TrackedLifecycleRoot]()
	if root != nil {
		root.Logs = append(root.Logs, "Node.PostRun")
	}

	if n.FailPostRun.Get() {
		return errors.New("node postrun failed")
	}

	return nil
}

func (n *TrackedNodeCmd) Finally(ctx context.Context, session *conga.Session, err error) error {
	root := session.Root[TrackedLifecycleRoot]()
	if root != nil {
		root.Logs = append(root.Logs, fmt.Sprintf("Node.Finally(err=%v)", err != nil))
	}

	if n.FailFinally.Get() {
		return errors.New("node finally failed")
	}

	return nil
}

func TestLifecycle_FullHappyPath(t *testing.T) {
	t.Parallel()

	cli := new(TrackedLifecycleRoot)
	app := conga.New(cli).
		Name("clustermgr").
		Args([]string{"cluster", "node", "worker-1"})

	err := app.RunContext(t.Context())

	assert.NoError(t, err)

	expectedLogs := []string{
		// Top-down Validate
		"Root.Validate",
		"Cluster.Validate",
		"Node.Validate",
		// Top-down PreRun
		"Root.PreRun",
		"Cluster.PreRun",
		"Node.PreRun",
		// Leaf Run
		"Node.Run",
		// Bottom-up PostRun (success only)
		"Node.PostRun",
		"Cluster.PostRun",
		"Root.PostRun",
		// Bottom-up Finally
		"Node.Finally(err=false)",
		"Cluster.Finally(err=false)",
		"Root.Finally(err=false)",
	}

	assert.Equal(t, expectedLogs, cli.Logs)

	node := cli.Cluster.Get().Node.Get()
	assert.Equal(t, "clustermgr cluster node", node.capturedPath)
	assert.Equal(t, "node", node.capturedActive)
}

func TestLifecycle_PreRunPartialFailure_Issue04(t *testing.T) {
	t.Parallel()

	// Scenario: Root.PreRun succeeds, Cluster.PreRun succeeds, Node.PreRun fails!
	// Requirement: Root.Finally and Cluster.Finally MUST execute in reverse order.
	// Node.Finally, Node.Run, Node.PostRun, Cluster.PostRun, Root.PostRun MUST NOT execute.
	cli := new(TrackedLifecycleRoot)
	app := conga.New(cli).
		Args([]string{"cluster", "node", "--fail-node-pre", "worker-1"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "node prerun failed", err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))

	expectedLogs := []string{
		// Top-down Validate
		"Root.Validate",
		"Cluster.Validate",
		"Node.Validate",
		// Top-down PreRun (Node fails)
		"Root.PreRun",
		"Cluster.PreRun",
		"Node.PreRun",
		// Unwind Finally for initialized ancestors only (Cluster then Root)
		"Cluster.Finally(err=true)",
		"Root.Finally(err=true)",
	}

	assert.Equal(t, expectedLogs, cli.Logs)
}

func TestLifecycle_RunFailure_SkipsPostRun_RunsAllFinally(t *testing.T) {
	t.Parallel()

	// Scenario: Node.Run fails!
	// Requirement: PostRun hooks are skipped. Finally hooks run bottom-up for all initialized commands.
	cli := new(TrackedLifecycleRoot)
	app := conga.New(cli).
		Args([]string{"cluster", "node", "--fail-node-run", "worker-1"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "node run failed", err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))

	expectedLogs := []string{
		// Top-down Validate
		"Root.Validate",
		"Cluster.Validate",
		"Node.Validate",
		// Top-down PreRun
		"Root.PreRun",
		"Cluster.PreRun",
		"Node.PreRun",
		// Leaf Run (fails)
		"Node.Run",
		// PostRun skipped; bottom-up Finally runs for all
		"Node.Finally(err=true)",
		"Cluster.Finally(err=true)",
		"Root.Finally(err=true)",
	}

	assert.Equal(t, expectedLogs, cli.Logs)
}

func TestLifecycle_MultipleTeardownErrors_Suppressed(t *testing.T) {
	t.Parallel()

	// Scenario: Node.Run fails AND Node.Finally fails AND Root.Finally fails!
	// Requirement: All teardowns execute (Cluster.Finally runs too), and the
	// run's error decides the outcome while Finally errors are suppressed.
	var (
		stderrBuffer bytes.Buffer
		exitCode     = -1
	)

	cli := new(TrackedLifecycleRoot)
	app := conga.New(cli).
		Name("app").
		Stderr(&stderrBuffer).
		ExitFunc(func(code int) { exitCode = code }).
		Args([]string{"--fail-root-finally", "cluster", "node", "--fail-node-run", "--fail-node-finally", "worker-1"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "node run failed\nnode finally failed\nroot finally failed", err.Error())
	assert.SliceContains(t, cli.Logs, "Cluster.Finally(err=true)")

	members := conga.DiagnosticOf(err).Members()
	assertx.Len(t, members, 3)
	assert.Equal(t, "node run failed", members[0].Message())
	assert.Equal(t, "node finally failed", members[1].Message())
	assert.Equal(t, "root finally failed", members[2].Message())

	app.Exit(err)

	assert.Equal(t, 1, exitCode)
	assert.Equal(t, goldenLifecycleMultipleTeardownErrors, stderrBuffer.String())
}

func TestLifecycle_ValidationFailure_ZeroSideEffects(t *testing.T) {
	t.Parallel()

	// Scenario: Validate fails at Root.
	// Requirement: Zero PreRun, Run, PostRun, Finally hooks execute.
	cli := new(TrackedLifecycleRoot)
	app := conga.New(cli).
		Args([]string{"--fail-validate", "cluster", "node", "worker-1"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, "root validation failed", err.Error())
	assert.Equal(t, []string{"Root.Validate"}, cli.Logs)
}

func TestLifecycle_IncompleteSubcommand_ZeroSideEffects(t *testing.T) {
	t.Parallel()

	// Scenario: User invokes non-runnable intermediate command "clustermgr cluster" without "node"
	// Requirement: Zero PreRun, Run, PostRun, Finally hooks execute. Returned as ErrSubcommandRequired.
	cli := new(TrackedLifecycleRoot)
	app := conga.New(cli).
		Args([]string{"cluster"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, `command "cluster" requires a subcommand`, err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.ErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 2, app.ExitCode(err))
	assert.Zero(t, cli.Logs)
}

func TestLifecycle_PostRunFailure_StopsAndUnwinds(t *testing.T) {
	t.Parallel()

	// Scenario: Node.PostRun fails!
	// Requirement: remaining PostRun hooks are skipped, Finally still unwinds bottom-up for all initialized commands.
	cli := new(TrackedLifecycleRoot)
	app := conga.New(cli).
		Args([]string{"cluster", "node", "--fail-node-post", "worker-1"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "node postrun failed", err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))

	expectedLogs := []string{
		// Top-down Validate
		"Root.Validate",
		"Cluster.Validate",
		"Node.Validate",
		// Top-down PreRun
		"Root.PreRun",
		"Cluster.PreRun",
		"Node.PreRun",
		// Leaf Run succeeds
		"Node.Run",
		// Bottom-up PostRun (Node fails; Cluster/Root PostRun skipped)
		"Node.PostRun",
		// Guaranteed bottom-up Finally
		"Node.Finally(err=true)",
		"Cluster.Finally(err=true)",
		"Root.Finally(err=true)",
	}
	assert.Equal(t, expectedLogs, cli.Logs)
}

func TestLifecycle_PostRunFailure_ClusterUnwindsBeforeRoot(t *testing.T) {
	t.Parallel()

	// Scenario: Cluster.PostRun fails after Node.PostRun succeeds!
	// Requirement: Root.PostRun is skipped, Finally still unwinds bottom-up.
	cli := new(TrackedLifecycleRoot)
	app := conga.New(cli).
		Args([]string{"cluster", "--fail-cluster-post", "node", "worker-1"})

	err := app.RunContext(t.Context())

	assert.Error(t, err)
	assert.Equal(t, "cluster postrun failed", err.Error())
	assert.Equal(t, []string(nil), errlines.Origins(err))
	assert.Equal(t, "", errlines.Note(err))
	assert.Equal(t, "", errlines.Hint(err))
	assertx.NotErrorAs[*conga.UsageError](t, err)
	assert.Equal(t, 1, app.ExitCode(err))

	expectedLogs := []string{
		// Top-down Validate
		"Root.Validate",
		"Cluster.Validate",
		"Node.Validate",
		// Top-down PreRun
		"Root.PreRun",
		"Cluster.PreRun",
		"Node.PreRun",
		// Leaf Run succeeds
		"Node.Run",
		// Bottom-up PostRun (Node succeeds, Cluster fails, Root skipped)
		"Node.PostRun",
		"Cluster.PostRun",
		// Guaranteed bottom-up Finally
		"Node.Finally(err=true)",
		"Cluster.Finally(err=true)",
		"Root.Finally(err=true)",
	}
	assert.Equal(t, expectedLogs, cli.Logs)
}

type matrixTaggedError struct {
	message string
	note    string
	origins []string
	hint    string
}

func (e *matrixTaggedError) Error() string     { return e.message }
func (e *matrixTaggedError) Note() string      { return e.note }
func (e *matrixTaggedError) Origins() []string { return e.origins }
func (e *matrixTaggedError) Hint() string      { return e.hint }

type matrixCodedError struct {
	message string
	note    string
	code    int
}

func (e *matrixCodedError) Error() string { return e.message }
func (e *matrixCodedError) Note() string  { return e.note }
func (e *matrixCodedError) ExitCode() int { return e.code }

type loneFinallyFailureRoot struct {
	Mid conga.Command[loneFinallyFailureMid] `summary:"Mid"`

	rootSeen   []error
	midSeen    []error
	leafSeen   []error
	finallyErr error
}

func (r *loneFinallyFailureRoot) Finally(_ context.Context, _ *conga.Session, err error) error {
	r.rootSeen = append(r.rootSeen, err)

	return nil
}

type loneFinallyFailureMid struct {
	Leaf conga.Command[loneFinallyFailureLeaf] `summary:"Leaf"`
}

func (m *loneFinallyFailureMid) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[loneFinallyFailureRoot]()
	root.midSeen = append(root.midSeen, err)
	root.finallyErr = &matrixCodedError{message: "close failed", code: 42}

	return root.finallyErr
}

type loneFinallyFailureLeaf struct{}

func (l *loneFinallyFailureLeaf) Run(_ context.Context, _ *conga.Session) error { return nil }

func (l *loneFinallyFailureLeaf) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[loneFinallyFailureRoot]()
	root.leafSeen = append(root.leafSeen, err)

	return nil
}

type multipleFinallyFailuresRoot struct {
	Mid conga.Command[multipleFinallyFailuresMid] `summary:"Mid"`

	rootSeen []error
	midSeen  []error
	leafSeen []error
	leafErr  error
	rootErr  error
}

func (r *multipleFinallyFailuresRoot) Finally(_ context.Context, _ *conga.Session, err error) error {
	r.rootSeen = append(r.rootSeen, err)
	r.rootErr = &matrixCodedError{message: "root close failed", code: 75}

	return r.rootErr
}

type multipleFinallyFailuresMid struct {
	Leaf conga.Command[multipleFinallyFailuresLeaf] `summary:"Leaf"`
}

func (m *multipleFinallyFailuresMid) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[multipleFinallyFailuresRoot]()
	root.midSeen = append(root.midSeen, err)

	return nil
}

type multipleFinallyFailuresLeaf struct{}

func (l *multipleFinallyFailuresLeaf) Run(_ context.Context, _ *conga.Session) error { return nil }

func (l *multipleFinallyFailuresLeaf) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[multipleFinallyFailuresRoot]()
	root.leafSeen = append(root.leafSeen, err)
	root.leafErr = &matrixCodedError{message: "leaf close failed", code: 21}

	return root.leafErr
}

type stageMatrixRoot struct {
	FailAt conga.RequiredFlag[string] `enum:"root-prerun,mid-prerun,leaf-prerun,leaf-run,leaf-postrun,mid-postrun,root-postrun" name:"fail-at"`

	Mid conga.Command[stageMatrixMid] `summary:"Mid"`

	stageErr   error
	leafFinErr error
	midFinErr  error
	rootFinErr error

	rootSeen []error
	midSeen  []error
	leafSeen []error
}

func (r *stageMatrixRoot) PreRun(_ context.Context, _ *conga.Session) error {
	return r.failIf("root-prerun")
}

func (r *stageMatrixRoot) PostRun(_ context.Context, _ *conga.Session) error {
	return r.failIf("root-postrun")
}

func (r *stageMatrixRoot) Finally(_ context.Context, _ *conga.Session, err error) error {
	r.rootSeen = append(r.rootSeen, err)
	r.rootFinErr = errors.New("root finally failed")

	return r.rootFinErr
}

func (r *stageMatrixRoot) failIf(stage string) error {
	if r.FailAt.Get() == stage {
		r.stageErr = errors.New("stage boom")

		return r.stageErr
	}

	return nil
}

type stageMatrixMid struct {
	Leaf conga.Command[stageMatrixLeaf] `summary:"Leaf"`
}

func (m *stageMatrixMid) PreRun(_ context.Context, session *conga.Session) error {
	return session.Root[stageMatrixRoot]().failIf("mid-prerun")
}

func (m *stageMatrixMid) PostRun(_ context.Context, session *conga.Session) error {
	return session.Root[stageMatrixRoot]().failIf("mid-postrun")
}

func (m *stageMatrixMid) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[stageMatrixRoot]()
	root.midSeen = append(root.midSeen, err)
	root.midFinErr = errors.New("mid finally failed")

	return root.midFinErr
}

type stageMatrixLeaf struct{}

func (l *stageMatrixLeaf) PreRun(_ context.Context, session *conga.Session) error {
	return session.Root[stageMatrixRoot]().failIf("leaf-prerun")
}

func (l *stageMatrixLeaf) Run(_ context.Context, session *conga.Session) error {
	return session.Root[stageMatrixRoot]().failIf("leaf-run")
}

func (l *stageMatrixLeaf) PostRun(_ context.Context, session *conga.Session) error {
	return session.Root[stageMatrixRoot]().failIf("leaf-postrun")
}

func (l *stageMatrixLeaf) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[stageMatrixRoot]()
	root.leafSeen = append(root.leafSeen, err)
	root.leafFinErr = errors.New("leaf finally failed")

	return root.leafFinErr
}

type noDedupeFinallyRoot struct {
	Mid conga.Command[noDedupeFinallyMid] `summary:"Mid"`

	runErr   error
	rootSeen []error
	midSeen  []error
	leafSeen []error
}

func (r *noDedupeFinallyRoot) Finally(_ context.Context, _ *conga.Session, err error) error {
	r.rootSeen = append(r.rootSeen, err)

	return fmt.Errorf("cleanup: %w", err)
}

type noDedupeFinallyMid struct {
	Leaf conga.Command[noDedupeFinallyLeaf] `summary:"Leaf"`
}

func (m *noDedupeFinallyMid) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[noDedupeFinallyRoot]()
	root.midSeen = append(root.midSeen, err)

	return err
}

type noDedupeFinallyLeaf struct{}

func (l *noDedupeFinallyLeaf) Run(_ context.Context, session *conga.Session) error {
	root := session.Root[noDedupeFinallyRoot]()
	root.runErr = errors.New("run failed")

	return root.runErr
}

func (l *noDedupeFinallyLeaf) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[noDedupeFinallyRoot]()
	root.leafSeen = append(root.leafSeen, err)

	return nil
}

type suppressedCoderAndUsageRoot struct {
	Mid conga.Command[suppressedCoderAndUsageMid] `summary:"Mid"`

	primaryErr      error
	suppressedCoder error
}

func (r *suppressedCoderAndUsageRoot) Finally(_ context.Context, session *conga.Session, _ error) error {
	return session.UsageError("suppressed usage")
}

type suppressedCoderAndUsageMid struct {
	Leaf conga.Command[suppressedCoderAndUsageLeaf] `summary:"Leaf"`
}

func (m *suppressedCoderAndUsageMid) Finally(_ context.Context, session *conga.Session, _ error) error {
	root := session.Root[suppressedCoderAndUsageRoot]()
	root.suppressedCoder = &matrixCodedError{message: "suppressed coder", code: 75}

	return root.suppressedCoder
}

type suppressedCoderAndUsageLeaf struct{}

func (l *suppressedCoderAndUsageLeaf) Run(_ context.Context, session *conga.Session) error {
	root := session.Root[suppressedCoderAndUsageRoot]()
	root.primaryErr = &matrixCodedError{message: "primary failure", note: "primary note", code: 19}

	return root.primaryErr
}

func (l *suppressedCoderAndUsageLeaf) Finally(_ context.Context, _ *conga.Session, _ error) error {
	return nil
}

func TestLifecycle_FinallyErrorMatrix(t *testing.T) {
	t.Parallel()

	t.Run("lone Finally failure on successful run is returned unwrapped", func(t *testing.T) {
		t.Parallel()

		var (
			stderrBuffer bytes.Buffer
			exitCode     = -1
		)

		cli := new(loneFinallyFailureRoot)
		app := conga.New(cli).
			Name("app").
			Stderr(&stderrBuffer).
			ExitFunc(func(code int) { exitCode = code }).
			Args([]string{"mid", "leaf"})

		err := app.RunContext(t.Context())

		assertx.Same(t, cli.finallyErr, err)
		assert.Equal(t, "close failed", err.Error())
		assert.Equal(t, []error{nil}, cli.leafSeen)
		assert.Equal(t, []error{nil}, cli.midSeen)
		assert.Equal(t, []error{nil}, cli.rootSeen)

		app.Exit(err)

		assert.Equal(t, 42, exitCode)
		assert.Equal(t, "app: error: close failed\n", stderrBuffer.String())
	})

	t.Run("multiple Finally failures on successful run use first as primary", func(t *testing.T) {
		t.Parallel()

		var (
			stderrBuffer bytes.Buffer
			exitCode     = -1
		)

		cli := new(multipleFinallyFailuresRoot)
		app := conga.New(cli).
			Name("app").
			Stderr(&stderrBuffer).
			ExitFunc(func(code int) { exitCode = code }).
			Args([]string{"mid", "leaf"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "leaf close failed\nroot close failed", err.Error())
		assert.IsError(t, err, cli.leafErr)
		assert.NotIsError(t, err, cli.rootErr)
		assert.Equal(t, []error{nil}, cli.leafSeen)
		assert.Equal(t, []error{nil}, cli.midSeen)
		assert.Equal(t, []error{nil}, cli.rootSeen)

		members := conga.DiagnosticOf(err).Members()
		assertx.Len(t, members, 2)
		assert.Equal(t, "leaf close failed", members[0].Message())
		assert.Equal(t, "root close failed", members[1].Message())

		app.Exit(err)

		assert.Equal(t, 21, exitCode)
		assert.Equal(t, "app: error: leaf close failed\napp: error: root close failed\n", stderrBuffer.String())
	})

	t.Run("failing stage at each level passes stage error only to initialized ancestors", func(t *testing.T) {
		t.Parallel()

		stageCases := []struct {
			name        string
			failAt      string
			wantLeafFin bool
			wantMidFin  bool
			wantRootFin bool
			wantError   string
		}{
			{
				name:      "Root.PreRun",
				failAt:    "root-prerun",
				wantError: "stage boom",
			},
			{
				name:        "Mid.PreRun",
				failAt:      "mid-prerun",
				wantRootFin: true,
				wantError:   "stage boom\nroot finally failed",
			},
			{
				name:        "Leaf.PreRun",
				failAt:      "leaf-prerun",
				wantMidFin:  true,
				wantRootFin: true,
				wantError:   "stage boom\nmid finally failed\nroot finally failed",
			},
			{
				name:        "Leaf.Run",
				failAt:      "leaf-run",
				wantLeafFin: true,
				wantMidFin:  true,
				wantRootFin: true,
				wantError:   "stage boom\nleaf finally failed\nmid finally failed\nroot finally failed",
			},
			{
				name:        "Leaf.PostRun",
				failAt:      "leaf-postrun",
				wantLeafFin: true,
				wantMidFin:  true,
				wantRootFin: true,
				wantError:   "stage boom\nleaf finally failed\nmid finally failed\nroot finally failed",
			},
			{
				name:        "Mid.PostRun",
				failAt:      "mid-postrun",
				wantLeafFin: true,
				wantMidFin:  true,
				wantRootFin: true,
				wantError:   "stage boom\nleaf finally failed\nmid finally failed\nroot finally failed",
			},
			{
				name:        "Root.PostRun",
				failAt:      "root-postrun",
				wantLeafFin: true,
				wantMidFin:  true,
				wantRootFin: true,
				wantError:   "stage boom\nleaf finally failed\nmid finally failed\nroot finally failed",
			},
		}

		for _, testCase := range stageCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				cli := new(stageMatrixRoot)
				app := conga.New(cli).Args([]string{
					"--fail-at", testCase.failAt,
					"mid",
					"leaf",
				})

				err := app.RunContext(t.Context())

				assert.Error(t, err)
				assert.Equal(t, testCase.wantError, err.Error())
				assert.IsError(t, err, cli.stageErr)

				if testCase.wantLeafFin {
					assert.Equal(t, []error{cli.stageErr}, cli.leafSeen)
					assert.NotIsError(t, err, cli.leafFinErr)
				} else {
					assert.Zero(t, cli.leafSeen)
				}

				if testCase.wantMidFin {
					assert.Equal(t, []error{cli.stageErr}, cli.midSeen)
					assert.NotIsError(t, err, cli.midFinErr)
				} else {
					assert.Zero(t, cli.midSeen)
				}

				if testCase.wantRootFin {
					assert.Equal(t, []error{cli.stageErr}, cli.rootSeen)
					assert.NotIsError(t, err, cli.rootFinErr)
				} else {
					assert.Zero(t, cli.rootSeen)
				}
			})
		}
	})

	t.Run("no dedupe prints repeated and wrapped received error", func(t *testing.T) {
		t.Parallel()

		var (
			stderrBuffer bytes.Buffer
			exitCode     = -1
		)

		cli := new(noDedupeFinallyRoot)
		app := conga.New(cli).
			Name("app").
			Stderr(&stderrBuffer).
			ExitFunc(func(code int) { exitCode = code }).
			Args([]string{"mid", "leaf"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "run failed\nrun failed\ncleanup: run failed", err.Error())
		assert.IsError(t, err, cli.runErr)
		assert.Equal(t, []error{cli.runErr}, cli.leafSeen)
		assert.Equal(t, []error{cli.runErr}, cli.midSeen)
		assert.Equal(t, []error{cli.runErr}, cli.rootSeen)

		app.Exit(err)

		assert.Equal(t, 1, exitCode)
		assert.Equal(t, goldenLifecycleNoDedupeSuppressed, stderrBuffer.String())
	})

	t.Run("suppressed ExitCoder and UsageError do not override primary exit code or print usage block", func(t *testing.T) {
		t.Parallel()

		var (
			stderrBuffer bytes.Buffer
			exitCode     = -1
		)

		cli := new(suppressedCoderAndUsageRoot)
		app := conga.New(cli).
			Name("app").
			Stderr(&stderrBuffer).
			ExitFunc(func(code int) { exitCode = code }).
			Args([]string{"mid", "leaf"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "primary failure\nsuppressed coder\nsuppressed usage", err.Error())
		assert.IsError(t, err, cli.primaryErr)
		assert.NotIsError(t, err, cli.suppressedCoder)
		coded := assertx.ErrorAs[*matrixCodedError](t, err)
		assert.Equal(t, 19, coded.code)

		assertx.NotErrorAs[*conga.UsageError](t, err)
		assert.Equal(t, "", app.UsageBlock(err))

		app.Exit(err)

		assert.Equal(t, 19, exitCode)
		assert.Equal(t, goldenLifecycleSuppressedCoderAndUsage, stderrBuffer.String())
	})
}

type joinedPrimaryAndSuppressedRoot struct {
	Mid conga.Command[joinedPrimaryAndSuppressedMid] `summary:"Mid"`
}

type joinedPrimaryAndSuppressedMid struct {
	Leaf conga.Command[joinedPrimaryAndSuppressedLeaf] `summary:"Leaf"`
}

type joinedPrimaryAndSuppressedLeaf struct{}

func (*joinedPrimaryAndSuppressedLeaf) Run(_ context.Context, _ *conga.Session) error {
	return errors.Join(
		&matrixTaggedError{message: "first primary", note: "p1 note"},
		&matrixTaggedError{message: "second primary", hint: "p2 hint"},
	)
}

func (*joinedPrimaryAndSuppressedLeaf) Finally(_ context.Context, _ *conga.Session, _ error) error {
	return errors.Join(
		errors.New("first suppressed"),
		&matrixTaggedError{message: "second suppressed", origins: []string{"cleanup"}},
	)
}

type innerFinallyErrorRoot struct {
	Mid conga.Command[innerFinallyErrorMid] `summary:"Mid"`
}

type innerFinallyErrorMid struct {
	Leaf conga.Command[innerFinallyErrorLeaf] `summary:"Leaf"`
}

type innerFinallyErrorLeaf struct{}

func (*innerFinallyErrorLeaf) Run(_ context.Context, _ *conga.Session) error {
	return &matrixTaggedError{message: "inner run", note: "inner run note"}
}

func (*innerFinallyErrorLeaf) Finally(_ context.Context, _ *conga.Session, _ error) error {
	return &matrixTaggedError{message: "inner finally", hint: "inner fin hint"}
}

type joinedFinallyErrorRoot struct{}

func (*joinedFinallyErrorRoot) Run(ctx context.Context, _ *conga.Session) error {
	innerErr := conga.New[innerFinallyErrorRoot]().Args([]string{"mid", "leaf"}).RunContext(ctx)

	return errors.Join(innerErr, &matrixTaggedError{message: "outer extra", hint: "extra hint"})
}

type wrappedFinallyInnerRoot struct {
	Mid conga.Command[wrappedFinallyInnerMid] `summary:"Mid"`

	primaryErr error
	finallyErr error
}

type wrappedFinallyInnerMid struct {
	Leaf conga.Command[wrappedFinallyInnerLeaf] `summary:"Leaf"`
}

type wrappedFinallyInnerLeaf struct{}

func (*wrappedFinallyInnerLeaf) Run(_ context.Context, session *conga.Session) error {
	root := session.Root[wrappedFinallyInnerRoot]()
	root.primaryErr = errors.New("run failed")

	return root.primaryErr
}

func (*wrappedFinallyInnerLeaf) Finally(_ context.Context, session *conga.Session, _ error) error {
	root := session.Root[wrappedFinallyInnerRoot]()
	root.finallyErr = errors.New("finally failed")

	return root.finallyErr
}

type wrappedFinallyOuterRoot struct {
	primaryErr error
	finallyErr error
}

func (r *wrappedFinallyOuterRoot) Run(ctx context.Context, _ *conga.Session) error {
	inner := new(wrappedFinallyInnerRoot)
	innerErr := conga.New(inner).Args([]string{"mid", "leaf"}).RunContext(ctx)

	r.primaryErr = inner.primaryErr
	r.finallyErr = inner.finallyErr

	return fmt.Errorf("outer: %w", innerErr)
}

func TestLifecycle_FinallyRendering(t *testing.T) {
	t.Parallel()

	t.Run("joined primary and joined suppressed errors flatten with prefixes", func(t *testing.T) {
		t.Parallel()

		var (
			stderrBuffer bytes.Buffer
			exitCode     = -1
		)

		app := conga.New[joinedPrimaryAndSuppressedRoot]().
			Name("app").
			Stderr(&stderrBuffer).
			ExitFunc(func(code int) { exitCode = code }).
			Args([]string{"mid", "leaf"})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "first primary\nsecond primary\nfirst suppressed\nsecond suppressed", err.Error())
		assertx.Len(t, conga.DiagnosticOf(err).Members(), 4)

		app.Exit(err)

		assert.Equal(t, 1, exitCode)
		assert.Equal(t, goldenLifecycleJoinedPrimaryAndSuppressed, stderrBuffer.String())
	})

	t.Run("errors.Join containing a finallyError flattens suppressed errors with prefixes and lines", func(t *testing.T) {
		t.Parallel()

		var (
			stderrBuffer bytes.Buffer
			exitCode     = -1
		)

		app := conga.New[joinedFinallyErrorRoot]().
			Name("app").
			Stderr(&stderrBuffer).
			ExitFunc(func(code int) { exitCode = code }).
			Args([]string{})

		err := app.RunContext(t.Context())

		assert.Error(t, err)
		assert.Equal(t, "inner run\ninner finally\nouter extra", err.Error())

		members := conga.DiagnosticOf(err).Members()

		assertx.Len(t, members, 3)
		assert.Equal(t, "inner run", members[0].Message())
		assert.Equal(t, "inner run note", members[0].Note())
		assert.Equal(t, "inner finally", members[1].Message())
		assert.Equal(t, "inner fin hint", members[1].Hint())
		assert.Equal(t, "outer extra", members[2].Message())
		assert.Equal(t, "extra hint", members[2].Hint())

		app.Exit(err)

		assert.Equal(t, 1, exitCode)
		assert.Equal(t, "app: error: inner run\n  note: inner run note\napp: error: inner finally\n  hint: inner fin hint\napp: error: outer extra\n  hint: extra hint\n", stderrBuffer.String())
	})

	t.Run("fmt.Errorf wrapping a finallyError stays on single-error path", func(t *testing.T) {
		t.Parallel()

		var stderrBuffer bytes.Buffer

		cli := new(wrappedFinallyOuterRoot)
		app := conga.New(cli).
			Name("app").
			Stderr(&stderrBuffer).
			ExitFunc(func(int) {}).
			Args([]string{})

		err := app.RunContext(t.Context())
		app.Exit(err)

		assert.Equal(t, "outer: run failed\nfinally failed", err.Error())
		assert.IsError(t, err, cli.primaryErr)
		assert.NotIsError(t, err, cli.finallyErr)
		assertx.Len(t, conga.DiagnosticOf(err).Members(), 1)
		assert.Equal(t, "app: error: outer: run failed\nfinally failed\n", stderrBuffer.String())
	})
}

type panicStageRoot struct {
	Mid conga.Command[panicStageMid] `summary:"Mid"`

	rootSeen []error
	midSeen  []error
	leafSeen []error
}

func (r *panicStageRoot) Finally(_ context.Context, _ *conga.Session, err error) error {
	r.rootSeen = append(r.rootSeen, err)

	return errors.New("root cleanup failed")
}

type panicStageMid struct {
	Leaf conga.Command[panicStageLeaf] `summary:"Leaf"`
}

func (m *panicStageMid) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicStageRoot]()
	root.midSeen = append(root.midSeen, err)

	return nil
}

type panicStageLeaf struct{}

func (*panicStageLeaf) Run(_ context.Context, _ *conga.Session) error {
	panic("boom")
}

func (*panicStageLeaf) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicStageRoot]()
	root.leafSeen = append(root.leafSeen, err)

	return &matrixTaggedError{message: "leaf cleanup failed", hint: "check disk"}
}

type panicUncomparableRoot struct {
	Mid conga.Command[panicUncomparableMid] `summary:"Mid"`

	leafSeen []error
}

type panicUncomparableMid struct {
	Leaf conga.Command[panicUncomparableLeaf] `summary:"Leaf"`
}

type panicUncomparableLeaf struct{}

func (*panicUncomparableLeaf) Run(_ context.Context, _ *conga.Session) error {
	panic([]int{1, 2})
}

func (*panicUncomparableLeaf) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicUncomparableRoot]()
	root.leafSeen = append(root.leafSeen, err)

	return errors.New("cleanup error")
}

type panicMidPreRunRoot struct {
	Mid conga.Command[panicMidPreRunMid] `summary:"Mid"`

	rootSeen []error
	midSeen  []error
	leafSeen []error
}

func (r *panicMidPreRunRoot) Finally(_ context.Context, _ *conga.Session, err error) error {
	r.rootSeen = append(r.rootSeen, err)

	return nil
}

type panicMidPreRunMid struct {
	Leaf conga.Command[panicMidPreRunLeaf] `summary:"Leaf"`
}

func (*panicMidPreRunMid) PreRun(_ context.Context, _ *conga.Session) error {
	panic("mid prerun panic")
}

func (*panicMidPreRunMid) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicMidPreRunRoot]()
	root.midSeen = append(root.midSeen, err)

	return nil
}

type panicMidPreRunLeaf struct{}

func (*panicMidPreRunLeaf) Run(_ context.Context, _ *conga.Session) error { return nil }

func (*panicMidPreRunLeaf) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicMidPreRunRoot]()
	root.leafSeen = append(root.leafSeen, err)

	return nil
}

type panicMidPostRunRoot struct {
	Mid conga.Command[panicMidPostRunMid] `summary:"Mid"`

	rootSeen []error
	midSeen  []error
	leafSeen []error
}

func (r *panicMidPostRunRoot) Finally(_ context.Context, _ *conga.Session, err error) error {
	r.rootSeen = append(r.rootSeen, err)

	return nil
}

type panicMidPostRunMid struct {
	Leaf conga.Command[panicMidPostRunLeaf] `summary:"Leaf"`
}

func (*panicMidPostRunMid) PostRun(_ context.Context, _ *conga.Session) error {
	panic("postrun panic")
}

func (*panicMidPostRunMid) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicMidPostRunRoot]()
	root.midSeen = append(root.midSeen, err)

	return nil
}

type panicMidPostRunLeaf struct{}

func (*panicMidPostRunLeaf) Run(_ context.Context, _ *conga.Session) error { return nil }

func (*panicMidPostRunLeaf) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicMidPostRunRoot]()
	root.leafSeen = append(root.leafSeen, err)

	return nil
}

type panicLeafFinallyRoot struct {
	Mid conga.Command[panicLeafFinallyMid] `summary:"Mid"`

	rootSeen []error
	midSeen  []error
	leafSeen []error
}

func (r *panicLeafFinallyRoot) Finally(_ context.Context, _ *conga.Session, err error) error {
	r.rootSeen = append(r.rootSeen, err)

	return nil
}

type panicLeafFinallyMid struct {
	Leaf conga.Command[panicLeafFinallyLeaf] `summary:"Leaf"`
}

func (*panicLeafFinallyMid) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicLeafFinallyRoot]()
	root.midSeen = append(root.midSeen, err)

	return errors.New("mid cleanup err")
}

type panicLeafFinallyLeaf struct{}

func (*panicLeafFinallyLeaf) Run(_ context.Context, _ *conga.Session) error { return nil }

func (*panicLeafFinallyLeaf) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicLeafFinallyRoot]()
	root.leafSeen = append(root.leafSeen, err)

	panic("leaf finally panic")
}

type panicMidFinallyAfterErrRoot struct {
	Mid conga.Command[panicMidFinallyAfterErrMid] `summary:"Mid"`

	stageErr error
	rootSeen []error
	midSeen  []error
	leafSeen []error
}

func (r *panicMidFinallyAfterErrRoot) Finally(_ context.Context, session *conga.Session, err error) error {
	r.rootSeen = append(r.rootSeen, err)

	return session.UsageError("bad usage during panic")
}

type panicMidFinallyAfterErrMid struct {
	Leaf conga.Command[panicMidFinallyAfterErrLeaf] `summary:"Leaf"`
}

func (*panicMidFinallyAfterErrMid) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicMidFinallyAfterErrRoot]()
	root.midSeen = append(root.midSeen, err)

	panic("mid finally panic")
}

type panicMidFinallyAfterErrLeaf struct{}

func (*panicMidFinallyAfterErrLeaf) Run(_ context.Context, session *conga.Session) error {
	root := session.Root[panicMidFinallyAfterErrRoot]()
	root.stageErr = errors.New("stage failed")

	return root.stageErr
}

func (*panicMidFinallyAfterErrLeaf) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicMidFinallyAfterErrRoot]()
	root.leafSeen = append(root.leafSeen, err)

	return errors.New("leaf cleanup err")
}

type panicTwoFinallyRoot struct {
	Mid conga.Command[panicTwoFinallyMid] `summary:"Mid"`

	rootSeen []error
	midSeen  []error
	leafSeen []error
}

func (r *panicTwoFinallyRoot) Finally(_ context.Context, _ *conga.Session, err error) error {
	r.rootSeen = append(r.rootSeen, err)

	return nil
}

type panicTwoFinallyMid struct {
	Leaf conga.Command[panicTwoFinallyLeaf] `summary:"Leaf"`
}

func (*panicTwoFinallyMid) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicTwoFinallyRoot]()
	root.midSeen = append(root.midSeen, err)

	panic("mid boom")
}

type panicTwoFinallyLeaf struct{}

func (*panicTwoFinallyLeaf) Run(_ context.Context, _ *conga.Session) error { return nil }

func (*panicTwoFinallyLeaf) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicTwoFinallyRoot]()
	root.leafSeen = append(root.leafSeen, err)

	panic("leaf boom")
}

type panicStageAndTwoFinallyRoot struct {
	Mid conga.Command[panicStageAndTwoFinallyMid] `summary:"Mid"`

	rootSeen []error
	midSeen  []error
	leafSeen []error
}

func (r *panicStageAndTwoFinallyRoot) Finally(_ context.Context, _ *conga.Session, err error) error {
	r.rootSeen = append(r.rootSeen, err)

	return nil
}

type panicStageAndTwoFinallyMid struct {
	Leaf conga.Command[panicStageAndTwoFinallyLeaf] `summary:"Leaf"`
}

func (*panicStageAndTwoFinallyMid) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicStageAndTwoFinallyRoot]()
	root.midSeen = append(root.midSeen, err)

	panic("mid boom")
}

type panicStageAndTwoFinallyLeaf struct{}

func (*panicStageAndTwoFinallyLeaf) Run(_ context.Context, _ *conga.Session) error {
	panic("stage boom")
}

func (*panicStageAndTwoFinallyLeaf) Finally(_ context.Context, session *conga.Session, err error) error {
	root := session.Root[panicStageAndTwoFinallyRoot]()
	root.leafSeen = append(root.leafSeen, err)

	panic("leaf boom")
}

type panicUsageFinallyRoot struct {
	Mid conga.Command[panicUsageFinallyMid] `summary:"Mid"`
}

type panicUsageFinallyMid struct {
	Leaf conga.Command[panicUsageFinallyLeaf] `summary:"Leaf"`
}

type panicUsageFinallyLeaf struct{}

func (*panicUsageFinallyLeaf) Run(_ context.Context, _ *conga.Session) error {
	panic("stage crash")
}

func (*panicUsageFinallyLeaf) Finally(_ context.Context, session *conga.Session, _ error) error {
	return session.UsageError("bad flag in cleanup")
}

func TestLifecycle_Panic(t *testing.T) {
	t.Parallel()

	t.Run("stage panic runs initialized Finally hooks with panicError, writes hook errors, and repanics", func(t *testing.T) {
		t.Parallel()

		var stderrBuffer bytes.Buffer

		cli := new(panicStageRoot)
		app := conga.New(cli).
			Name("app").
			Stderr(&stderrBuffer).
			Args([]string{"mid", "leaf"})

		stack := capturePanicStack(t, "boom", func() {
			_ = app.RunContext(t.Context())
		})

		assertx.Len(t, cli.leafSeen, 1)
		assertx.Len(t, cli.midSeen, 1)
		assertx.Len(t, cli.rootSeen, 1)
		assert.Equal(t, "panic: boom", cli.leafSeen[0].Error())
		assert.Equal(t, "panic: boom", cli.midSeen[0].Error())
		assert.Equal(t, "panic: boom", cli.rootSeen[0].Error())
		assert.Equal(t, "app: error: leaf cleanup failed\n  hint: check disk\napp: error: root cleanup failed\n", stderrBuffer.String())
		assert.Contains(t, stack, "(*panicStageLeaf).Run")
	})

	t.Run("stage panic with uncomparable value runs hooks and repanics with same slice", func(t *testing.T) {
		t.Parallel()

		var stderrBuffer bytes.Buffer

		panicValue := []int{1, 2}
		cli := new(panicUncomparableRoot)
		app := conga.New(cli).
			Name("app").
			Stderr(&stderrBuffer).
			Args([]string{"mid", "leaf"})

		assertx.PanicsWithValue(t, panicValue, func() {
			_ = app.RunContext(t.Context())
		})

		assertx.Len(t, cli.leafSeen, 1)
		assert.Equal(t, "panic: [1 2]", cli.leafSeen[0].Error())
		assert.Equal(t, "app: error: cleanup error\n", stderrBuffer.String())
	})

	t.Run("Mid.PreRun panic skips Mid.Finally and Leaf.Finally and runs Root.Finally", func(t *testing.T) {
		t.Parallel()

		cli := new(panicMidPreRunRoot)
		app := conga.New(cli).Name("app").Args([]string{"mid", "leaf"})

		assertx.PanicsWithValue(t, "mid prerun panic", func() {
			_ = app.RunContext(t.Context())
		})

		assert.Zero(t, cli.leafSeen)
		assert.Zero(t, cli.midSeen)
		assertx.Len(t, cli.rootSeen, 1)
		assert.Equal(t, "panic: mid prerun panic", cli.rootSeen[0].Error())
	})

	t.Run("PostRun panic runs all initialized Finally hooks", func(t *testing.T) {
		t.Parallel()

		cli := new(panicMidPostRunRoot)
		app := conga.New(cli).Name("app").Args([]string{"mid", "leaf"})

		assertx.PanicsWithValue(t, "postrun panic", func() {
			_ = app.RunContext(t.Context())
		})

		assertx.Len(t, cli.leafSeen, 1)
		assertx.Len(t, cli.midSeen, 1)
		assertx.Len(t, cli.rootSeen, 1)
		assert.Equal(t, "panic: postrun panic", cli.leafSeen[0].Error())
	})

	t.Run("panic in Finally hook on successful run passes panicError to ancestors", func(t *testing.T) {
		t.Parallel()

		var stderrBuffer bytes.Buffer

		cli := new(panicLeafFinallyRoot)
		app := conga.New(cli).
			Name("app").
			Stderr(&stderrBuffer).
			Args([]string{"mid", "leaf"})

		stack := capturePanicStack(t, "leaf finally panic", func() {
			_ = app.RunContext(t.Context())
		})

		assertx.Len(t, cli.leafSeen, 1)
		assertx.Len(t, cli.midSeen, 1)
		assertx.Len(t, cli.rootSeen, 1)
		assert.Equal(t, []error{nil}, cli.leafSeen)
		assert.Equal(t, "panic: leaf finally panic", cli.midSeen[0].Error())
		assert.Equal(t, "panic: leaf finally panic", cli.rootSeen[0].Error())
		assert.Equal(t, "app: error: mid cleanup err\n", stderrBuffer.String())
		assert.Contains(t, stack, "(*panicLeafFinallyLeaf).Finally")
	})

	t.Run("panic in Finally hook after normal stage error writes stage error first without usage block", func(t *testing.T) {
		t.Parallel()

		var stderrBuffer bytes.Buffer

		cli := new(panicMidFinallyAfterErrRoot)
		app := conga.New(cli).
			Name("app").
			Stderr(&stderrBuffer).
			Args([]string{"mid", "leaf"})

		stack := capturePanicStack(t, "mid finally panic", func() {
			_ = app.RunContext(t.Context())
		})

		assertx.Len(t, cli.leafSeen, 1)
		assertx.Len(t, cli.midSeen, 1)
		assertx.Len(t, cli.rootSeen, 1)
		assert.Equal(t, []error{cli.stageErr}, cli.leafSeen)
		assert.Equal(t, []error{cli.stageErr}, cli.midSeen)
		assert.Equal(t, "panic: mid finally panic", cli.rootSeen[0].Error())
		assert.Equal(t, "app: error: stage failed\napp: error: leaf cleanup err\napp: error: bad usage during panic\n", stderrBuffer.String())
		assert.NotContains(t, stderrBuffer.String(), "Usage:")
		assert.Contains(t, stack, "(*panicMidFinallyAfterErrMid).Finally")
	})

	t.Run("panic in two Finally hooks after normal run passes mid panic to root once", func(t *testing.T) {
		t.Parallel()

		cli := new(panicTwoFinallyRoot)
		app := conga.New(cli).Name("app").Args([]string{"mid", "leaf"})

		stack := capturePanicStack(t, "mid boom", func() {
			_ = app.RunContext(t.Context())
		})

		assertx.Len(t, cli.leafSeen, 1)
		assertx.Len(t, cli.midSeen, 1)
		assertx.Len(t, cli.rootSeen, 1)
		assert.Equal(t, "panic: leaf boom", cli.midSeen[0].Error())
		assert.Equal(t, "panic: mid boom", cli.rootSeen[0].Error())
		assert.Contains(t, stack, "(*panicTwoFinallyLeaf).Finally")
		assert.Contains(t, stack, "(*panicTwoFinallyMid).Finally")
	})

	t.Run("panic in two Finally hooks after stage panic passes mid panic to root once", func(t *testing.T) {
		t.Parallel()

		cli := new(panicStageAndTwoFinallyRoot)
		app := conga.New(cli).Name("app").Args([]string{"mid", "leaf"})

		stack := capturePanicStack(t, "mid boom", func() {
			_ = app.RunContext(t.Context())
		})

		assertx.Len(t, cli.leafSeen, 1)
		assertx.Len(t, cli.midSeen, 1)
		assertx.Len(t, cli.rootSeen, 1)
		assert.Equal(t, "panic: stage boom", cli.leafSeen[0].Error())
		assert.Equal(t, "panic: leaf boom", cli.midSeen[0].Error())
		assert.Equal(t, "panic: mid boom", cli.rootSeen[0].Error())
		assert.Contains(t, stack, "(*panicStageAndTwoFinallyLeaf).Run")
		assert.Contains(t, stack, "(*panicStageAndTwoFinallyLeaf).Finally")
		assert.Contains(t, stack, "(*panicStageAndTwoFinallyMid).Finally")
	})

	t.Run("panic path with UsageError prints line only without usage block", func(t *testing.T) {
		t.Parallel()

		var stderrBuffer bytes.Buffer

		app := conga.New[panicUsageFinallyRoot]().
			Name("app").
			Stderr(&stderrBuffer).
			Args([]string{"mid", "leaf"})

		assertx.PanicsWithValue(t, "stage crash", func() {
			_ = app.RunContext(t.Context())
		})

		assert.Equal(t, "app: error: bad flag in cleanup\n", stderrBuffer.String())
		assert.NotContains(t, stderrBuffer.String(), "Usage:")
	})
}

type panicColorRoot struct {
	Mid conga.Command[panicColorMid] `summary:"Mid"`
}

type panicColorMid struct {
	Leaf conga.Command[panicColorLeaf] `summary:"Leaf"`
}

type panicColorLeaf struct{}

func (*panicColorLeaf) Run(_ context.Context, _ *conga.Session) error {
	panic("boom")
}

func (*panicColorLeaf) Finally(_ context.Context, _ *conga.Session, _ error) error {
	return &matrixTaggedError{message: "cleanup failed", hint: "check disk"}
}

func TestLifecycle_Panic_ColorOutput(t *testing.T) {
	t.Setenv("CONGA_COLOR", "1")

	var stderrBuffer bytes.Buffer

	app := conga.New[panicColorRoot]().
		Name("app").
		Stderr(&stderrBuffer).
		Args([]string{"mid", "leaf"})

	assertx.PanicsWithValue(t, "boom", func() {
		_ = app.RunContext(t.Context())
	})

	assert.Equal(t, "app: \x1b[1;31merror:\x1b[0m cleanup failed\n  \x1b[1;36mhint:\x1b[0m check disk\n", stderrBuffer.String())
}

type runCancelsContextCLI struct {
	ctxErr      func() error
	ctxErrInRun error
	afterDone   chan struct{}
}

func (c *runCancelsContextCLI) Run(ctx context.Context, _ *conga.Session) error {
	c.ctxErr = ctx.Err
	c.ctxErrInRun = ctx.Err()
	c.afterDone = make(chan struct{})

	context.AfterFunc(ctx, func() {
		close(c.afterDone)
	})

	return nil
}

func TestLifecycle_AppRunCancelsContextOnReturn(t *testing.T) {
	t.Parallel()

	cli := new(runCancelsContextCLI)
	app := conga.New(cli).Name("app").Args([]string{})

	err := app.Run()

	assert.NoError(t, err)
	assert.NoError(t, cli.ctxErrInRun)
	assert.IsError(t, cli.ctxErr(), context.Canceled)

	select {
	case <-cli.afterDone:
	case <-time.After(time.Second):
		t.Fatal("context.AfterFunc did not fire after App.Run returned")
	}
}

func capturePanicStack(t *testing.T, expected any, action func()) string {
	t.Helper()

	var stack string

	func() {
		defer func() {
			t.Helper()

			recovered := recover()
			if recovered == nil {
				t.Fatal("Expected function to panic")

				return
			}

			assert.Equal(t, expected, recovered)

			stack = string(debug.Stack())
		}()

		action()
	}()

	return stack
}

// hookLevel rejects the value "reject", so a run that validates its values
// fails on it.
type hookLevel string

func (l hookLevel) Validate(_ context.Context) error {
	if l == "reject" {
		return errors.New("level is rejected")
	}

	return nil
}

type builtinHooksRoot struct {
	Level conga.OptionalFlag[hookLevel] `name:"level"`

	Work    conga.Command[builtinHooksWorkCmd] `summary:"Work"`
	Help    conga.HelpCommand                  `summary:"Show help for a command"`
	Version conga.VersionCommand               `summary:"Show version information"`

	calls []string
}

func (r *builtinHooksRoot) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	r.calls = append(r.calls, "root.Bootstrap")

	return nil
}

func (r *builtinHooksRoot) Validate(_ context.Context, _ *conga.Session) error {
	r.calls = append(r.calls, "root.Validate")

	return nil
}

func (r *builtinHooksRoot) PreRun(_ context.Context, _ *conga.Session) error {
	r.calls = append(r.calls, "root.PreRun")

	return nil
}

func (r *builtinHooksRoot) PostRun(_ context.Context, _ *conga.Session) error {
	r.calls = append(r.calls, "root.PostRun")

	return nil
}

func (r *builtinHooksRoot) Finally(_ context.Context, _ *conga.Session, _ error) error {
	r.calls = append(r.calls, "root.Finally")

	return nil
}

type builtinHooksWorkCmd struct {
	calls *[]string
}

func (c *builtinHooksWorkCmd) Bootstrap(_ context.Context, _ *conga.Bootstrap) error {
	c.record("work.Bootstrap")

	return nil
}

func (c *builtinHooksWorkCmd) Validate(_ context.Context, _ *conga.Session) error {
	c.record("work.Validate")

	return nil
}

func (c *builtinHooksWorkCmd) PreRun(_ context.Context, _ *conga.Session) error {
	c.record("work.PreRun")

	return nil
}

func (c *builtinHooksWorkCmd) Run(_ context.Context, session *conga.Session) error {
	c.record("work.Run")

	_, err := fmt.Fprintln(session.Stdout(), "worked")

	return err
}

func (c *builtinHooksWorkCmd) PostRun(_ context.Context, _ *conga.Session) error {
	c.record("work.PostRun")

	return nil
}

func (c *builtinHooksWorkCmd) Finally(_ context.Context, _ *conga.Session, _ error) error {
	c.record("work.Finally")

	return nil
}

func (c *builtinHooksWorkCmd) record(call string) {
	*c.calls = append(*c.calls, call)
}

type builtinHooksCLI struct {
	builtinHooksRoot
}

type builtinHooksGates struct {
	Preview bool `name:"preview"`
}

type builtinHooksFeaturesCLI struct {
	builtinHooksRoot

	Features conga.Features[builtinHooksGates] `flag:"feature-gates"`
}

type builtinHooksCase struct {
	name          string
	args          []string
	firstLine     string
	calls         []string
	featuresCalls []string
}

func assertBuiltinHooks[T any](t *testing.T, app *conga.App[T], root *builtinHooksRoot, firstLine string, calls []string) {
	t.Helper()

	var stdoutBuffer bytes.Buffer

	root.Work.Get().calls = &root.calls

	err := app.Name("tool").
		Version("1.2.3").
		EnableWhy(conga.WhyOptionJSON()).
		Stdout(&stdoutBuffer).
		Run()

	assert.NoError(t, err)

	// The text up to the first newline or comma tells which request answered.
	line, _, _ := strings.Cut(stdoutBuffer.String(), "\n")
	line, _, _ = strings.Cut(line, ",")
	assert.Equal(t, firstLine, line)
	assert.Equal(t, calls, root.calls)
}

// TestLifecycle_BuiltinRequestsSkipHooks covers each request with and without
// a conga.Features field on the root.
func TestLifecycle_BuiltinRequestsSkipHooks(t *testing.T) {
	t.Parallel()

	lifecycle := []string{
		"root.Bootstrap", "work.Bootstrap",
		"root.Validate", "work.Validate",
		"root.PreRun", "work.PreRun",
		"work.Run",
		"work.PostRun", "root.PostRun",
		"work.Finally", "root.Finally",
	}
	both := []string{"root.Bootstrap", "work.Bootstrap"}
	rootOnly := []string{"root.Bootstrap"}
	versionLine := "tool has version 1.2.3 built with " + runtime.Version()

	cases := []builtinHooksCase{
		{name: "run", args: []string{"work"}, firstLine: "worked", calls: lifecycle, featuresCalls: lifecycle},
		{name: "help flag", args: []string{"--help", "--level=reject"}, firstLine: "Usage:", featuresCalls: rootOnly},
		{name: "help command", args: []string{"help", "work", "--level=reject"}, firstLine: "Work", featuresCalls: rootOnly},
		{name: "subcommand help flag", args: []string{"work", "--help", "--level=reject"}, firstLine: "Work", featuresCalls: both},
		{name: "version flag", args: []string{"--version", "--level=reject"}, firstLine: versionLine},
		{name: "version command", args: []string{"version", "--level=reject"}, firstLine: "tool:"},
		{name: "why", args: []string{"work", "--why", "--level=reject"}, firstLine: `Value provenance for "tool work":`, calls: both, featuresCalls: both},
		{name: "why json", args: []string{"work", "--why=json", "--level=reject"}, firstLine: `{"$schema":"https://conga.sh/schemas/why/v1.json"`, calls: both, featuresCalls: both},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cli := new(builtinHooksCLI)
			app := conga.New(cli).Args(testCase.args)

			assertBuiltinHooks(t, app, &cli.builtinHooksRoot, testCase.firstLine, testCase.calls)
		})

		t.Run(testCase.name+" with features", func(t *testing.T) {
			t.Parallel()

			cli := new(builtinHooksFeaturesCLI)
			app := conga.New(cli).EnableFeatures().Args(testCase.args)

			assertBuiltinHooks(t, app, &cli.builtinHooksRoot, testCase.firstLine, testCase.featuresCalls)
		})
	}

	t.Run("rejected value stops a run", func(t *testing.T) {
		t.Parallel()

		cli := new(builtinHooksCLI)
		cli.Work.Get().calls = &cli.calls
		app := conga.New(cli).Args([]string{"work", "--level", "reject"})

		err := app.Run()

		assert.Error(t, err)
		assert.Equal(t, `level is rejected for flag --level`, err.Error())
		assert.Equal(t, both, cli.calls)
	})
}

type brokenLayerGates struct {
	Preview bool `name:"preview"`
}

type brokenLayerCLI struct {
	Config   conga.ConfigFile                 `multi:"true"      short:"c"`
	Features conga.Features[brokenLayerGates] `config:"features" flag:"feature-gates"`
	Trace    conga.OptionalFlag[bool]         `feature:"preview" help:"Trace requests" name:"trace"`
}

func (c *brokenLayerCLI) Run(_ context.Context, _ *conga.Session) error {
	return nil
}

// TestLifecycle_HelpWithWhyKeepsLoadedConfig guards that --help beside --why
// renders the help screen --help alone renders: a feature that a loaded config
// file enables stays enabled when a later file fails to parse.
func TestLifecycle_HelpWithWhyKeepsLoadedConfig(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.json")
	brokenPath := filepath.Join(dir, "broken.json")

	assert.NoError(t, os.WriteFile(basePath, []byte(`{"features": {"preview": true}}`), 0o600))
	assert.NoError(t, os.WriteFile(brokenPath, []byte(`{`), 0o600))

	for _, request := range [][]string{{"--help"}, {"--help", "--why"}} {
		t.Run(strings.Join(request, " "), func(t *testing.T) {
			t.Parallel()

			var stdoutBuffer bytes.Buffer

			args := append([]string{
				"-c", basePath,
				"-c", brokenPath,
			}, request...)
			app := conga.New[brokenLayerCLI]().
				Name("tool").
				EnableFeatures().
				EnableWhy().
				RegisterDecoder(".json", json.Decode).
				Stdout(&stdoutBuffer).
				Args(args)

			err := app.Run()

			assert.NoError(t, err)
			assert.Equal(t, goldenLifecycleBrokenLayerHelp, stdoutBuffer.String())
		})
	}
}

type cancelledRunCLI struct {
	Work conga.Command[cancelledRunWorkCmd] `summary:"Work"`

	calls []string
}

func (r *cancelledRunCLI) Validate(_ context.Context, _ *conga.Session) error {
	r.calls = append(r.calls, "root.Validate")

	return nil
}

func (r *cancelledRunCLI) PreRun(_ context.Context, _ *conga.Session) error {
	r.calls = append(r.calls, "root.PreRun")

	return nil
}

func (r *cancelledRunCLI) PostRun(_ context.Context, _ *conga.Session) error {
	r.calls = append(r.calls, "root.PostRun")

	return nil
}

func (r *cancelledRunCLI) Finally(ctx context.Context, _ *conga.Session, err error) error {
	r.calls = append(r.calls, fmt.Sprintf("root.Finally(err=%v, ctx=%v)", err, ctx.Err()))

	return nil
}

// cancelledRunWorkCmd waits for cancellation in the stage --wait-in names.
type cancelledRunWorkCmd struct {
	WaitIn       conga.RequiredFlag[string] `enum:"Validate,PreRun,Run,PostRun" name:"wait-in"`
	IgnoreCancel conga.OptionalFlag[bool]   `name:"ignore-cancel"`
}

func (c *cancelledRunWorkCmd) Validate(ctx context.Context, session *conga.Session) error {
	return c.reach(ctx, session, "Validate")
}

func (c *cancelledRunWorkCmd) PreRun(ctx context.Context, session *conga.Session) error {
	return c.reach(ctx, session, "PreRun")
}

func (c *cancelledRunWorkCmd) Run(ctx context.Context, session *conga.Session) error {
	return c.reach(ctx, session, "Run")
}

func (c *cancelledRunWorkCmd) PostRun(ctx context.Context, session *conga.Session) error {
	return c.reach(ctx, session, "PostRun")
}

func (c *cancelledRunWorkCmd) Finally(ctx context.Context, session *conga.Session, err error) error {
	root := session.Root[cancelledRunCLI]()
	root.calls = append(root.calls, fmt.Sprintf("work.Finally(err=%v, ctx=%v)", err, ctx.Err()))

	return nil
}

func (c *cancelledRunWorkCmd) reach(ctx context.Context, session *conga.Session, stage string) error {
	root := session.Root[cancelledRunCLI]()
	root.calls = append(root.calls, "work."+stage)

	if c.WaitIn.Get() != stage {
		return nil
	}

	if _, err := fmt.Fprintln(session.Stdout(), "waiting"); err != nil {
		return err
	}

	<-ctx.Done()

	if c.IgnoreCancel.Get() {
		return nil
	}

	return ctx.Err()
}

// cancelOnWaiting cancels the run when the command reports that it is waiting.
type cancelOnWaiting struct {
	cancel context.CancelFunc
}

func (w cancelOnWaiting) Write(data []byte) (int, error) {
	if string(data) == "waiting\n" {
		w.cancel()
	}

	return len(data), nil
}

func TestLifecycle_CancellationReachesFinally(t *testing.T) {
	t.Parallel()

	const (
		rootFinally = "root.Finally(err=context canceled, ctx=context canceled)"
		workFinally = "work.Finally(err=context canceled, ctx=context canceled)"
	)

	cases := []struct {
		stage string
		calls []string
	}{
		{stage: "Validate", calls: []string{"root.Validate", "work.Validate"}},
		{stage: "PreRun", calls: []string{"root.Validate", "work.Validate", "root.PreRun", "work.PreRun", rootFinally}},
		{stage: "Run", calls: []string{"root.Validate", "work.Validate", "root.PreRun", "work.PreRun", "work.Run", workFinally, rootFinally}},
		{stage: "PostRun", calls: []string{"root.Validate", "work.Validate", "root.PreRun", "work.PreRun", "work.Run", "work.PostRun", workFinally, rootFinally}},
	}

	for _, testCase := range cases {
		t.Run(testCase.stage, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			cli := new(cancelledRunCLI)
			app := conga.New(cli).
				Stdout(cancelOnWaiting{cancel: cancel}).
				Args([]string{
					"work",
					"--wait-in", testCase.stage,
				})

			err := app.RunContext(ctx)

			assert.Error(t, err)
			assert.IsError(t, err, context.Canceled)
			assert.Equal(t, "context canceled", err.Error())
			assert.Equal(t, 1, app.ExitCode(err))
			assert.Equal(t, testCase.calls, cli.calls)
		})
	}
}

func TestLifecycle_IgnoredCancellationContinues(t *testing.T) {
	t.Parallel()

	for _, stage := range []string{"Validate", "PreRun", "Run", "PostRun"} {
		t.Run(stage, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			cli := new(cancelledRunCLI)
			app := conga.New(cli).
				Stdout(cancelOnWaiting{cancel: cancel}).
				Args([]string{
					"work",
					"--wait-in", stage,
					"--ignore-cancel",
				})

			err := app.RunContext(ctx)

			assert.NoError(t, err)
			assert.Equal(t, 0, app.ExitCode(err))
			assert.IsError(t, ctx.Err(), context.Canceled)
			assert.Equal(t, []string{
				"root.Validate", "work.Validate",
				"root.PreRun", "work.PreRun",
				"work.Run",
				"work.PostRun", "root.PostRun",
				"work.Finally(err=<nil>, ctx=context canceled)",
				"root.Finally(err=<nil>, ctx=context canceled)",
			}, cli.calls)
		})
	}
}
