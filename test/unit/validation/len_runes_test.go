package validation_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga"
)

type lenRunesExactCLI struct {
	noopRunner

	V conga.OptionalFlag[string] `len:"3" name:"v"`
}

type lenRunesRangeCLI struct {
	noopRunner

	V     conga.OptionalFlag[string]   `len:"2..3" name:"v"`
	Items conga.OptionalFlag[[]string] `len:"2..3" name:"items"`
}

type lenRunesPositionalCLI struct {
	noopRunner

	V conga.RequiredArg[string] `len:"2..3" name:"<v>"`
}

func TestLen_CountsRunes(t *testing.T) {
	t.Parallel()

	t.Run("exact accepts multi-byte UTF-8 letters", func(t *testing.T) {
		t.Parallel()

		cli := new(lenRunesExactCLI)
		app := conga.New(cli).Args([]string{"--v", "ééé"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "ééé", cli.V.Get())
	})

	t.Run("exact accepts 4-byte emoji runes", func(t *testing.T) {
		t.Parallel()

		cli := new(lenRunesExactCLI)
		app := conga.New(cli).Args([]string{"--v", "😀😀😀"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, "😀😀😀", cli.V.Get())
	})

	t.Run("exact rejects decomposed combining marks as six runes", func(t *testing.T) {
		t.Parallel()

		decomposed := "e\u0301e\u0301e\u0301"
		app := conga.New[lenRunesExactCLI]().Args([]string{"--v", decomposed})

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:     `value "` + decomposed + `" length 6 must be exactly 3 for flag --v`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
	})

	t.Run("range accepts boundary multi-byte rune counts", func(t *testing.T) {
		t.Parallel()

		for _, input := range []string{"éé", "😀😀😀"} {
			t.Run(input, func(t *testing.T) {
				t.Parallel()

				cli := new(lenRunesRangeCLI)
				app := conga.New(cli).Args([]string{"--v", input})

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, input, cli.V.Get())
			})
		}
	})

	t.Run("range rejects four multi-byte runes", func(t *testing.T) {
		t.Parallel()

		app := conga.New[lenRunesRangeCLI]().Args([]string{"--v", "éééé"})

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:     `value "éééé" length 4 is out of range [2..3] for flag --v`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
	})

	t.Run("slice element accepts non-ASCII rune counts", func(t *testing.T) {
		t.Parallel()

		cli := new(lenRunesRangeCLI)
		app := conga.New(cli).Args([]string{"--items", "éé,😀😀😀"})

		err := app.RunContext(t.Context())

		assert.NoError(t, err)
		assert.Equal(t, []string{"éé", "😀😀😀"}, cli.Items.Get())
	})

	t.Run("slice element rejects out-of-range non-ASCII rune count", func(t *testing.T) {
		t.Parallel()

		app := conga.New[lenRunesRangeCLI]().Args([]string{"--items", "éé,éééé"})

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:     `value "éééé" length 4 is out of range [2..3] for flag --items`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
	})

	t.Run("positional accepts non-ASCII rune counts", func(t *testing.T) {
		t.Parallel()

		for _, input := range []string{"éé", "😀😀😀"} {
			t.Run(input, func(t *testing.T) {
				t.Parallel()

				cli := new(lenRunesPositionalCLI)
				app := conga.New(cli).Args([]string{input})

				err := app.RunContext(t.Context())

				assert.NoError(t, err)
				assert.Equal(t, input, cli.V.Get())
			})
		}
	})

	t.Run("positional rejects out-of-range non-ASCII rune count", func(t *testing.T) {
		t.Parallel()

		app := conga.New[lenRunesPositionalCLI]().Args([]string{"éééé"})

		result := runClassification(t, app)

		assertRejection(t, result, rejection{
			message:     `value "éééé" length 4 is out of range [2..3] for argument <v>`,
			usage:       true,
			commandPath: "app",
			exitCode:    2,
		})
	})
}
