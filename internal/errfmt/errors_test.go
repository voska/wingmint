package errfmt

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestExitCodeExtraction(t *testing.T) {
	if got := ExitCode(nil); got != ExitOK {
		t.Fatalf("nil exit code = %d, want %d", got, ExitOK)
	}
	if got := ExitCode(errors.New("boom")); got != ExitError {
		t.Fatalf("plain error exit code = %d, want %d", got, ExitError)
	}
	if got := ExitCode(Domain("schedule overlap")); got != ExitDomain {
		t.Fatalf("domain error exit code = %d, want %d", got, ExitDomain)
	}
}

func TestWriteErrorJSON(t *testing.T) {
	var buf bytes.Buffer
	err := Domain("aircraft already booked").
		WithHint("pick another time or tail").
		WithRequestID("req_01test")

	WriteError(&buf, err, true)

	var parsed map[string]map[string]any
	if uerr := json.Unmarshal(buf.Bytes(), &parsed); uerr != nil {
		t.Fatalf("invalid json error output: %v (%s)", uerr, buf.String())
	}
	e := parsed["error"]
	if e["type"] != "domain_error" || e["request_id"] != "req_01test" {
		t.Fatalf("unexpected error json: %#v", e)
	}
}

func TestWriteErrorHuman(t *testing.T) {
	var buf bytes.Buffer
	err := Usage("validation failed").
		WithFields([]FieldError{{Field: "member_id", Message: "required"}}).
		WithHint("pass --pilot or --member-id")
	WriteError(&buf, err, false)
	out := buf.String()
	for _, want := range []string{"validation failed", "member_id: required", "hint: pass --pilot"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output:\n%s", want, out)
		}
	}
}

func TestExitCodeTableCompleteness(t *testing.T) {
	table := ExitCodeTable()
	if len(table) != 11 {
		t.Fatalf("expected 11 exit codes (0..10), got %d", len(table))
	}
	for i, entry := range table {
		if entry.Code != i {
			t.Fatalf("index %d has code %d", i, entry.Code)
		}
	}
}
