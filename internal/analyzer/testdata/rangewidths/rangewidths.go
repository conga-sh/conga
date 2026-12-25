// Package rangewidths declares one bound beyond the field's width per side for
// the numeric kinds the other range fixtures leave out.
package rangewidths

import (
	"context"

	"github.com/conga-sh/conga"
)

// RangeWidthsApp declares one width-only bound per side and kind.
type RangeWidthsApp struct {
	Int16Min   conga.OptionalFlag[int16]   `name:"int16-min" range:"32768.." help:"int16"`                  // want `^struct RangeWidthsApp field Int16Min: range min bound "32768" is out of range for int16$`
	Int16Max   conga.OptionalFlag[int16]   `name:"int16-max" range:"..32768" help:"int16"`                  // want `^struct RangeWidthsApp field Int16Max: range max bound "32768" is out of range for int16$`
	Int32Min   conga.OptionalFlag[int32]   `name:"int32-min" range:"2147483648.." help:"int32"`             // want `^struct RangeWidthsApp field Int32Min: range min bound "2147483648" is out of range for int32$`
	Int32Max   conga.OptionalFlag[int32]   `name:"int32-max" range:"..2147483648" help:"int32"`             // want `^struct RangeWidthsApp field Int32Max: range max bound "2147483648" is out of range for int32$`
	Int64Min   conga.OptionalFlag[int64]   `name:"int64-min" range:"9223372036854775808.." help:"int64"`    // want `^struct RangeWidthsApp field Int64Min: range min bound "9223372036854775808" is out of range for int64$`
	Int64Max   conga.OptionalFlag[int64]   `name:"int64-max" range:"..9223372036854775808" help:"int64"`    // want `^struct RangeWidthsApp field Int64Max: range max bound "9223372036854775808" is out of range for int64$`
	Uint8Min   conga.OptionalFlag[uint8]   `name:"uint8-min" range:"256.." help:"uint8"`                    // want `^struct RangeWidthsApp field Uint8Min: range min bound "256" is out of range for uint8$`
	Uint8Max   conga.OptionalFlag[uint8]   `name:"uint8-max" range:"..256" help:"uint8"`                    // want `^struct RangeWidthsApp field Uint8Max: range max bound "256" is out of range for uint8$`
	Uint32Min  conga.OptionalFlag[uint32]  `name:"uint32-min" range:"4294967296.." help:"uint32"`           // want `^struct RangeWidthsApp field Uint32Min: range min bound "4294967296" is out of range for uint32$`
	Uint32Max  conga.OptionalFlag[uint32]  `name:"uint32-max" range:"..4294967296" help:"uint32"`           // want `^struct RangeWidthsApp field Uint32Max: range max bound "4294967296" is out of range for uint32$`
	Uint64Min  conga.OptionalFlag[uint64]  `name:"uint64-min" range:"18446744073709551616.." help:"uint64"` // want `^struct RangeWidthsApp field Uint64Min: range min bound "18446744073709551616" is out of range for uint64$`
	Uint64Max  conga.OptionalFlag[uint64]  `name:"uint64-max" range:"..18446744073709551616" help:"uint64"` // want `^struct RangeWidthsApp field Uint64Max: range max bound "18446744073709551616" is out of range for uint64$`
	Float64Min conga.OptionalFlag[float64] `name:"float64-min" range:"1e309.." help:"float64"`              // want `^struct RangeWidthsApp field Float64Min: range min bound "1e309" is out of range for float64$`
	Float64Max conga.OptionalFlag[float64] `name:"float64-max" range:"..1e309" help:"float64"`              // want `^struct RangeWidthsApp field Float64Max: range max bound "1e309" is out of range for float64$`
}

// Run executes the range widths fixture.
func (r *RangeWidthsApp) Run(ctx context.Context, session *conga.Session) error {
	return nil
}

var _ = conga.New[RangeWidthsApp]()
