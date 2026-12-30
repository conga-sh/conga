package dotenv_test

import (
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/conga-sh/conga/internal/dotenv"
)

// FuzzDotenvParse checks that Parse never panics and that its errors are one
// line, and that a value written in double quotes, with the characters the
// format interprets escaped, reads back unchanged along with the variable after
// it.
func FuzzDotenvParse(f *testing.F) {
	f.Add("A=1\nB=\"x\\n$A\"", "v")
	f.Add("export K='q'\n", "a\"b\\c$d\n")
	f.Add("A=${B:-${C}}", "\r\n`")
	f.Add("A=${A", "'")
	f.Add("", "one  \ntwo")

	escaper := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "\r", `\r`)

	f.Fuzz(func(t *testing.T, data, value string) {
		_, parseErr := dotenv.Parse([]byte(data))
		if parseErr != nil {
			assert.NotEqual(t, "", parseErr.Error())
			assert.NotContains(t, parseErr.Error(), "\n")
		}

		written := "ZZ_FUZZ_VALUE=\"" + escaper.Replace(value) + "\"\nZZ_FUZZ_NEXT=x\n"

		values, err := dotenv.Parse([]byte(written))

		assert.NoError(t, err, "%q", value)
		assert.Equal(t, map[string]string{"ZZ_FUZZ_VALUE": value, "ZZ_FUZZ_NEXT": "x"}, values)
	})
}
