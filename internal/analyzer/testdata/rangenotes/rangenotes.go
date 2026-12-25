// Package rangenotes declares one unparseable range bound per kind, so the
// analyzer test can assert the note and hint each diagnostic carries.
package rangenotes

import (
	"context"
	"time"

	"github.com/conga-sh/conga"
)

// RangeNotesApp declares one bad bound per field.
type RangeNotesApp struct {
	Syntax   conga.OptionalFlag[int]            `name:"syntax" range:"banana..9" help:"Syntax"`           // want `^struct RangeNotesApp field Syntax: range min bound "banana" is not a valid int$`
	Float    conga.OptionalFlag[float64]        `name:"float" range:"abc..9" help:"Float"`                // want `^struct RangeNotesApp field Float: range min bound "abc" is not a valid float64$`
	Duration conga.OptionalFlag[time.Duration]  `name:"duration" range:"1x..1h" help:"Duration"`          // want `^struct RangeNotesApp field Duration: invalid duration min bound "1x"$`
	Zero     conga.OptionalFlag[int]            `name:"zero" range:"07..9" help:"Zero"`                   // want `^struct RangeNotesApp field Zero: range min bound "07" is not a valid int$`
	Huge     conga.OptionalFlag[int]            `name:"huge" range:"99999999999999999999..9" help:"Huge"` // want `^struct RangeNotesApp field Huge: range min bound "99999999999999999999" is out of range for int$`
	Narrow   conga.OptionalFlag[float32]        `name:"narrow" range:"0..1e39" help:"Narrow"`             // want `^struct RangeNotesApp field Narrow: range max bound "1e39" is out of range for float32$`
	Size      conga.OptionalFlag[conga.ByteSize] `name:"size" range:"5XB..1GiB" help:"Size"`               // want `^struct RangeNotesApp field Size: invalid byte size min bound "5XB"$`
	LeadingZeroSize conga.OptionalFlag[conga.ByteSize] `name:"leading-zero-size" range:"010MB..1GiB" help:"LeadingZeroSize"` // want `^struct RangeNotesApp field LeadingZeroSize: invalid byte size min bound "010MB"$`
	Ambiguous conga.OptionalFlag[conga.ByteSize] `name:"ambiguous" range:"5KB..1GiB" help:"Ambiguous"`     // want `^struct RangeNotesApp field Ambiguous: invalid byte size min bound "5KB"$`

	Wide      conga.OptionalFlag[int8]           `name:"wide" range:"0..300" help:"Wide"`                  // want `^struct RangeNotesApp field Wide: range max bound "300" is out of range for int8$`
	Negative  conga.OptionalFlag[uint16]         `name:"negative" range:"-1..5" help:"Negative"`           // want `^struct RangeNotesApp field Negative: range min bound "-1" is not a valid uint16$`
	Port      conga.OptionalFlag[Port]           `name:"port" range:"0..70000" help:"Port"`                // want `^struct RangeNotesApp field Port: range max bound "70000" is out of range for uint16$`
	Late      conga.OptionalFlag[time.Duration]  `name:"late" range:"0..9999999999h" help:"Late"`          // want `^struct RangeNotesApp field Late: duration max bound "9999999999h" is out of range$`
	Early     conga.OptionalFlag[time.Duration]  `name:"early" range:"-9999999999h..0" help:"Early"`       // want `^struct RangeNotesApp field Early: duration min bound "-9999999999h" is out of range$`
	Plenty    conga.OptionalFlag[conga.ByteSize] `name:"plenty" range:"0..99999999PB" help:"Plenty"`       // want `^struct RangeNotesApp field Plenty: byte size max bound "99999999PB" is out of range$`
	Unit      conga.OptionalFlag[time.Duration]  `name:"unit" range:"0..99999999999999999999x" help:"U"`   // want `^struct RangeNotesApp field Unit: invalid duration max bound "99999999999999999999x"$`
	Countless conga.OptionalFlag[[]string]       `name:"countless" len:"0..99999999999999999999" help:"C"` // want `^struct RangeNotesApp field Countless: len max bound "99999999999999999999" is out of range for int$`
	NaN       conga.OptionalFlag[float64]        `name:"nan" range:"NaN..9" help:"NaN"`                    // want `^struct RangeNotesApp field NaN: range min bound "NaN" is not a number$`
}

// Port is a named numeric type: its bounds report the underlying basic type.
type Port uint16

// Run executes the range notes fixture.
func (r *RangeNotesApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[RangeNotesApp]()
