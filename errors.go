// Package decimal — error contract.
//
// Mirror of the reference `DecimalError` (primebrick-decimal/src/errors.ts):
// invalid input in the coercion/arithmetic surface panics with a typed
// *DecimalError carrying the exact machine-readable code — the documented
// mirror of the reference `throw` (and coherent with Go physics: integer
// division by zero panics in the language itself). Input-is-data paths use
// the fallible entry points [TryParse] / [TryFromNumber], which return the
// same typed error as a value.
package decimal

// Machine-readable error codes — byte-exact with the TypeScript reference
// union (`INVALID_INPUT | NON_FINITE | DIVISION_BY_ZERO | INVALID_SCALE |
// INVALID_ROUNDING`). These strings are contract: consumers match on them.
const (
	CodeInvalidInput    = "INVALID_INPUT"
	CodeNonFinite       = "NON_FINITE"
	CodeDivisionByZero  = "DIVISION_BY_ZERO"
	CodeInvalidScale    = "INVALID_SCALE"
	CodeInvalidRounding = "INVALID_ROUNDING"
)

// DecimalError is the single error type raised by this package — mirror of
// the reference class. The machine-readable [DecimalError.Code] is contract;
// the message is for humans.
type DecimalError struct {
	Code    string
	Message string
}

func (e *DecimalError) Error() string { return e.Code + ": " + e.Message }

// throw is the internal mirror of the reference `throw new DecimalError(...)`:
// the coercion/arithmetic surface panics with the typed error. Recoverable
// with the documented pattern; input-is-data callers use the Try* entry
// points instead.
func throw(code, message string) {
	panic(&DecimalError{Code: code, Message: message})
}
