package codestyleinvalid

import "reflect"

type stdinOwner struct {
	name       string
	targetType reflect.Type
	tags       string
}

type mapEntryDecoder struct {
	mapType       reflect.Type
	parsers       int
	decodeContext string
}

type flagBinding struct {
	cmd       string
	cmdChain  string
	flagSpec  string
	cliValues string
	state     string
}

type mapEntryError struct {
	key   string
	kind  int
	cause error
}

func (e *mapEntryError) Error() string {
	return e.key
}

func foldMapTiers(binding flagBinding) error {
	return nil
}

func packedLiterals(targetType reflect.Type, parsers int, decodeContext string) {
	owner := stdinOwner{name: "host", targetType: targetType, tags: "env:\"HOST\""} // want `^struct literal with 3 keyed fields: put one field per line$`
	decoder := mapEntryDecoder{mapType: targetType, parsers: parsers, decodeContext: decodeContext} // want `^struct literal with 3 keyed fields: put one field per line$`
	partial := stdinOwner{ // want `^struct literal with 3 keyed fields: put one field per line$`
		name: "port", targetType: targetType,
		tags: "env:\"PORT\"",
	}

	_ = owner
	_ = decoder
	_ = partial
}

func ifHeaderLiteral(cmd string, cmdChain string, flagSpec string, cliValues string, state string) error {
	if err := foldMapTiers(flagBinding{cmd: cmd, cmdChain: cmdChain, flagSpec: flagSpec, cliValues: cliValues, state: state}); err != nil { // want `^bind the struct literal to a variable before the if$`
		return err
	}

	return nil
}

func ifHeaderCondLiteral(cmd string, cmdChain string, flagSpec string, cliValues string, state string) error {
	if foldMapTiers(flagBinding{cmd: cmd, cmdChain: cmdChain, flagSpec: flagSpec, cliValues: cliValues, state: state}) != nil { // want `^bind the struct literal to a variable before the if$`
		return nil
	}

	return nil
}

func returnAfterBracedLiteral(keyText string, err error) (reflect.Value, reflect.Value, error) {
	return reflect.Value{}, reflect.Value{}, &mapEntryError{key: keyText, kind: 1, cause: err} // want `^bind the struct literal to a variable before the return$`
}

func returnAfterAddressedBracedLiteral(keyText string, err error) (*stdinOwner, error) {
	return &stdinOwner{}, &mapEntryError{key: keyText, kind: 1, cause: err} // want `^bind the struct literal to a variable before the return$`
}
