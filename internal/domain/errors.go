package domain

import "errors"

var (
	// ErrInvalidInput indicates a malformed or incomplete client request.
	ErrInvalidInput = errors.New("invalid input")
	// ErrUnauthorized indicates missing or invalid X-API-Key authentication.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrNotificationNotFound indicates no notification exists with the given ID.
	ErrNotificationNotFound = errors.New("notification not found")
	// ErrTemplateNotFound indicates the requested template_id does not exist.
	ErrTemplateNotFound = errors.New("template not found")
	// ErrMissingTemplateVar indicates one or more {{variable}} placeholders were not supplied.
	ErrMissingTemplateVar = errors.New("missing template variable")
	// ErrProviderNotFound indicates no enabled provider exists for the requested channel/provider.
	ErrProviderNotFound = errors.New("notification provider not found")
	// ErrIdempotencyConflict indicates an Idempotency-Key was reused with a different request payload.
	ErrIdempotencyConflict = errors.New("idempotency key conflict: request payload differs")
	// ErrBatchLimitExceeded indicates batch size exceeded the maximum allowed (100).
	ErrBatchLimitExceeded = errors.New("batch size exceeds maximum limit of 100")
)

// DeliveryError wraps an upstream provider error with transient/permanent classification.
// Transient errors (429, 5xx, network timeout) are eligible for retry & fallback;
// Permanent errors (4xx bad recipient/token) fail immediately without wasting retries.
type DeliveryError struct {
	HTTPStatus  int
	Transient   bool
	Message     string
	RawResponse string
	Cause       error
}

func (e *DeliveryError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "provider delivery error"
}

func (e *DeliveryError) Unwrap() error {
	return e.Cause
}

// IsTransientError returns true if err represents a retryable transient failure.
func IsTransientError(err error) bool {
	if err == nil {
		return false
	}
	var de *DeliveryError
	if errors.As(err, &de) {
		return de.Transient
	}
	// Unknown/network errors default to transient
	return true
}
