//go:build windows

package timezone

// Go finds no zone files on Windows, so time.LoadLocation needs the embedded
// copy to resolve IANA names.
import (
	_ "time/tzdata"
)
