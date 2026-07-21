// Package errors defines the CBS domain error types.
package errors

import "fmt"

type Code string

const (
	CodeNotFound          Code = "NOT_FOUND"
	CodeAlreadyExists     Code = "ALREADY_EXISTS"
	CodeValidation        Code = "VALIDATION_ERROR"
	CodeInsufficientFunds Code = "INSUFFICIENT_FUNDS"
	CodeAccountFrozen     Code = "ACCOUNT_FROZEN"
	CodeAccountClosed     Code = "ACCOUNT_CLOSED"
	CodeLimitExceeded     Code = "LIMIT_EXCEEDED"
	CodeCurrencyMismatch  Code = "CURRENCY_MISMATCH"
	CodeIdempotencyConflict Code = "IDEMPOTENCY_CONFLICT"
	CodeOptimisticLock    Code = "OPTIMISTIC_LOCK_CONFLICT"
	CodeKYCInsufficient   Code = "KYC_TIER_INSUFFICIENT"
	CodeInternal          Code = "INTERNAL_ERROR"
	CodeImbalancedEntries Code = "IMBALANCED_LEDGER_ENTRIES"
	CodeForbidden         Code = "FORBIDDEN"
)

// DomainError is the standard error type for all CBS business logic errors.
type DomainError struct {
	Code    Code
	Message string
	Cause   error
}

func (e *DomainError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

func (e *DomainError) Unwrap() error { return e.Cause }

func New(code Code, msg string) *DomainError {
	return &DomainError{Code: code, Message: msg}
}

func Wrap(code Code, msg string, cause error) *DomainError {
	return &DomainError{Code: code, Message: msg, Cause: cause}
}

func IsCode(err error, code Code) bool {
	if de, ok := err.(*DomainError); ok {
		return de.Code == code
	}
	return false
}
