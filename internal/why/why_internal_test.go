package why

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	_ "embed"

	"github.com/conga-sh/conga/internal/assertx"
	"github.com/conga-sh/conga/internal/spec"
)

var (
	// Golden formatted reports for origin disambiguation and directory-edge cases.
	//go:embed testdata/origin_disambiguation_disjoint.golden
	goldenOriginDisambiguationDisjoint string

	//go:embed testdata/origin_disambiguation_shared_prefix.golden
	goldenOriginDisambiguationSharedPrefix string

	//go:embed testdata/origin_edge_dot.golden
	goldenOriginEdgeDot string

	//go:embed testdata/origin_edge_parent.golden
	goldenOriginEdgeParent string

	//go:embed testdata/origin_edge_root_slash.golden
	goldenOriginEdgeRootSlash string
)

func TestRenderFeatureRows_AlignedColumns(t *testing.T) {
	t.Parallel()

	rows := []FeatureRow{
		{Name: "gentle-force", Value: "true", Source: "cli"},
		{Name: "x", Value: "0", Source: "default"},
	}

	output := renderFeatureRows(rows, newRenderContext(Report{}))

	assert.Equal(t, "\n"+
		"  FEATURE        VALUE   SOURCE\n"+
		"  gentle-force   true    cli\n"+
		"  x              0       default\n", output)
}

func TestRenderRows_MapEntriesWidenValueColumn(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{
			Label:      "--secrets",
			Value:      Redacted,
			Source:     "cli",
			Env:        "-",
			ConfigPath: "secrets",
			Entries:    []MapEntry{{Key: "token", Value: Redacted, Source: "cli"}},
		},
	}

	output := renderRows(rows, newRenderContext(Report{}))

	assert.Equal(t, "\n  FLAG        VALUE     SOURCE   ENV   CONFIG PATH\n"+
		"  --secrets   (1 key)            -     secrets\n"+
		"              └─ token=██████   cli\n", output)
}

func TestRenderRows_SourceDetailRendered(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{Label: "--port", Value: "9000", Source: "config", Detail: "app.json", Env: "-", ConfigPath: "port"},
	}

	output := renderRows(rows, newRenderContext(Report{}))

	assert.Equal(t, "\n  FLAG     VALUE   SOURCE              ENV   CONFIG PATH\n"+
		"  --port   9000    config (app.json)   -     port\n", output)
}

func TestRenderRows_SubRowsRendered(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{
			Label:      "--config-files",
			Value:      "(2 files)",
			Source:     "cli",
			Env:        "-",
			ConfigPath: "-",
			SubRows: []SubRow{
				{Value: "a.yaml", Source: "cli"},
				{Value: "b.yaml", Source: "cli"},
			},
		},
	}

	output := renderRows(rows, newRenderContext(Report{}))

	assert.Equal(t, "\n  FLAG             VALUE       SOURCE   ENV   CONFIG PATH\n"+
		"  --config-files   (2 files)   cli      -     -\n"+
		"                   ├─ a.yaml   cli\n"+
		"                   └─ b.yaml   cli\n", output)
}

func TestRenderRows_SubRowsUseParentValueCell(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{
			Label:      "--tags",
			Value:      "(2 values)",
			Source:     "cli",
			Env:        "-",
			ConfigPath: "tags",
			SubRows: []SubRow{
				{Value: "go"},
				{Value: "cli"},
			},
		},
	}

	output := renderRows(rows, newRenderContext(Report{}))

	assert.Equal(t, "\n  FLAG     VALUE        SOURCE   ENV   CONFIG PATH\n"+
		"  --tags   (2 values)   cli      -     tags\n"+
		"           ├─ go\n"+
		"           └─ cli\n", output)
}

func TestReport_Format_ShortensUniqueOriginBasename(t *testing.T) {
	t.Parallel()

	report := Report{
		Rows: []Row{
			{Label: "--port", Value: "9000", Source: "config", Detail: "/srv/app/config.yaml", Env: "-", ConfigPath: "port"},
		},
		ConfigPaths: []ConfigPath{
			{Path: "/srv/app/config.yaml", Status: "loaded"},
		},
	}

	output := report.Format()

	assert.Contains(t, output, "config (config.yaml)")
	assert.NotContains(t, output, "config (/srv/app/config.yaml)")
}

func TestReport_Format_DeduplicatesMixedSeparatorOrigins(t *testing.T) {
	t.Parallel()

	nativeBase := filepath.FromSlash("deploy/base.yaml")
	nativeProd := filepath.FromSlash("deploy/prod.yaml")

	report := Report{
		Rows: []Row{
			{
				Label:  "-c, --config-files",
				Value:  "(2 files)",
				Source: "cli",
				Detail: "--config-files",
				SubRows: []SubRow{
					{Value: "deploy/base.yaml", Source: "cli", Detail: "--config-files"},
					{Value: "deploy/prod.yaml", Source: "cli", Detail: "--config-files"},
				},
			},
			{Label: "--host", Value: "base.example.com", Source: "config", Detail: nativeBase, Env: "-", ConfigPath: "host"},
			{Label: "--port", Value: "9443", Source: "config", Detail: nativeProd, Env: "-", ConfigPath: "port"},
		},
		ConfigPaths: []ConfigPath{
			{Path: nativeBase, Status: "loaded"},
			{Path: nativeProd, Status: "loaded"},
		},
		ConfigExamples: []string{"deploy/prod.yaml", "deploy/base.yaml"},
	}

	output := report.Format()

	assert.Contains(t, output, "config (base.yaml)")
	assert.Contains(t, output, "config (prod.yaml)")
	assert.NotContains(t, output, "config ("+nativeBase+")")
	assert.NotContains(t, output, "config ("+nativeProd+")")
}

func TestReport_Format_DisambiguatesCollidingBasenames(t *testing.T) {
	t.Parallel()

	prodPath := filepath.FromSlash("/srv/prod/env/config.yaml")
	devPath := filepath.FromSlash("/srv/dev/env/config.yaml")

	report := Report{
		Rows: []Row{
			{Label: "--host", Value: "a", Source: "config", Detail: prodPath, Env: "-", ConfigPath: "host"},
			{Label: "--port", Value: "1", Source: "config", Detail: devPath, Env: "-", ConfigPath: "port"},
		},
		ConfigPaths: []ConfigPath{
			{Path: prodPath, Status: "loaded"},
			{Path: devPath, Status: "loaded"},
		},
	}

	output := report.Format()

	assert.Contains(t, output, "config ("+filepath.FromSlash("/srv/prod/.../config.yaml")+")")
	assert.Contains(t, output, "config ("+filepath.FromSlash("/srv/dev/.../config.yaml")+")")
}

func TestReport_Format_PreservesOriginScopeAnnotation(t *testing.T) {
	t.Parallel()

	report := Report{
		Rows: []Row{
			{Label: "--port", Value: "9000", Source: "config", Detail: "/srv/app/config.yaml", Scope: "profile dev", Env: "-", ConfigPath: "port"},
			{Label: "--host", Value: "localhost", Source: "config", Detail: "/srv/app/config.yaml", Scope: "profile prod", Env: "-", ConfigPath: "host"},
		},
		ConfigPaths: []ConfigPath{
			{Path: "/srv/app/config.yaml", Status: "loaded"},
		},
	}

	output := report.Format()

	assert.Contains(t, output, "config (config.yaml › profile dev)")
	assert.Contains(t, output, "config (config.yaml › profile prod)")
}

func TestReport_Format_ConfigPathOmitsDuplicateLoadedPath(t *testing.T) {
	t.Parallel()

	report := Report{
		ConfigPaths: []ConfigPath{
			{Path: "/srv/app/config.yaml", Status: "loaded"},
			{Path: "/srv/app", Status: "loaded", Loaded: "/srv/app/config.yaml"},
		},
	}

	output := report.Format()

	assert.Contains(t, output, "  /srv/app/config.yaml   loaded\n")
	assert.Contains(t, output, "  /srv/app               loaded: /srv/app/config.yaml")
}

func TestRenderRows_ColorColumnsAligned(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{Label: "--port", Value: "8080", Source: "cli", Env: "PORT", ConfigPath: "port"},
		{Label: "--host", Value: "pending", Source: "unset", Env: "-", ConfigPath: "host"},
	}

	output := renderRows(rows, newRenderContext(Report{Color: true}))

	assert.Equal(t, "\n  FLAG     VALUE     SOURCE   ENV    CONFIG PATH\n"+
		"  --port   8080      ● cli    PORT   port\n"+
		"  --host   pending   unset    -      host\n", stripANSI(output))
}

func stripANSI(text string) string {
	for _, escape := range []string{ansiReset, ansiBold, ansiDim, ansiGreen, ansiYellow, ansiCyan, ansiDarkGray} {
		text = strings.ReplaceAll(text, escape, "")
	}

	return text
}

func TestReport_FormatJSON(t *testing.T) {
	t.Parallel()

	report := Report{
		CommandPath: "cloudctl deploy worker",
		Rows: []Row{
			{
				Label:      "--port",
				Value:      "8080",
				Source:     "cli",
				Detail:     "",
				Env:        "PORT",
				ConfigPath: "server.port",
				Hidden:     false,
			},
			{
				Label:      "--headers",
				Value:      Redacted,
				Source:     "config",
				Detail:     "app.yaml",
				Env:        "-",
				ConfigPath: "headers",
				Hidden:     false,
				Entries: []MapEntry{
					{
						Key:    "timeout",
						Value:  "30s",
						Source: "config",
						Detail: "app.yaml",
					},
				},
			},
		},
		GlobalRows: []Row{
			{
				Label:      "--verbose",
				Value:      "true",
				Source:     "default",
				Detail:     "",
				Env:        "-",
				ConfigPath: "-",
				Hidden:     false,
			},
		},
		Features: []FeatureRow{
			{
				Name:   "streaming",
				Value:  "true",
				Source: "env",
				Detail: "FEATURE_STREAMING",
			},
		},
		ConfigDecoders: []string{".json", ".yaml"},
		ConfigPaths: []ConfigPath{
			{
				Path:        "/etc/app.yaml",
				Status:      "loaded",
				ProbedFiles: nil,
			},
			{
				Path:        "~/.config/app",
				Status:      "no config file",
				ProbedFiles: []string{"~/.config/app/config.json"},
			},
		},
		ConfigExamples: []string{"~/.config/app/config.json"},
		RedactedRows:   true,
	}

	jsonOutput := report.FormatJSON()

	expected := `{"$schema":"https://conga.sh/schemas/why/v1.json","schemaVersion":1,"command":"cloudctl deploy worker","redacted":true,"flags":[{"name":"port","value":"8080","source":"cli","env":"PORT","configPath":"server.port"},{"name":"headers","configPath":"headers","entries":[{"key":"timeout","value":"30s","source":"config","detail":"app.yaml"}]}],"globalFlags":[{"name":"verbose","value":"true","source":"default"}],"features":[{"name":"streaming","value":"true","source":"env","detail":"FEATURE_STREAMING"}],"config":{"decoders":[".json",".yaml"],"paths":[{"path":"/etc/app.yaml","status":"loaded"},{"path":"~/.config/app","status":"no_config_file","probedFiles":["~/.config/app/config.json"]}],"examples":["~/.config/app/config.json"]}}`

	assert.Equal(t, expected, jsonOutput)
}

func TestReport_FormatJSON_StructuredTypesAndRedaction(t *testing.T) {
	t.Parallel()

	report := Report{
		CommandPath:      "flowctl",
		Version:          "1.0.0",
		Timestamp:        "2026-10-18T00:00:00Z",
		WorkingDirectory: "/workspace/flow",
		RedactedRows:     true,
		Rows: []Row{
			{
				Name:     "file",
				Type:     "string[]",
				RawValue: []string{"/workspace/flow/pipeline.yaml", "/workspace/flow/pipeline.local.yaml"},
				Source:   "cli",
				Env:      "FLOWCTL_FILE",
			},
			{
				Name:       "parallelism",
				Type:       "int",
				RawValue:   2,
				Source:     "config",
				Detail:     "/workspace/flow/pipeline.local.yaml",
				Env:        "FLOWCTL_PARALLELISM",
				ConfigPath: "parallelism",
			},
			{
				Name:       "log-level",
				Type:       "string",
				RawValue:   "debug",
				Source:     "config",
				Detail:     "/workspace/flow/pipeline.local.yaml",
				Env:        "FLOWCTL_LOG_LEVEL",
				ConfigPath: "log-level",
			},
			{
				Name:       "env",
				Type:       "map",
				Source:     "config",
				Env:        "FLOWCTL_ENV",
				ConfigPath: "env",
				Redacted:   true,
				Entries: []MapEntry{
					{
						Key:      "DEPLOY_REGION",
						Redacted: true,
						Source:   "config",
						Detail:   "/workspace/flow/pipeline.local.yaml",
					},
					{
						Key:      "FLOW_ENV",
						RawValue: "ci",
						Value:    "ci",
						Source:   "config",
						Detail:   "/workspace/flow/pipeline.local.yaml",
					},
				},
			},
		},
		ConfigPaths: []ConfigPath{
			{
				Path:   "/workspace/flow/pipeline.yaml",
				Status: "loaded",
			},
			{
				Path:   "/workspace/flow/pipeline.local.yaml",
				Status: "loaded",
			},
		},
	}

	jsonOutput := report.FormatJSON()

	expected := `{"$schema":"https://conga.sh/schemas/why/v1.json","schemaVersion":1,"command":"flowctl","version":"1.0.0","timestamp":"2026-10-18T00:00:00Z","workingDirectory":"/workspace/flow","redacted":true,"flags":[{"name":"file","type":"string[]","value":["/workspace/flow/pipeline.yaml","/workspace/flow/pipeline.local.yaml"],"source":"cli","env":"FLOWCTL_FILE"},{"name":"parallelism","type":"int","value":2,"source":"config","detail":"/workspace/flow/pipeline.local.yaml","env":"FLOWCTL_PARALLELISM","configPath":"parallelism"},{"name":"log-level","type":"string","value":"debug","source":"config","detail":"/workspace/flow/pipeline.local.yaml","env":"FLOWCTL_LOG_LEVEL","configPath":"log-level"},{"name":"env","type":"map","redacted":true,"env":"FLOWCTL_ENV","configPath":"env","entries":[{"key":"DEPLOY_REGION","redacted":true,"value":null,"source":"config","detail":"/workspace/flow/pipeline.local.yaml"},{"key":"FLOW_ENV","value":"ci","source":"config","detail":"/workspace/flow/pipeline.local.yaml"}]}],"config":{"decoders":[],"paths":[{"path":"/workspace/flow/pipeline.yaml","status":"loaded"},{"path":"/workspace/flow/pipeline.local.yaml","status":"loaded"}]}}`

	assert.Equal(t, expected, jsonOutput)
}

func TestReport_Format_ScopeDoesNotLeakIntoOriginShortening(t *testing.T) {
	t.Parallel()

	report := Report{
		Rows: []Row{
			{
				Label:      "--port",
				Value:      "9000",
				Source:     "config",
				Detail:     "/srv/prod/pipelines/pipeline.yaml",
				Scope:      "jobs/deploy",
				Env:        "-",
				ConfigPath: "port",
			},
		},
		ConfigPaths: []ConfigPath{
			{Path: "/srv/prod/pipelines/pipeline.yaml", Status: "loaded"},
		},
	}

	output := report.Format()

	assert.Contains(t, output, "config (pipeline.yaml › jobs/deploy)")
	assert.NotContains(t, output, "config (deploy)")
}

func TestReport_FormatJSON_JoinsOriginAndScopeInDetail(t *testing.T) {
	t.Parallel()

	report := Report{
		CommandPath: "app",
		Rows: []Row{
			{
				Name:       "port",
				Label:      "--port",
				Value:      "9000",
				Source:     "config",
				Detail:     "pipeline.yaml",
				Scope:      "jobs/deploy",
				Env:        "-",
				ConfigPath: "port",
			},
			{
				Name:       "headers",
				Label:      "--headers",
				Source:     "config",
				Detail:     "pipeline.yaml",
				Env:        "-",
				ConfigPath: "headers",
				Entries: []MapEntry{
					{Key: "region", Value: "eu", Source: "config", Detail: "pipeline.yaml", Scope: "jobs/deploy"},
				},
			},
		},
		Features: []FeatureRow{
			{Name: "alpha", Value: "true", Source: "config", Detail: "pipeline.yaml", Scope: "jobs/deploy"},
		},
	}

	output := report.FormatJSON()

	assert.Contains(t, output, `"detail":"pipeline.yaml › jobs/deploy"`)
	assert.Equal(t, 3, strings.Count(output, `"detail":"pipeline.yaml › jobs/deploy"`))
}

func TestRenderFeatureRows_EnvColumn(t *testing.T) {
	t.Parallel()

	rows := []FeatureRow{
		{Name: "alpha", Value: "true", Source: "env", Env: "APP_ALPHA"},
		{Name: "beta", Value: "false", Source: "unset", Env: "-"},
		{Name: "gamma", Value: "false", Source: "unset"},
	}

	output := renderFeatureRows(rows, newRenderContext(Report{}))

	assert.Equal(t, "\n"+
		"  FEATURE   VALUE   SOURCE   ENV\n"+
		"  alpha     true    env      APP_ALPHA\n"+
		"  beta      false   unset    -\n"+
		"  gamma     false   unset    -\n", output)
}

func TestReport_FeatureSurfaceFooterCombinations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		flag *spec.Flag
		want string
	}{
		{name: "flag only", flag: &spec.Flag{Name: "feature-gates", ConfigKey: "-"}, want: "Set with --feature-gates key=value."},
		{name: "env only", flag: &spec.Flag{Name: "features", NoCLI: true, EnvVars: []string{"A", "B"}, ConfigKey: "-"}, want: "Set with A, B."},
		{name: "config only", flag: &spec.Flag{Name: "features", NoCLI: true, ConfigKey: "features"}, want: `Set with the "features" config section.`},
		{name: "flag and env", flag: &spec.Flag{Name: "feature-gates", EnvVars: []string{"A"}, ConfigKey: "-"}, want: "Set with --feature-gates key=value or A."},
		{name: "flag and config", flag: &spec.Flag{Name: "feature-gates", ConfigKey: "experiments"}, want: `Set with --feature-gates key=value or the "experiments" config section.`},
		{name: "all three", flag: &spec.Flag{Name: "feature-gates", EnvVars: []string{"A", "B"}, ConfigKey: "features"}, want: `Set with --feature-gates key=value, A, B, or the "features" config section.`},
		{name: "none", flag: &spec.Flag{Name: "features", NoCLI: true, ConfigKey: "-"}, want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			report := Report{
				Features:    []FeatureRow{{Name: "alpha", Value: "true", Source: "cli"}},
				FeatureFlag: test.flag,
			}

			output := report.Format()

			if test.want == "" {
				assert.NotContains(t, output, "Set with")
			} else {
				assert.Contains(t, output, "\n\n"+test.want)
				assert.HasSuffix(t, output, test.want)
			}
		})
	}
}

func TestReport_FeatureSurfaceJSONOmissionsAndPlacement(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		flag *spec.Flag
		want string
	}{
		{name: "flag only", flag: &spec.Flag{Name: "feature-gates", ConfigKey: "-"}, want: `{"flag":"feature-gates"}`},
		{name: "env only", flag: &spec.Flag{Name: "features", NoCLI: true, EnvVars: []string{"A", "B"}, ConfigKey: "-"}, want: `{"env":"A, B"}`},
		{name: "config only", flag: &spec.Flag{Name: "features", NoCLI: true, ConfigKey: "features"}, want: `{"configSection":"features"}`},
		{name: "all three", flag: &spec.Flag{Name: "feature-gates", EnvVars: []string{"A", "B"}, ConfigKey: "features"}, want: `{"flag":"feature-gates","env":"A, B","configSection":"features"}`},
		{name: "none", flag: &spec.Flag{Name: "features", NoCLI: true, ConfigKey: "-"}, want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			report := Report{
				Features:    []FeatureRow{{Name: "alpha", Value: "true", Source: "cli"}},
				FeatureFlag: test.flag,
			}

			output := report.FormatJSON()

			if test.want == "" {
				assert.NotContains(t, output, "featureSurface")
			} else {
				assert.Contains(t, output, `"featureSurface":`+test.want)

				featuresIndex := strings.Index(output, `"features":`)
				surfaceIndex := strings.Index(output, `"featureSurface":`)
				configIndex := strings.Index(output, `,"config":{`)

				assertx.GreaterOrEqual(t, featuresIndex, 0)
				assertx.Less(t, featuresIndex, surfaceIndex)
				assertx.Less(t, surfaceIndex, configIndex)
			}
		})
	}
}

func TestReport_NoFeatureFlagNoFooterOrSurface(t *testing.T) {
	t.Parallel()

	report := Report{
		Features: []FeatureRow{{Name: "alpha", Value: "true", Source: "env", Env: "APP_ALPHA"}},
	}

	assert.NotContains(t, report.Format(), "Set with")
	assert.NotContains(t, report.FormatJSON(), "featureSurface")
	assert.Contains(t, report.Format(), "APP_ALPHA")
}

func TestReport_FormatJSON_FeatureEnvLastAfterDetail(t *testing.T) {
	t.Parallel()

	report := Report{
		CommandPath: "app",
		Features: []FeatureRow{
			{Name: "alpha", Value: "true", Source: "env", Detail: "WHY_ALPHA", Env: "WHY_ALPHA"},
			{Name: "beta", Value: "false", Source: "unset", Env: "-"},
		},
	}

	output := report.FormatJSON()

	assert.Contains(t, output, `"features":[{"name":"alpha","value":"true","source":"env","detail":"WHY_ALPHA","env":"WHY_ALPHA"},{"name":"beta","value":"false","source":"unset"}]`)
	assert.Equal(t, 1, strings.Count(output, `"env":"WHY_ALPHA"`))
}

func TestReport_FormatJSON_MapRowOmitsSourceAndDetail(t *testing.T) {
	t.Parallel()

	report := Report{
		CommandPath: "app",
		Rows: []Row{
			{
				Name:       "headers",
				Label:      "--headers",
				Source:     "config",
				Detail:     "app.yaml",
				Scope:      "dev",
				ConfigPath: "headers",
				Entries:    []MapEntry{{Key: "region", Value: "eu", Source: "config", Detail: "app.yaml"}},
			},
			{
				Name:       "labels",
				Label:      "--labels",
				Type:       "map",
				Source:     "unset",
				ConfigPath: "labels",
			},
		},
	}

	output := report.FormatJSON()

	assert.Contains(t, output, `"flags":[{"name":"headers","configPath":"headers","entries":[{"key":"region","value":"eu","source":"config","detail":"app.yaml"}]},{"name":"labels","type":"map","value":null,"source":"unset","configPath":"labels"}]`)
	assert.NotContains(t, output, `"name":"headers","source"`)
}

type pointerReceiverText struct {
	text string
}

func (v *pointerReceiverText) MarshalText() ([]byte, error) {
	return []byte(v.text), nil
}

func TestReport_FormatJSON_PointerReceiverTextMarshaler(t *testing.T) {
	t.Parallel()

	report := Report{
		CommandPath: "app",
		Rows: []Row{
			{
				Name:       "value",
				Label:      "--value",
				Type:       "string",
				RawValue:   pointerReceiverText{text: "hello"},
				Source:     "cli",
				Env:        "-",
				ConfigPath: "value",
			},
		},
	}

	output := report.FormatJSON()

	assert.Contains(t, output, `"value":"hello"`)
	assert.NotContains(t, output, "{hello}")
}

type dualText struct{}

func (dualText) String() string { return "display" }

func (dualText) MarshalText() ([]byte, error) { return []byte("canonical"), nil }

func TestReport_FormatJSON_TextMarshalerWinsOverStringer(t *testing.T) {
	t.Parallel()

	report := Report{
		CommandPath: "app",
		Rows: []Row{
			{
				Name:       "value",
				Label:      "--value",
				Type:       "string",
				RawValue:   dualText{},
				Source:     "cli",
				Env:        "-",
				ConfigPath: "value",
			},
		},
	}

	output := report.FormatJSON()

	assert.Contains(t, output, `"value":"canonical"`)
	assert.NotContains(t, output, "display")
}

func TestReport_FormatJSON_TimeRendersRFC3339(t *testing.T) {
	t.Parallel()

	report := Report{
		CommandPath: "app",
		Rows: []Row{
			{
				Name:       "when",
				Label:      "--when",
				Type:       "time.Time",
				RawValue:   time.Date(1979, 5, 27, 7, 32, 0, 0, time.UTC),
				Source:     "config",
				Env:        "-",
				ConfigPath: "when",
			},
		},
	}

	output := report.FormatJSON()

	assert.Contains(t, output, `"value":"1979-05-27T07:32:00Z"`)
	assert.NotContains(t, output, "+0000 UTC")
}

func TestRenderRows_SingleSubRowUsesSingularFile(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{
			Label:      "--config-file",
			Source:     "cli",
			Env:        "-",
			ConfigPath: "-",
			SubRows: []SubRow{
				{Value: "a.yaml", Source: "cli"},
			},
		},
	}

	output := renderRows(rows, newRenderContext(Report{}))

	assert.Equal(t, "\n  FLAG            VALUE      SOURCE   ENV   CONFIG PATH\n"+
		"  --config-file   (1 file)   cli      -     -\n"+
		"                  └─ a.yaml   cli\n", output)
}

func TestReport_EmptyCommandPathNamesApp(t *testing.T) {
	t.Parallel()

	var report Report

	assert.Contains(t, report.Format(), `Value provenance for "app":`)
	assert.Contains(t, report.FormatJSON(), `"command":"app"`)
}

type pointerReceiverInt int

func (v *pointerReceiverInt) MarshalText() ([]byte, error) {
	return []byte("n=" + strconv.Itoa(int(*v))), nil
}

func TestReport_FormatJSON_PointerReceiverIntTextMarshaler(t *testing.T) {
	t.Parallel()

	report := Report{
		CommandPath: "app",
		Rows: []Row{
			{
				Name:       "count",
				Label:      "--count",
				Type:       "string",
				RawValue:   pointerReceiverInt(7),
				Source:     "cli",
				Env:        "-",
				ConfigPath: "count",
			},
		},
	}

	expected := `{"$schema":"https://conga.sh/schemas/why/v1.json","schemaVersion":1,"command":"app","redacted":false,"flags":[{"name":"count","type":"string","value":"n=7","source":"cli","configPath":"count"}],"config":{"decoders":[],"paths":[]}}`

	assert.Equal(t, expected, report.FormatJSON())
}

func TestReport_Format_KeepsDirectoryEdgeOrigins(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		detail   string
		expected string
	}{
		{
			name:     "dot segment",
			detail:   "/a/b/.",
			expected: goldenOriginEdgeDot,
		},
		{
			name:     "parent segment",
			detail:   "/a/b/..",
			expected: goldenOriginEdgeParent,
		},
		{
			name:     "root slash",
			detail:   "/",
			expected: goldenOriginEdgeRootSlash,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			report := Report{
				Rows: []Row{
					{Label: "--port", Value: "9000", Source: "config", Detail: testCase.detail, Env: "-", ConfigPath: "port"},
				},
			}

			assert.Equal(t, testCase.expected, report.Format())
		})
	}
}

func TestReport_Format_OriginDisambiguationBoundaries(t *testing.T) {
	t.Parallel()

	t.Run("disjoint top-level directories stay verbatim", func(t *testing.T) {
		t.Parallel()

		report := Report{
			Rows: []Row{
				{Label: "--host", Value: "a", Source: "config", Detail: "a/x/config.yaml", Env: "-", ConfigPath: "host"},
				{Label: "--port", Value: "1", Source: "config", Detail: "b/x/config.yaml", Env: "-", ConfigPath: "port"},
			},
		}

		assert.Equal(t, goldenOriginDisambiguationDisjoint, report.Format())
	})

	t.Run("shared prefix ending before separator stays verbatim", func(t *testing.T) {
		t.Parallel()

		prodPath := filepath.FromSlash("/srv/prod/a/config.yaml")
		prod2Path := filepath.FromSlash("/srv/prod-2/a/config.yaml")

		report := Report{
			Rows: []Row{
				{Label: "--host", Value: "a", Source: "config", Detail: prodPath, Env: "-", ConfigPath: "host"},
				{Label: "--port", Value: "1", Source: "config", Detail: prod2Path, Env: "-", ConfigPath: "port"},
			},
		}

		expected := strings.NewReplacer(
			"/srv/prod/a/config.yaml", prodPath,
			"/srv/prod-2/.../config.yaml", filepath.FromSlash("/srv/prod-2/.../config.yaml"),
		).Replace(goldenOriginDisambiguationSharedPrefix)

		assert.Equal(t, expected, report.Format())
	})
}
