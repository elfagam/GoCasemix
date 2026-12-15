package eklaim

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrNonRetryableWS signals a deterministic E-Klaim Web Service rejection
// (e.g., E2001-E2066 except E2029, or E2101) that must fail-fast with zero retries.
var ErrNonRetryableWS = errors.New("eklaim non-retryable web service error")

// ErrDebugModeForbiddenInProd is returned when debug mode (?mode=debug) is requested in production.
var ErrDebugModeForbiddenInProd = errors.New("eklaim debug mode is forbidden in production")

// ErrorCategory classifies E-Klaim Web Service and transport errors.
type ErrorCategory string

const (
	ErrorCategoryNotFound   ErrorCategory = "NOT_FOUND"
	ErrorCategoryValidation ErrorCategory = "VALIDATION"
	ErrorCategoryState      ErrorCategory = "STATE_CONFLICT"
	ErrorCategoryAuth       ErrorCategory = "AUTH"
	ErrorCategoryTransient  ErrorCategory = "TRANSIENT"
	ErrorCategoryHTTPStatus ErrorCategory = "HTTP_STATUS"
	ErrorCategoryUpstream   ErrorCategory = "UPSTREAM"
)

// EKlaimWSError represents a structured, Zero-PII error returned by the E-Klaim 5.10.x WS.
type EKlaimWSError struct {
	MetaCode  int
	ErrorNo   string
	Message   string
	Category  ErrorCategory
	Retryable bool
	Err       error
}

func (e *EKlaimWSError) Error() string {
	if e == nil {
		return ""
	}
	if e.ErrorNo != "" {
		if e.Message != "" {
			return fmt.Sprintf("eklaim ws error code=%d (%s): %s", e.MetaCode, e.ErrorNo, e.Message)
		}
		return fmt.Sprintf("eklaim ws error code=%d (%s)", e.MetaCode, e.ErrorNo)
	}
	if e.Message != "" {
		return fmt.Sprintf("eklaim ws error code=%d: %s", e.MetaCode, e.Message)
	}
	return fmt.Sprintf("eklaim ws error code=%d", e.MetaCode)
}

func (e *EKlaimWSError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// ClassifyWSError classifies an E-Klaim WS metadata error response into Fail-Fast vs Retryable.
//
// Classification Matrix (E-Klaim 5.10.x):
//   - E2004: Claim not found (wraps ErrClaimNotFound, non-retryable).
//   - E2029: Transient busy/lock/rate-limit (retryable).
//   - E2001-E2066 (except E2004, E2029) & E2101: Deterministic rejection (wraps ErrNonRetryableWS, non-retryable).
//   - HTTP/meta 429 or 5xx: Retryable upstream transient failure.
//   - Other 4xx: Non-retryable (wraps ErrNonRetryableWS).
func ClassifyWSError(metaCode int, errorNo, message string) *EKlaimWSError {
	code := strings.ToUpper(strings.TrimSpace(errorNo))
	msg := strings.TrimSpace(message)

	if code == "E2004" {
		return &EKlaimWSError{
			MetaCode:  metaCode,
			ErrorNo:   code,
			Message:   msg,
			Category:  ErrorCategoryNotFound,
			Retryable: false,
			Err:       ErrClaimNotFound,
		}
	}

	if code == "E2029" {
		return &EKlaimWSError{
			MetaCode:  metaCode,
			ErrorNo:   code,
			Message:   msg,
			Category:  ErrorCategoryTransient,
			Retryable: true,
		}
	}

	if isDeterministicEKlaimErrorNo(code) {
		return &EKlaimWSError{
			MetaCode:  metaCode,
			ErrorNo:   code,
			Message:   msg,
			Category:  categorizeErrorNo(code),
			Retryable: false,
			Err:       ErrNonRetryableWS,
		}
	}

	if metaCode == 429 || metaCode >= 500 {
		return &EKlaimWSError{
			MetaCode:  metaCode,
			ErrorNo:   code,
			Message:   msg,
			Category:  ErrorCategoryUpstream,
			Retryable: true,
		}
	}

	if metaCode >= 400 && metaCode < 500 {
		return &EKlaimWSError{
			MetaCode:  metaCode,
			ErrorNo:   code,
			Message:   msg,
			Category:  ErrorCategoryValidation,
			Retryable: false,
			Err:       ErrNonRetryableWS,
		}
	}

	return &EKlaimWSError{
		MetaCode:  metaCode,
		ErrorNo:   code,
		Message:   msg,
		Category:  ErrorCategoryUpstream,
		Retryable: true,
	}
}

// ClassifyHTTPStatusError classifies non-2xx HTTP responses from E-Klaim WS.
// HTTP 429 and 5xx are retryable; other 4xx statuses are deterministic non-retryable.
func ClassifyHTTPStatusError(statusCode int) *EKlaimWSError {
	retryable := statusCode == 429 || statusCode >= 500
	var sentinel error
	if !retryable {
		sentinel = ErrNonRetryableWS
	}
	return &EKlaimWSError{
		MetaCode:  statusCode,
		Message:   fmt.Sprintf("eklaim http status %d", statusCode),
		Category:  ErrorCategoryHTTPStatus,
		Retryable: retryable,
		Err:       sentinel,
	}
}

// IsRetryable reports whether an E-Klaim error should be retried with backoff.
func IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrClaimNotFound) || errors.Is(err, ErrNonRetryableWS) {
		return false
	}
	var wsErr *EKlaimWSError
	if errors.As(err, &wsErr) {
		return wsErr.Retryable
	}
	return true
}

func isDeterministicEKlaimErrorNo(code string) bool {
	if code == "E2101" {
		return true
	}
	if !strings.HasPrefix(code, "E") || len(code) != 5 {
		return false
	}
	num, err := strconv.Atoi(code[1:])
	if err != nil {
		return false
	}
	if num == 2004 || num == 2029 {
		return false
	}
	return num >= 2001 && num <= 2066
}

func categorizeErrorNo(code string) ErrorCategory {
	switch code {
	case "E2001", "E2002", "E2003":
		return ErrorCategoryAuth
	case "E2007", "E2008", "E2009", "E2010", "E2011", "E2012", "E2013", "E2014", "E2015":
		return ErrorCategoryState
	default:
		return ErrorCategoryValidation
	}
}
