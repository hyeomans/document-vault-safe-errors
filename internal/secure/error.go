package secure

import (
	"errors"
	"fmt"
	"net/http"
)

type SafeError struct {
	Code     string
	UserMsg  string
	Status   int
	Internal error
	Metadata map[string]string
}

func New(code, userMsg string, status int, internal error, metadata map[string]string) *SafeError {
	return &SafeError{
		Code:     code,
		UserMsg:  userMsg,
		Status:   status,
		Internal: internal,
		Metadata: metadata,
	}
}

func (e *SafeError) Error() string {
	return e.UserMsg
}

func (e *SafeError) Unwrap() error {
	return e.Internal
}

func (e *SafeError) LogString() string {
	return fmt.Sprintf("code=%s status=%d msg=%s cause=%v meta=%v",
		e.Code, e.Status, e.UserMsg, e.Internal, e.Metadata)
}

func (e *SafeError) PublicMetadata() map[string]string {
	if len(e.Metadata) == 0 {
		return nil
	}

	out := make(map[string]string, len(e.Metadata))
	for key, value := range e.Metadata {
		out[key] = value
	}
	return out
}

func As(err error) (*SafeError, bool) {
	var safeErr *SafeError
	if !errors.As(err, &safeErr) {
		return nil, false
	}
	return safeErr, true
}

func StatusOf(err error) int {
	if safeErr, ok := As(err); ok && safeErr.Status != 0 {
		return safeErr.Status
	}
	return http.StatusInternalServerError
}

func CodeOf(err error) string {
	if safeErr, ok := As(err); ok && safeErr.Code != "" {
		return safeErr.Code
	}
	return "INTERNAL"
}

func MessageOf(err error) string {
	if safeErr, ok := As(err); ok && safeErr.UserMsg != "" {
		return safeErr.UserMsg
	}
	return "Something went wrong."
}
