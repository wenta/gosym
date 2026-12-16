package gosym

import "fmt"

// ErrorKind classifies failures without requiring callers to match error text.
type ErrorKind uint8

const (
	ErrorUnsupported ErrorKind = iota + 1
	ErrorUndefined
	ErrorBudgetExceeded
	ErrorMalformed
	ErrorContextMismatch
	ErrorCanceled
)

func (k ErrorKind) String() string {
	switch k {
	case ErrorUnsupported:
		return "unsupported"
	case ErrorUndefined:
		return "undefined"
	case ErrorBudgetExceeded:
		return "budget exceeded"
	case ErrorMalformed:
		return "malformed"
	case ErrorContextMismatch:
		return "context mismatch"
	case ErrorCanceled:
		return "canceled"
	default:
		return "unknown error"
	}
}

// Span marks a half-open [Start, End) byte range in source text.
type Span struct {
	Start int
	End   int
}

// Error describes a classified GoSym failure. Offset is a zero-based byte
// offset when HasOffset is true, currently used for parser diagnostics.
type Error struct {
	Kind      ErrorKind
	Op        string
	Message   string
	Offset    int
	HasOffset bool
	Span      Span
	Cause     error
}

func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.HasOffset {
		return fmt.Sprintf("%s at byte %d: %s", e.Op, e.Offset, e.Message)
	}
	if e.Op != "" {
		return e.Op + ": " + e.Message
	}
	if e.Message != "" {
		return e.Message
	}
	return e.Kind.String()
}

type errorCategory ErrorKind

func (e errorCategory) Error() string { return ErrorKind(e).String() }

// Stable categories for use with errors.Is. Use errors.As to inspect Error
// fields such as Op, Message and parser Offset.
var (
	ErrUnsupported     error = errorCategory(ErrorUnsupported)
	ErrUndefined       error = errorCategory(ErrorUndefined)
	ErrBudgetExceeded  error = errorCategory(ErrorBudgetExceeded)
	ErrMalformed       error = errorCategory(ErrorMalformed)
	ErrContextMismatch error = errorCategory(ErrorContextMismatch)
	ErrCanceled        error = errorCategory(ErrorCanceled)
)

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func (e *Error) Is(target error) bool {
	switch t := target.(type) {
	case errorCategory:
		return e.Kind == ErrorKind(t)
	case *Error:
		return t != nil && t.Kind != 0 && e.Kind == t.Kind
	default:
		return false
	}
}

func newError(kind ErrorKind, op, message string) *Error {
	return &Error{Kind: kind, Op: op, Message: message}
}

func errorf(kind ErrorKind, op, format string, args ...any) *Error {
	return newError(kind, op, fmt.Sprintf(format, args...))
}
