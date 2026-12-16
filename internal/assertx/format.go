package assertx

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/alecthomas/repr"
)

// failf stops the test with the assertion's own message, built from format and args, followed on its own
// line by the caller's message. A caller message whose first element is a string is a format string for the
// elements after it; any other caller message is joined with fmt.Sprint.
func failf(tb testing.TB, msgAndArgs []any, format string, args ...any) {
	tb.Helper()

	message := fmt.Sprintf(format, args...)
	if len(msgAndArgs) > 0 {
		message += "\n" + callerMessage(msgAndArgs)
	}

	tb.Fatal(message)
}

func callerMessage(msgAndArgs []any) string {
	if format, ok := msgAndArgs[0].(string); ok {
		return fmt.Sprintf(format, msgAndArgs[1:]...)
	}

	return fmt.Sprint(msgAndArgs...)
}

func formatValue(value any) string {
	return repr.String(value, repr.Indent("  "))
}

func actualTypeName(value any) string {
	if value == nil {
		return "<nil>"
	}

	return reflect.TypeOf(value).String()
}
