package problem

import (
	"errors"
	"net/http"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}
type Problem struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	RequestID string            `json:"requestId,omitempty"`
	Fields    []FieldError      `json:"fieldErrors,omitempty"`
	Details   map[string]string `json:"details,omitempty"`
}
type Error struct {
	Status  int
	Problem Problem
}

func (e *Error) Error() string { return e.Problem.Message }
func New(status int, code, message string) error {
	return &Error{Status: status, Problem: Problem{Code: code, Message: message}}
}
func Validation(message string, fields ...FieldError) error {
	return &Error{Status: http.StatusBadRequest, Problem: Problem{Code: "validation_error", Message: message, Fields: fields}}
}

func Translate(err error) *Error {
	var p *Error
	if errors.As(err, &p) {
		return p
	}
	switch {
	case apierrors.IsNotFound(err):
		return New(http.StatusNotFound, "not_found", "The requested Tenant was not found.").(*Error)
	case apierrors.IsAlreadyExists(err):
		return New(http.StatusConflict, "conflict", "A Tenant with this name already exists.").(*Error)
	case apierrors.IsConflict(err):
		return New(http.StatusConflict, "conflict", "The Tenant changed; refresh it before trying again.").(*Error)
	case apierrors.IsForbidden(err):
		return New(http.StatusForbidden, "forbidden", "The platform is not permitted to perform this operation.").(*Error)
	case apierrors.IsInvalid(err):
		return New(http.StatusBadRequest, "validation_error", "Kubernetes rejected the Tenant intent.").(*Error)
	case apierrors.IsTimeout(err), apierrors.IsServerTimeout(err), apierrors.IsServiceUnavailable(err):
		return New(http.StatusServiceUnavailable, "dependency_unavailable", "The Kubernetes API is temporarily unavailable.").(*Error)
	default:
		return New(http.StatusInternalServerError, "internal_error", "The platform could not complete the request.").(*Error)
	}
}
