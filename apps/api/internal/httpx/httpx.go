// Package httpx holds the HTTP conventions shared by every module: one JSON
// error envelope, one decoder, and the helpers that keep handlers thin.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

// Error is the single error shape the API returns. `code` is a stable machine
// string the web client switches on; `message` is safe to show a user.
type Error struct {
	RetryAfter int               `json:"-"`
	Status     int               `json:"-"`
	Code       string            `json:"code"`
	Message    string            `json:"message"`
	Fields     map[string]string `json:"fields,omitempty"`
	cause      error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.cause }

// WithCause attaches an internal error for logging. It is never serialised.
func (e *Error) WithCause(err error) *Error {
	clone := *e
	clone.cause = err
	return &clone
}

func newErr(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func BadRequest(code, msg string) *Error { return newErr(http.StatusBadRequest, code, msg) }
func Unauthorized(msg string) *Error     { return newErr(http.StatusUnauthorized, "unauthorized", msg) }
func Forbidden(code, msg string) *Error  { return newErr(http.StatusForbidden, code, msg) }
func NotFound(resource string) *Error {
	return newErr(http.StatusNotFound, "not_found", resource+" not found")
}
func Conflict(code, msg string) *Error { return newErr(http.StatusConflict, code, msg) }
func Internal(err error) *Error {
	return (&Error{Status: http.StatusInternalServerError, Code: "internal", Message: "Something went wrong."}).WithCause(err)
}

// Invalid builds a 422 carrying per-field messages, which is what the web forms
// render inline.
func Invalid(fields map[string]string) *Error {
	return &Error{
		Status:  http.StatusUnprocessableEntity,
		Code:    "validation_failed",
		Message: "Some fields need attention.",
		Fields:  fields,
	}
}

// Respond writes v as JSON. A nil body sends the status alone.
func Respond(w http.ResponseWriter, status int, v any) {
	if v == nil {
		w.WriteHeader(status)
		return
	}
	buf, err := json.Marshal(v)
	if err != nil {
		slog.Error("failed to marshal response", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf)
}

// Fail writes err as the JSON error envelope, logging 5xx causes.
func Fail(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		apiErr = Internal(err)
	}
	if apiErr.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(apiErr.RetryAfter))
	}
	if apiErr.Status >= 500 {
		slog.ErrorContext(r.Context(), "request failed",
			"error", apiErr.Error(),
			"path", r.URL.Path,
			"method", r.Method,
		)
	}
	Respond(w, apiErr.Status, map[string]any{"error": apiErr})
}

const maxBodyBytes = 1 << 20 // 1 MiB; attachments go to object storage, not here.

// Decode reads a JSON body into dst.
//
// Unknown fields are rejected rather than ignored. That is what enforces the
// rule in §09 that the server owns derived fields: a client that tries to write
// odometer_meters or total_cost_cents gets a 400 naming the field instead of a
// silent no-op.
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		switch {
		case errors.Is(err, io.EOF):
			return BadRequest("empty_body", "A JSON body is required.")
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			field := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
			if derivedFields[field] {
				return BadRequest("derived_field", fmt.Sprintf(
					"%q is computed by the server and cannot be set directly.", field))
			}
			return BadRequest("unknown_field", fmt.Sprintf("Unknown field %q.", field))
		default:
			var typeErr *json.UnmarshalTypeError
			if errors.As(err, &typeErr) {
				return Invalid(map[string]string{
					typeErr.Field: fmt.Sprintf("Expected %s.", typeErr.Type.String()),
				})
			}
			return BadRequest("malformed_json", "The request body is not valid JSON.").WithCause(err)
		}
	}

	// A second value in the stream usually means a client bug worth surfacing.
	if dec.More() {
		return BadRequest("trailing_data", "The request body must contain a single JSON object.")
	}
	return nil
}

// derivedFields are server-owned (§09). Naming them produces a far clearer error
// than "unknown field" when a client echoes back a whole object it just read.
var derivedFields = map[string]bool{
	"odometer_meters":  true, // on vehicle: recomputed from odometer readings
	"total_cost_cents": true, // on service record: labor + part lines
	"last_done_on":     true, // on maintenance item: newest confirmed record
	"last_done_meters": true,
	"confirmed_at":     true,
	"created_at":       true,
	"updated_at":       true,
	"deleted_at":       true,
}
