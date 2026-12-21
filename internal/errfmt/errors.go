package errfmt

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"
)

// Fixed semantic exit codes per Wingmint CLI contract (exposed via `schema exit-codes --json`).
const (
	ExitOK        = 0
	ExitError     = 1
	ExitUsage     = 2
	ExitEmpty     = 3
	ExitAuth      = 4
	ExitNotFound  = 5
	ExitForbidden = 6
	ExitRateLimit = 7
	ExitRetryable = 8
	ExitDomain    = 9
	ExitConfig    = 10
)

// Matches 7-bit CSI/OSC/DCS/APC/PM/SOS and UTF-8 C1 CSI/OSC escape sequences.
var escapeSeqRe = regexp.MustCompile(
	`\x1b\[[0-9;?]*[ -/]*[@-~]` +
		`|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)` +
		`|\x1b[PX^_][^\x1b]*(?:\x1b\\)?` +
		`|\x{009b}[0-9;?]*[ -/]*[@-~]` +
		`|\x{009d}[^\x07\x{009c}\x1b]*(?:\x07|\x{009c}|\x1b\\)?`,
)

// Sanitize strips ANSI/C1 escape sequences and control characters from untrusted text.
func Sanitize(s string) string {
	s = escapeSeqRe.ReplaceAllString(s, "")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case unicode.IsControl(r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Error is a structured CLI error carrying a fixed exit code, machine-readable
// error type, human message, and optional hint/request ID.
type Error struct {
	Code      int          `json:"exit_code"`
	Type      string       `json:"type"`
	Message   string       `json:"message"`
	Detail    string       `json:"detail,omitempty"`
	Hint      string       `json:"hint,omitempty"`
	RequestID string       `json:"request_id,omitempty"`
	Fields    []FieldError `json:"field_errors,omitempty"`
	cause     error
}

// FieldError describes one field-level validation error.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	if e.Detail != "" && e.Detail != e.Message {
		return fmt.Sprintf("%s: %s", e.Message, e.Detail)
	}
	return e.Message
}

func (e *Error) Unwrap() error {
	return e.cause
}

// New creates a structured CLI error.
func New(code int, errType, msg string) *Error {
	return &Error{Code: code, Type: errType, Message: msg}
}

// CodeName returns the canonical machine-readable type name for an exit code.
func CodeName(code int) string {
	switch code {
	case ExitOK:
		return "success"
	case ExitUsage:
		return "usage_error"
	case ExitEmpty:
		return "empty"
	case ExitAuth:
		return "auth_required"
	case ExitNotFound:
		return "not_found"
	case ExitForbidden:
		return "forbidden"
	case ExitRateLimit:
		return "rate_limited"
	case ExitRetryable:
		return "retryable"
	case ExitDomain:
		return "domain_error"
	case ExitConfig:
		return "config_error"
	default:
		return "error"
	}
}

// Wrap wraps an underlying error into a structured CLI error.
func Wrap(code int, msg string, err error) *Error {
	detail := ""
	if err != nil {
		detail = err.Error()
	}
	return &Error{Code: code, Type: CodeName(code), Message: msg, Detail: detail, cause: err}
}

// WithHint attaches an actionable next-step hint.
func (e *Error) WithHint(hint string) *Error {
	e.Hint = hint
	return e
}

// WithRequestID attaches an API request ID for support correlation.
func (e *Error) WithRequestID(reqID string) *Error {
	e.RequestID = reqID
	return e
}

// WithFields attaches field validation errors.
func (e *Error) WithFields(fields []FieldError) *Error {
	e.Fields = fields
	return e
}

func Usage(msg string) *Error     { return New(ExitUsage, "usage_error", msg) }
func Empty() *Error               { return New(ExitEmpty, "empty", "no results found") }
func Auth(msg string) *Error      { return New(ExitAuth, "auth_required", msg) }
func NotFound(msg string) *Error  { return New(ExitNotFound, "not_found", msg) }
func Forbidden(msg string) *Error { return New(ExitForbidden, "forbidden", msg) }
func RateLimit(msg string) *Error { return New(ExitRateLimit, "rate_limited", msg) }
func Retryable(msg string) *Error { return New(ExitRetryable, "retryable", msg) }
func Domain(msg string) *Error    { return New(ExitDomain, "domain_error", msg) }
func Config(msg string) *Error    { return New(ExitConfig, "config_error", msg) }

// ExitCode extracts the semantic exit code from any error.
func ExitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	var ce *Error
	if errors.As(err, &ce) {
		return ce.Code
	}
	return ExitError
}

// WriteError writes a structured JSON or sanitized human-readable error to w (always stderr).
func WriteError(w io.Writer, err error, asJSON bool) {
	if err == nil {
		return
	}
	var ce *Error
	if !errors.As(err, &ce) {
		ce = &Error{Code: ExitError, Type: "error", Message: err.Error()}
	}
	if asJSON {
		enc := json.NewEncoder(w)
		_ = enc.Encode(map[string]any{"error": ce})
		return
	}
	_, _ = fmt.Fprintf(w, "error: %s\n", Sanitize(ce.Error()))
	for _, f := range ce.Fields {
		_, _ = fmt.Fprintf(w, "  - %s: %s\n", Sanitize(f.Field), Sanitize(f.Message))
	}
	if ce.Hint != "" {
		_, _ = fmt.Fprintf(w, "hint: %s\n", Sanitize(ce.Hint))
	}
	if ce.RequestID != "" {
		_, _ = fmt.Fprintf(w, "request_id: %s\n", Sanitize(ce.RequestID))
	}
}

// ExitCodeEntry describes one exit code for introspection commands.
type ExitCodeEntry struct {
	Code        int    `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ExitCodeTable returns the canonical exit code reference table.
func ExitCodeTable() []ExitCodeEntry {
	return []ExitCodeEntry{
		{ExitOK, "success", "Operation completed successfully"},
		{ExitError, "error", "General error"},
		{ExitUsage, "usage", "Invalid usage, flags, or validation error"},
		{ExitEmpty, "empty", "Query or list returned no results"},
		{ExitAuth, "auth_required", "Authentication required or API key invalid/revoked"},
		{ExitNotFound, "not_found", "Resource not found"},
		{ExitForbidden, "forbidden", "Permission denied or membership inactive"},
		{ExitRateLimit, "rate_limited", "API rate limit exceeded"},
		{ExitRetryable, "retryable", "Transient network or server error, safe to retry"},
		{ExitDomain, "domain_error", "Domain conflict or booking gate block"},
		{ExitConfig, "config_error", "Local configuration or credential store error"},
	}
}
