package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/muesli/termenv"

	"github.com/voska/wingmint/internal/errfmt"
)

// Mode controls stdout formatting.
type Mode int

const (
	ModeHuman Mode = iota
	ModeJSON
	ModePlain
)

// Options configures CLI output formatting.
type Options struct {
	Mode        Mode
	ResultsOnly bool
	Select      []string
	Pretty      bool
	Quiet       bool
	NoColor     bool
	Stdout      io.Writer
	Stderr      io.Writer
}

// NewOptions constructs Options from CLI flags, writers, and environment.
func NewOptions(jsonFlag, plainFlag, resultsOnly, quiet, noColor bool, selectFields []string, stdout, stderr io.Writer) Options {
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	stdoutTTY := isWriterTTY(stdout)
	mode := ModeHuman
	switch {
	case jsonFlag:
		mode = ModeJSON
	case plainFlag:
		mode = ModePlain
	default:
		if os.Getenv("WINGMINT_AUTO_JSON") == "1" && !stdoutTTY {
			mode = ModeJSON
		}
	}
	if os.Getenv("NO_COLOR") != "" {
		noColor = true
	}
	var cleanedSelect []string
	for _, s := range selectFields {
		for _, part := range strings.Split(s, ",") {
			if p := strings.TrimSpace(part); p != "" {
				cleanedSelect = append(cleanedSelect, p)
			}
		}
	}
	return Options{
		Mode:        mode,
		ResultsOnly: resultsOnly,
		Select:      cleanedSelect,
		Pretty:      stdoutTTY,
		Quiet:       quiet,
		NoColor:     noColor,
		Stdout:      stdout,
		Stderr:      stderr,
	}
}

func isWriterTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// SanitizeCell strips ANSI/C1 escape sequences and control characters from untrusted text.
func SanitizeCell(s string) string {
	return errfmt.Sanitize(s)
}

// StripEnvelope unwraps Wingmint's `{ "object": "list", "data": [...] }` envelope.
func StripEnvelope(data any) any {
	m, ok := normalize(data).(map[string]any)
	if !ok {
		return data
	}
	if m["object"] == "list" {
		if arr, ok := m["data"].([]any); ok {
			return arr
		}
		return []any{}
	}
	return data
}

// IsEmptyList reports whether data represents a Wingmint list with zero items.
func IsEmptyList(data any) bool {
	norm := normalize(data)
	switch v := norm.(type) {
	case []any:
		return len(v) == 0
	case map[string]any:
		if v["object"] == "list" {
			arr, ok := v["data"].([]any)
			return !ok || len(arr) == 0
		}
	}
	return false
}

// ProjectFields filters maps or slices of maps down to the requested dot-paths.
func ProjectFields(data any, fields []string) any {
	if len(fields) == 0 {
		return data
	}
	norm := normalize(data)
	switch v := norm.(type) {
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = projectOne(item, fields)
		}
		return out
	case map[string]any:
		if v["object"] == "list" {
			if arr, ok := v["data"].([]any); ok {
				cp := make(map[string]any, len(v))
				for k, val := range v {
					cp[k] = val
				}
				projected := make([]any, len(arr))
				for i, item := range arr {
					projected[i] = projectOne(item, fields)
				}
				cp["data"] = projected
				return cp
			}
		}
		return projectOne(v, fields)
	default:
		return norm
	}
}

func projectOne(item any, fields []string) any {
	m, ok := item.(map[string]any)
	if !ok {
		return item
	}
	out := make(map[string]any, len(fields))
	for _, f := range fields {
		if val, found := lookupPath(m, f); found {
			out[f] = val
		}
	}
	return out
}

func lookupPath(m map[string]any, path string) (any, bool) {
	// Support already-projected dotted keys (e.g. from ProjectFields) before nested traversal.
	if val, exists := m[path]; exists {
		return val, true
	}
	parts := strings.Split(path, ".")
	var cur any = m
	for _, part := range parts {
		cm, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		next, exists := cm[part]
		if !exists {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

// Write renders data according to Options (always to stdout).
func (o Options) Write(data any, preferredColumns ...string) error {
	w := o.Stdout
	if w == nil {
		w = os.Stdout
	}
	payload := data
	if o.ResultsOnly {
		payload = StripEnvelope(payload)
	}
	if len(o.Select) > 0 {
		payload = ProjectFields(payload, o.Select)
	}

	switch o.Mode {
	case ModeJSON:
		return writeJSON(w, payload, o.Pretty)
	case ModePlain:
		tableData := StripEnvelope(payload)
		headers, rows := toTable(tableData, preferredColumns, o.Select)
		writePlain(w, headers, rows)
		return nil
	default:
		tableData := StripEnvelope(payload)
		headers, rows := toTable(tableData, preferredColumns, o.Select)
		useColor := !o.NoColor && isWriterTTY(w)
		writeHumanTable(w, headers, rows, useColor)
		return nil
	}
}

// Hint prints a secondary hint to stderr unless --quiet is active.
func (o Options) Hint(format string, args ...any) {
	if o.Quiet {
		return
	}
	w := o.Stderr
	if w == nil {
		w = os.Stderr
	}
	msg := SanitizeCell(fmt.Sprintf(format, args...))
	if !o.NoColor && isWriterTTY(w) {
		p := termenv.ColorProfile()
		msg = termenv.String(msg).Foreground(p.Color("8")).String()
	}
	_, _ = fmt.Fprintln(w, msg)
}

// Success prints a confirmation status line to stderr unless --quiet is active.
func (o Options) Success(format string, args ...any) {
	if o.Quiet {
		return
	}
	w := o.Stderr
	if w == nil {
		w = os.Stderr
	}
	msg := "OK: " + SanitizeCell(fmt.Sprintf(format, args...))
	if !o.NoColor && isWriterTTY(w) {
		p := termenv.ColorProfile()
		msg = termenv.String(msg).Foreground(p.Color("2")).String()
	}
	_, _ = fmt.Fprintln(w, msg)
}

func writeJSON(w io.Writer, data any, pretty bool) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if pretty {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(data); err != nil {
		return fmt.Errorf("encode json output: %w", err)
	}
	return nil
}

func writePlain(w io.Writer, headers []string, rows [][]string) {
	if len(headers) > 0 {
		clean := make([]string, len(headers))
		for i, h := range headers {
			clean[i] = SanitizeCell(h)
		}
		_, _ = fmt.Fprintln(w, strings.Join(clean, "\t"))
	}
	for _, row := range rows {
		_, _ = fmt.Fprintln(w, strings.Join(row, "\t"))
	}
}

func writeHumanTable(w io.Writer, headers []string, rows [][]string, useColor bool) {
	if len(headers) == 0 && len(rows) == 0 {
		return
	}
	cleanHeaders := make([]string, len(headers))
	widths := make([]int, len(headers))
	for i, h := range headers {
		cleanHeaders[i] = SanitizeCell(h)
		widths[i] = utf8.RuneCountInString(cleanHeaders[i])
	}
	for _, row := range rows {
		for i, cell := range row {
			if i < len(widths) {
				if rw := utf8.RuneCountInString(cell); rw > widths[i] {
					widths[i] = rw
				}
			}
		}
	}
	if len(cleanHeaders) > 0 {
		parts := make([]string, len(cleanHeaders))
		bold := termenv.Style{}.Bold()
		for i, h := range cleanHeaders {
			padded := padRight(h, widths[i])
			if useColor {
				parts[i] = bold.Styled(padded)
			} else {
				parts[i] = padded
			}
		}
		_, _ = fmt.Fprintln(w, strings.Join(parts, "  "))
		sep := make([]string, len(cleanHeaders))
		for i, width := range widths {
			sep[i] = strings.Repeat("-", width)
		}
		_, _ = fmt.Fprintln(w, strings.Join(sep, "  "))
	}
	for _, row := range rows {
		parts := make([]string, len(cleanHeaders))
		for i := range cleanHeaders {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			parts[i] = padRight(cell, widths[i])
		}
		_, _ = fmt.Fprintln(w, strings.Join(parts, "  "))
	}
}

func padRight(s string, width int) string {
	rw := utf8.RuneCountInString(s)
	if rw >= width {
		return s
	}
	return s + strings.Repeat(" ", width-rw)
}

// normalize always round-trips through JSON so nested Go structs and typed slices
// inside maps (e.g. map[string]any{"club": *api.Club}) become uniform map/slice trees.
func normalize(data any) any {
	if data == nil {
		return nil
	}
	b, err := json.Marshal(data)
	if err != nil {
		return data
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return data
	}
	return out
}

func toTable(data any, preferred, selected []string) ([]string, [][]string) {
	norm := normalize(data)
	switch v := norm.(type) {
	case []any:
		if len(v) == 0 {
			return nil, nil
		}
		headers := chooseHeaders(v, preferred, selected)
		rows := make([][]string, len(v))
		for i, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				rows[i] = []string{SanitizeCell(formatScalar(item))}
				continue
			}
			row := make([]string, len(headers))
			for j, h := range headers {
				if val, exists := lookupPath(m, h); exists {
					row[j] = SanitizeCell(formatScalar(val))
				}
			}
			rows[i] = row
		}
		return headers, rows
	case map[string]any:
		headers := chooseSingleHeaders(v, preferred, selected)
		row := make([]string, len(headers))
		for i, h := range headers {
			if val, exists := lookupPath(v, h); exists {
				row[i] = SanitizeCell(formatScalar(val))
			}
		}
		return headers, [][]string{row}
	default:
		return nil, [][]string{{SanitizeCell(formatScalar(norm))}}
	}
}

func chooseHeaders(items []any, preferred, selected []string) []string {
	if len(selected) > 0 {
		return selected
	}
	if len(preferred) > 0 {
		return preferred
	}
	seen := map[string]bool{}
	var headers []string
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		for k := range m {
			if !seen[k] {
				seen[k] = true
				headers = append(headers, k)
			}
		}
	}
	sort.Strings(headers)
	return headers
}

func chooseSingleHeaders(m map[string]any, preferred, selected []string) []string {
	if len(selected) > 0 {
		return selected
	}
	if len(preferred) > 0 {
		return preferred
	}
	headers := make([]string, 0, len(m))
	for k := range m {
		headers = append(headers, k)
	}
	sort.Strings(headers)
	return headers
}

func formatScalar(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case map[string]any, []any:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprint(t)
		}
		return string(b)
	default:
		return fmt.Sprint(t)
	}
}
