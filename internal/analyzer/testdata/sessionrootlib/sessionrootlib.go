// Package sessionrootlib declares a generic type used to verify that
// non-function generic conversions do not panic in isSessionRootMethod.
package sessionrootlib

// Box is a generic named type.
type Box[T any] int

// Root is a package-level generic function (nil receiver).
func Root[T any]() *T { return nil }

// Session is a foreign type named Session with a generic Root method.
type Session struct{}

// Root mimics (*conga.Session).Root from a non-conga package.
func (*Session) Root[T any]() *T { return nil }
