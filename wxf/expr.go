// Package wxf implements the Wolfram Exchange Format (WXF), the binary
// serialization format of the Wolfram Language (BinarySerialize /
// BinaryDeserialize).
//
// The package has two levels:
//   - a low-level expression model (Expr and its concrete types) with
//     Serialize / Deserialize, which maps one-to-one to WXF tokens;
//   - a high-level layer (Marshal / Unmarshal) that converts ordinary Go
//     values to and from expressions.
package wxf

import "fmt"

// Expr is a Wolfram Language expression. The concrete types are Integer,
// BigInteger, Real, BigReal, String, Symbol, Binary, Function, Association
// and Array.
type Expr interface{ isExpr() }

// Integer is a machine integer (WXF tokens C, j, i, L).
type Integer int64

// BigInteger is an arbitrary-precision integer, kept as its decimal digits
// exactly as written by the Wolfram Language (WXF token I).
type BigInteger string

// Real is a machine real number (WXF token r).
type Real float64

// BigReal is an arbitrary-precision real, kept in the Wolfram Language
// InputForm notation, e.g. "3.14159`20." (WXF token R).
type BigReal string

// String is a Wolfram Language string (WXF token S).
type String string

// Symbol is a symbol name. Symbols in the System` context are written
// without context ("List"); all others carry it ("Global`x").
type Symbol string

// Binary is a ByteArray (WXF token B).
type Binary []byte

// Function is a normal expression head[args...] (WXF token f).
type Function struct {
	Head Expr
	Args []Expr
}

// Rule is an element of an Association. Delayed selects RuleDelayed (:>).
type Rule struct {
	Key, Value Expr
	Delayed    bool
}

// Association is an ordered list of rules (WXF token A).
type Association []Rule

func (Integer) isExpr()     {}
func (BigInteger) isExpr()  {}
func (Real) isExpr()        {}
func (BigReal) isExpr()     {}
func (String) isExpr()      {}
func (Symbol) isExpr()      {}
func (Binary) isExpr()      {}
func (Function) isExpr()    {}
func (Association) isExpr() {}
func (*Array) isExpr()      {}

// Common symbols.
const (
	SymList        Symbol = "List"
	SymRule        Symbol = "Rule"
	SymRuleDelayed Symbol = "RuleDelayed"
	SymTrue        Symbol = "True"
	SymFalse       Symbol = "False"
	SymNull        Symbol = "Null"
	SymComplex     Symbol = "Complex"
	SymRational    Symbol = "Rational"
	SymMissing     Symbol = "Missing"
	SymFailure     Symbol = "Failure"
	SymDateObject  Symbol = "DateObject"
)

// List builds List[args...].
func List(args ...Expr) Function { return Function{Head: SymList, Args: args} }

// Apply builds head[args...] for a symbol head.
func Apply(head Symbol, args ...Expr) Function { return Function{Head: head, Args: args} }

// IsList reports whether e is List[...].
func IsList(e Expr) bool {
	f, ok := e.(Function)
	if !ok {
		return false
	}
	s, ok := f.Head.(Symbol)
	return ok && s == SymList
}

// HeadName returns the name of the head of a Function with a symbol head,
// or "" otherwise.
func HeadName(e Expr) string {
	if f, ok := e.(Function); ok {
		if s, ok := f.Head.(Symbol); ok {
			return string(s)
		}
	}
	return ""
}

func (f Function) String() string { return InputForm(f) }

// errorf builds an error with the package prefix.
func errorf(format string, args ...any) error {
	return fmt.Errorf("wxf: "+format, args...)
}
