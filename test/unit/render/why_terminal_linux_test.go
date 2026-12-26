//go:build linux

package render_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"
	"golang.org/x/sys/unix"

	"github.com/conga-sh/conga"
)

// openPseudoTerminal returns both ends of a new pseudo-terminal.
func openPseudoTerminal(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal available: %v", err)
	}

	t.Cleanup(func() { master.Close() })

	assert.NoError(t, unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0))

	number, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	assert.NoError(t, err)

	slave, err := os.OpenFile("/dev/pts/"+strconv.Itoa(number), os.O_RDWR|syscall.O_NOCTTY, 0)
	assert.NoError(t, err)
	t.Cleanup(func() { slave.Close() })

	return master, slave
}

// TestWhy_ColorOnATerminal verifies that --why inspects the run's Stdout
// rather than os.Stderr when deciding whether to emit ANSI colors.
func TestWhy_ColorOnATerminal(t *testing.T) {
	t.Setenv("CONGA_COLOR", "")
	t.Setenv("NO_COLOR", "")
	t.Setenv("CLICOLOR", "")
	t.Setenv("TERM", "xterm")

	master, slave := openPseudoTerminal(t)

	app := conga.New[whyFlatCLI]().
		Name("whyapp").
		EnableWhy().
		Stdout(slave).
		Args([]string{"--port", "8080", "--why"})

	err := app.Run()

	assert.NoError(t, err)
	assert.NoError(t, slave.Close())
	assert.NoError(t, master.SetReadDeadline(time.Now().Add(5*time.Second)))

	var received bytes.Buffer

	buffer := make([]byte, 256)

	for {
		count, readErr := master.Read(buffer)
		if count > 0 {
			received.Write(buffer[:count])
		}

		if errors.Is(readErr, io.EOF) || errors.Is(readErr, syscall.EIO) {
			break
		}

		assert.NoError(t, readErr)
	}

	expected := "" +
		"Value provenance for \"whyapp\":\r\n" +
		"\r\n" +
		"  \x1b[1mFLAG\x1b[0m     \x1b[1mVALUE\x1b[0m    \x1b[1mSOURCE\x1b[0m   \x1b[1mENV\x1b[0m   \x1b[1mCONFIG PATH\x1b[0m\r\n" +
		"  \x1b[1m--port\x1b[0m   \x1b[90m██████\x1b[0m   \x1b[36m●\x1b[0m \x1b[36mcli\x1b[0m    -     port\r\n" +
		"\r\n" +
		"\x1b[2mvalues shown as ██████ are hidden by the application\x1b[0m\r\n"

	assert.Equal(t, expected, received.String())
}
