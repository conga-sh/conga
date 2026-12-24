package binding_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
	"github.com/conga-sh/conga/internal/errlines"
	"github.com/conga-sh/conga/internal/spec"
)

// TestStructShapes is the catalogue of struct shapes that declare, or look like
// they declare, a container. Each scenario asserts that the container binds, or
// the exact startup error.

type shapeDirect struct {
	noopRunner

	Region conga.OptionalFlag[string]
}

type ShapeFlags struct {
	Region conga.OptionalFlag[string]
}

type shapeEmbedded struct {
	noopRunner
	ShapeFlags
}

type shapeWrapped struct {
	conga.OptionalFlag[string]
}

type shapeWrapperField struct {
	noopRunner

	Zone shapeWrapped
}

type shapeNamedExported struct {
	noopRunner

	Cloud ShapeFlags
}

type shapeNamedUnexported struct {
	noopRunner

	cloud ShapeFlags //nolint:unused // read reflectively by schema build
}

type shapeCommandStruct struct {
	noopRunner

	Deploy ShapeFlags
}

type ShapeTwo struct {
	conga.HelpCommand

	Region conga.OptionalFlag[string]
}

type shapeNamedExtra struct {
	noopRunner

	Extra ShapeTwo
}

type shapeNamedShared struct {
	noopRunner

	Opts Shared
}

type shapeEmbeddedPointer struct {
	noopRunner
	*ShapeFlags
}

type ShapeParent struct {
	conga.HelpCommand

	Verbose conga.OptionalFlag[bool]
}

type shapeEmbeddedParentPointer struct {
	noopRunner
	*ShapeParent
}

type shapeUnexportedContainer struct {
	noopRunner

	region conga.RequiredFlag[string] //nolint:unused // read reflectively by schema build
}

type shapeBlankContainer struct {
	noopRunner

	_ conga.RequiredFlag[string]
}

type shapeUnexportedInEmbed struct { //nolint:unused // read reflectively by schema build
	region conga.OptionalFlag[string]
}

type shapeUnexportedInEmbedCLI struct {
	noopRunner
	shapeUnexportedInEmbed //nolint:unused // read reflectively by schema build
}

type shapeBlankInEmbed struct { //nolint:unused // read reflectively by schema build
	_ conga.OptionalFlag[string]
}

type shapeBlankInEmbedCLI struct {
	noopRunner
	shapeBlankInEmbed //nolint:unused // read reflectively by schema build
}

type shapeNamedInEmbed struct {
	Cloud ShapeFlags
}

type shapeNamedInEmbedCLI struct {
	noopRunner
	shapeNamedInEmbed
}

type shapePointerField struct {
	noopRunner

	Region *conga.RequiredFlag[string]
}

type shapeEmbeddedPointerContainer struct {
	noopRunner
	*conga.OptionalFlag[string]
}

type shapePointerToWrapper struct {
	noopRunner

	Zone *Zone
}

type shapeTaggedEmbed struct {
	noopRunner
	cloudFlags `hidden:"true"`
}

type cloudFlags struct {
	Region conga.OptionalFlag[string]
}

type shapeTaggedExportedEmbed struct {
	noopRunner
	ShapeFlags `section:"Cloud"`
}

// A command may keep an unexported pointer to a container, or a named pointer to
// a struct, as state between hooks.
type shapeStatePointers struct {
	noopRunner

	region *conga.OptionalFlag[string] //nolint:unused // read reflectively by schema build
	root   *shapeStatePointers         //nolint:unused // read reflectively by schema build
	Cloud  *ShapeFlags
}

// A slice, array, or map of containers is not a container field.
type shapeCollections struct {
	noopRunner

	Slice []conga.OptionalFlag[string]
	Array [1]conga.OptionalFlag[string]
	Map   map[string]conga.OptionalFlag[string]
}

// A named type over a container has none of its methods, so code reading it does
// not compile.
type shapeDefinedType conga.RequiredFlag[string]

type shapeDefinedTypeCLI struct {
	noopRunner

	Region shapeDefinedType
}

type ServerConfig struct {
	Port int `default:"8080" env:"PORT"`
}

type shapeServerConfig struct {
	noopRunner
	ServerConfig
}

type shapeServer struct { //nolint:unused // read reflectively by schema build
	Region *conga.RequiredFlag[string]
}

type shapeServerState struct {
	noopRunner

	server shapeServer //nolint:unused // read reflectively by schema build
}

type ShapeDeps struct{ *ShapeParent }

type shapeDepsUnexported struct {
	noopRunner

	deps ShapeDeps //nolint:unused // read reflectively by schema build
}

type shapeDepsExported struct {
	noopRunner

	Deps ShapeDeps
}

type shapeCommandRef struct {
	*conga.Command[ConflictLeaf]
}

type shapeCommandRefUnexported struct {
	noopRunner

	ref shapeCommandRef //nolint:unused // read reflectively by schema build
}

type shapeCommandRefExported struct {
	noopRunner

	Ref  shapeCommandRef
	Path conga.RequiredArg[string]
}

type shapeFlagRef struct { //nolint:unused // read reflectively by schema build
	*conga.OptionalFlag[string]
}

type shapeFlagRefUnexported struct {
	noopRunner

	ref shapeFlagRef //nolint:unused // read reflectively by schema build
}

type ShapeNode struct {
	*ShapeNode

	Next *ShapeNode
}

type shapeSelfReferential struct {
	noopRunner
	ShapeNode
}

type Verbosity struct{ conga.Counter }

type LoggingFlags struct{ Verbosity }

// LoggingOverride promotes the marker of its pointer, which is shallower than
// the one in LoggingFlags.
type LoggingOverride struct {
	*conga.Counter
	LoggingFlags
}

type shapeNamedOverride struct {
	noopRunner

	Logging LoggingOverride
}

type shapeEmbeddedOverride struct {
	noopRunner
	LoggingOverride
}

// RegionWithParent holds one container by value and promotes the marker of the
// built-in in ShapeParent through a pointer, two levels down.
type RegionWithParent struct {
	*ShapeParent

	Region conga.OptionalFlag[string]
}

type shapeNamedRegionWithParent struct {
	noopRunner

	Deploy RegionWithParent
}

type shapeAuditor interface{ Audit(event string) }

// AuditedZone embeds an interface ahead of a type wrapping one container.
type AuditedZone struct {
	shapeAuditor
	Zone
}

type shapeAuditedZone struct {
	noopRunner

	Primary AuditedZone
}

type PointerRegion struct {
	Region *conga.OptionalFlag[string]
}

type shapePointerInEmbed struct {
	noopRunner
	PointerRegion
}

type PointerCloud struct{ *ShapeFlags }

type CloudProfile struct{ PointerCloud }

type shapePointerTwoLevels struct {
	noopRunner
	CloudProfile
}

const (
	namedStructHint = "embed the struct, or use conga.Command[T] for a subcommand"
	plainFieldHint  = "declare a flag, argument, command, config-file, features, or trailing-args container"
)

func assertSchemaError(t *testing.T, err error, message, note, hint string) {
	t.Helper()

	assert.EqualError(t, err, message)
	assert.Equal(t, note, errlines.Note(err))
	assert.Equal(t, hint, errlines.Hint(err))
	assert.True(t, spec.IsSchemaError(err))
}

func TestStructShapes(t *testing.T) {
	t.Parallel()

	t.Run("direct field binds", func(t *testing.T) {
		t.Parallel()

		cli := new(shapeDirect)
		app := conga.New(cli).Args([]string{"--region", "eu"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "eu", cli.Region.Get())
	})

	t.Run("embedded struct binds", func(t *testing.T) {
		t.Parallel()

		cli := new(shapeEmbedded)
		app := conga.New(cli).Args([]string{"--region", "eu"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "eu", cli.Region.Get())
	})

	t.Run("field of a type wrapping one container binds as it", func(t *testing.T) {
		t.Parallel()

		cli := new(shapeWrapperField)
		app := conga.New(cli).Args([]string{"--zone", "a"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "a", cli.Zone.Get())
	})

	t.Run("exported named struct field", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeNamedExported]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeNamedExported field Cloud: containers inside a named struct field are not supported",
			"",
			namedStructHint,
		)
	})

	t.Run("unexported named struct field", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeNamedUnexported]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeNamedUnexported field cloud: containers inside a named struct field are not supported",
			"",
			namedStructHint,
		)
	})

	t.Run("command struct declared without a command container", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeCommandStruct]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeCommandStruct field Deploy: containers inside a named struct field are not supported",
			"",
			namedStructHint,
		)
	})

	t.Run("named field of a type with two containers", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeNamedExtra]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeNamedExtra field Extra: containers inside a named struct field are not supported",
			"",
			namedStructHint,
		)
	})

	t.Run("named field of a type embedding two containers", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeNamedShared]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeNamedShared field Opts: containers inside a named struct field are not supported",
			"",
			namedStructHint,
		)
	})

	t.Run("named struct field inside an embed", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeNamedInEmbedCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeNamedInEmbedCLI field shapeNamedInEmbed.Cloud: containers inside a named struct field are not supported",
			"",
			namedStructHint,
		)
	})

	t.Run("embedded pointer to a struct", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeEmbeddedPointer]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeEmbeddedPointer field ShapeFlags: struct with containers must be embedded by value",
			"",
			"",
		)
	})

	t.Run("embedded pointer to a struct with a promoted marker", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeEmbeddedParentPointer]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeEmbeddedParentPointer field ShapeParent: struct with containers must be embedded by value",
			"",
			"",
		)
	})

	t.Run("unexported container", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeUnexportedContainer]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, "struct shapeUnexportedContainer field region: container field must be exported", "", "")
	})

	t.Run("blank container", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeBlankContainer]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, "struct shapeBlankContainer field _: container field must be exported", "", "")
	})

	t.Run("unexported container inside an embed", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeUnexportedInEmbedCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeUnexportedInEmbedCLI field shapeUnexportedInEmbed.region: container field must be exported",
			"",
			"",
		)
	})

	t.Run("blank container inside an embed", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeBlankInEmbedCLI]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeBlankInEmbedCLI field shapeBlankInEmbed._: container field must be exported",
			"",
			"",
		)
	})

	t.Run("pointer to a container", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapePointerField]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, "struct shapePointerField field Region: container field must not be a pointer", "", "")
	})

	t.Run("embedded pointer to a container", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeEmbeddedPointerContainer]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeEmbeddedPointerContainer field OptionalFlag: container field must not be a pointer",
			"",
			"",
		)
	})

	t.Run("pointer to a type wrapping one container", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapePointerToWrapper]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err, "struct shapePointerToWrapper field Zone: container field must not be a pointer", "", "")
	})

	t.Run("named field promoting a marker through a pointer", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeNamedOverride]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeNamedOverride field Logging: containers inside a named struct field are not supported",
			"",
			namedStructHint,
		)
	})

	t.Run("embed promoting a marker through a pointer", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeEmbeddedOverride]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeEmbeddedOverride field LoggingOverride.Counter: container field must not be a pointer",
			"",
			"",
		)
	})

	t.Run("named field promoting a marker through a pointer two levels down", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeNamedRegionWithParent]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapeNamedRegionWithParent field Deploy: containers inside a named struct field are not supported",
			"",
			namedStructHint,
		)
	})

	t.Run("pointer to a container inside an embed", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapePointerInEmbed]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapePointerInEmbed field PointerRegion.Region: container field must not be a pointer",
			"",
			"",
		)
	})

	t.Run("embedded pointer to a struct two levels down", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapePointerTwoLevels]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			"struct shapePointerTwoLevels field CloudProfile.PointerCloud.ShapeFlags: struct with containers must be embedded by value",
			"",
			"",
		)
	})

	t.Run("interface embedded beside a wrapped container", func(t *testing.T) {
		t.Parallel()

		cli := new(shapeAuditedZone)
		app := conga.New(cli).Args([]string{"--primary", "a"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "a", cli.Primary.Get())
	})

	t.Run("tag on an unexported embed", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeTaggedEmbed]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			`struct shapeTaggedEmbed field cloudFlags: tag "hidden" is not valid on a plain field`,
			"",
			plainFieldHint,
		)
	})

	t.Run("tag on an exported embed", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeTaggedExportedEmbed]().Args([]string{})

		err := app.RunContext(t.Context())

		assertSchemaError(t, err,
			`struct shapeTaggedExportedEmbed field ShapeFlags: tag "section" is not valid on a plain field`,
			"",
			plainFieldHint,
		)
	})

	t.Run("allowed tag on an unexported embed", func(t *testing.T) {
		t.Parallel()

		cli := new(shapeTaggedEmbed)
		app := conga.New(cli).AllowTags("hidden").Args([]string{"--region", "eu"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "eu", cli.Region.Get())
	})

	t.Run("state pointers start", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeStatePointers]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})

	t.Run("collections of containers are ignored", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeCollections]().Args([]string{"--slice", "a"})

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown flag "--slice"`)
	})

	t.Run("defined type over a container is ignored", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeDefinedTypeCLI]().Args([]string{"--region", "eu"})

		err := app.RunContext(t.Context())

		assertUsageError(t, err, `unknown flag "--region"`)
	})

	t.Run("embed without containers keeps its tags ignored", func(t *testing.T) {
		t.Parallel()

		cli := new(shapeServerConfig)
		app := conga.New(cli).Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Zero(t, cli.Port)
	})

	t.Run("named state struct holding a container pointer", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeServerState]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})

	t.Run("unexported named struct embedding a parent pointer", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeDepsUnexported]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})

	t.Run("exported named struct embedding a parent pointer", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeDepsExported]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})

	t.Run("unexported named struct embedding a command pointer", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeCommandRefUnexported]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})

	t.Run("exported named struct embedding a command pointer", func(t *testing.T) {
		t.Parallel()

		cli := new(shapeCommandRefExported)
		app := conga.New(cli).Args([]string{"a"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "a", cli.Path.Get())
	})

	t.Run("named struct embedding a flag pointer", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeFlagRefUnexported]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})

	t.Run("self-referential struct", func(t *testing.T) {
		t.Parallel()

		app := conga.New[shapeSelfReferential]().Args([]string{})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
	})
}
