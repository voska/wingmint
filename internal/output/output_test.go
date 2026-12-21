package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestWriteJSONAndResultsOnlyAndSelect(t *testing.T) {
	envelope := map[string]any{
		"object": "list",
		"url":    "/api/v1/aircraft",
		"data": []any{
			map[string]any{
				"id":          "aircraft_01",
				"tail_number": "N017WM",
				"status":      "active",
				"rate":        map[string]any{"amount": 16500, "currency": "usd"},
			},
		},
		"has_more":    false,
		"next_cursor": nil,
	}

	var buf bytes.Buffer
	opts := Options{
		Mode:        ModeJSON,
		ResultsOnly: true,
		Select:      []string{"id", "tail_number", "rate.amount"},
		Stdout:      &buf,
	}
	if err := opts.Write(envelope); err != nil {
		t.Fatalf("Write: %v", err)
	}

	var got []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("Unmarshal: %v (%s)", err, buf.String())
	}
	if len(got) != 1 || got[0]["tail_number"] != "N017WM" || got[0]["rate.amount"] != float64(16500) {
		t.Fatalf("unexpected projected output: %#v", got)
	}
}

func TestWritePlainSanitizesANSIAndControls(t *testing.T) {
	var buf bytes.Buffer
	opts := Options{
		Mode:    ModePlain,
		NoColor: true,
		Stdout:  &buf,
	}
	row := []any{
		map[string]any{
			"id":    "rsv_1",
			"notes": "\x1b[31mFAKE\x1b[0m\nline2\x00end",
		},
	}
	if err := opts.Write(row, "id", "notes"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	out := buf.String()
	if strings.Contains(out, "\x1b") || strings.Contains(out, "\x00") {
		t.Fatalf("control/ANSI leaked into output: %q", out)
	}
	if !strings.Contains(out, "rsv_1\tFAKE line2end") {
		t.Fatalf("unexpected plain output: %q", out)
	}
}

func TestWritePlainDotPathSelectAndNestedStructNormalize(t *testing.T) {
	type nestedClub struct {
		Slug string `json:"slug"`
	}
	var buf bytes.Buffer
	opts := Options{
		Mode:    ModePlain,
		Select:  []string{"profile", "club.slug"},
		NoColor: true,
		Stdout:  &buf,
	}
	data := map[string]any{
		"profile": "mfc",
		"club":    &nestedClub{Slug: "mintwood"},
	}
	if err := opts.Write(data); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if !strings.Contains(buf.String(), "mfc\tmintwood") {
		t.Fatalf("dot-path plain select failed: %q", buf.String())
	}
}

func TestSanitizeStripsC1ControlAndCSI(t *testing.T) {
	in := "ok\u009b31mRED\u0085end"
	got := SanitizeCell(in)
	if strings.ContainsAny(got, "\x1b\u009b\u0085") {
		t.Fatalf("C1 control leaked: %q", got)
	}
	if got != "okREDend" {
		t.Fatalf("SanitizeCell = %q, want okREDend", got)
	}
}

func TestIsEmptyList(t *testing.T) {
	if !IsEmptyList(map[string]any{"object": "list", "data": []any{}}) {
		t.Fatal("expected empty list true")
	}
	if IsEmptyList(map[string]any{"object": "list", "data": []any{map[string]any{"id": "1"}}}) {
		t.Fatal("expected non-empty list false")
	}
	if IsEmptyList(map[string]any{"object": "aircraft", "id": "aircraft_1"}) {
		t.Fatal("expected single object false")
	}
}
