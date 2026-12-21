package api

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/voska/wingmint/internal/errfmt"
)

// ValidateResourceID rejects untrusted or path-unsafe resource identifiers.
func ValidateResourceID(label, raw string) (string, error) {
	if raw == "" {
		return "", errfmt.Usage(label + " is required")
	}
	if raw == "." || strings.Contains(raw, "..") {
		return "", errfmt.Usage(label + " must not contain path traversal (. or ..)")
	}
	for _, r := range raw {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", errfmt.Usage(label + " must not contain control characters or whitespace")
		}
		switch r {
		case '/', '\\', '?', '#', '%':
			return "", errfmt.Usage(fmt.Sprintf("%s contains forbidden character %q", label, r))
		}
	}
	return raw, nil
}

// ParseTimestamp accepts RFC3339/ISO-8601 UTC or offset timestamps, OR club-local
// wall-clock times (`YYYY-MM-DD HH:MM` or `YYYY-MM-DDTHH:MM`), returning canonical
// RFC3339 UTC (`Z`) for the Wingmint API.
func ParseTimestamp(raw, clubTimezone string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errfmt.Usage("timestamp is required")
	}
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Format(time.RFC3339), nil
		}
	}

	tz := strings.TrimSpace(clubTimezone)
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "", errfmt.Wrap(errfmt.ExitConfig, "invalid club timezone "+tz, err)
	}
	for _, layout := range []string{
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04",
		"2006-01-02",
	} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t.UTC().Format(time.RFC3339), nil
		}
	}
	return "", errfmt.Usage(fmt.Sprintf("invalid timestamp %q (use YYYY-MM-DD HH:MM in club timezone %s or RFC3339 e.g. 2026-12-22T16:30:00Z)", raw, tz))
}
