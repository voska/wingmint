package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/voska/wingmint/internal/errfmt"
)

func TestValidateResourceID(t *testing.T) {
	if id, err := ValidateResourceID("reservation id", "rsv_01hk8b2c8d9p0q1r2s3t4v5w6x"); err != nil || id != "rsv_01hk8b2c8d9p0q1r2s3t4v5w6x" {
		t.Fatalf("valid id failed: %q, %v", id, err)
	}
	for _, bad := range []string{"", ".", "../etc", "a/b", "a\\b", "id?x=1", "id#frag", "id%20", "id\n", "id\u009b", "has space"} {
		if _, err := ValidateResourceID("id", bad); err == nil {
			t.Fatalf("expected error for bad id %q", bad)
		}
	}
}

func TestParseTimestamp(t *testing.T) {
	// RFC3339 passes through normalized to UTC.
	got, err := ParseTimestamp("2026-12-22T10:30:00-06:00", "America/Chicago")
	if err != nil || got != "2026-12-22T16:30:00Z" {
		t.Fatalf("RFC3339 offset = (%q, %v), want 2026-12-22T16:30:00Z", got, err)
	}
	// Club-local wall clock converts via America/Chicago (CST = UTC-6 in Dec).
	got, err = ParseTimestamp("2026-12-22 10:30", "America/Chicago")
	if err != nil || got != "2026-12-22T16:30:00Z" {
		t.Fatalf("local wall clock = (%q, %v), want 2026-12-22T16:30:00Z", got, err)
	}
	if _, err := ParseTimestamp("not-a-date", "America/Chicago"); err == nil {
		t.Fatal("expected error for invalid timestamp")
	}
}

func TestClientAuthHeadersIdempotencyAndErrors(t *testing.T) {
	var seenAuth, seenIdem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		seenIdem = r.Header.Get("Idempotency-Key")
		switch r.URL.Path {
		case "/api/v1/club":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"object":   "club",
				"id":       "org_1",
				"slug":     "mintwood",
				"name":     "Mintwood Flying Club",
				"timezone": "America/Chicago",
				"auth":     map[string]any{"key_type": "service", "role": "admin", "scope": "write"},
			})
		case "/api/v1/reservations":
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":     409,
				"code":       "conflict",
				"detail":     "Aircraft already booked",
				"request_id": "req_01abc",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "wm_sk_live_0123456789abcdef", "test", false, nil)
	club, err := c.GetClub(context.Background())
	if err != nil {
		t.Fatalf("GetClub: %v", err)
	}
	if club.Slug != "mintwood" || seenAuth != "Bearer wm_sk_live_0123456789abcdef" {
		t.Fatalf("unexpected club or auth: %+v / %q", club, seenAuth)
	}

	err = c.DoJSON(context.Background(), http.MethodPost, "/reservations", nil, map[string]any{"purpose": "solo"}, "", nil)
	if errfmt.ExitCode(err) != errfmt.ExitDomain {
		t.Fatalf("conflict exit code = %d, want %d (%v)", errfmt.ExitCode(err), errfmt.ExitDomain, err)
	}
	if strings.TrimSpace(seenIdem) == "" {
		t.Fatal("expected auto-generated Idempotency-Key on POST")
	}
}

func TestResolveMemberExactAndAmbiguous(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		data := []Member{}
		switch q {
		case "dan":
			data = []Member{
				{ID: "member_1", Name: "Dan Miller", Email: "dan@mintwoodflying.example"},
				{ID: "member_2", Name: "Dana Reed", Email: "dana@mintwoodflying.example"},
			}
		case "Dan Miller":
			data = []Member{
				{ID: "member_1", Name: "Dan Miller", Email: "dan@mintwoodflying.example"},
				{ID: "member_2", Name: "Dan Miller Jr", Email: "danjr@mintwoodflying.example"},
			}
		}
		_ = json.NewEncoder(w).Encode(ListEnvelope[Member]{Object: "list", Data: data})
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "wm_sk_live_0123456789abcdef", "test", false, nil)
	// Ambiguous partial match fails with ExitUsage.
	if _, err := c.ResolveMember(context.Background(), "dan", false); errfmt.ExitCode(err) != errfmt.ExitUsage {
		t.Fatalf("expected ExitUsage for ambiguous match, got %v", err)
	}
	// Exact full name disambiguates cleanly.
	m, err := c.ResolveMember(context.Background(), "Dan Miller", false)
	if err != nil || m.ID != "member_1" {
		t.Fatalf("exact match failed: %+v, %v", m, err)
	}
}

func TestRedirectOrigins(t *testing.T) {
	request := func(raw string) *http.Request {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		return req
	}
	for _, tc := range []struct {
		from, to string
		allow    bool
	}{
		{"https://Example.test", "https://example.test:443/api/v1", true},
		{"http://localhost", "http://LOCALHOST:80/", true},
		{"http://localhost:443", "https://localhost:443", false},
		{"https://localhost:80", "http://localhost:80", false},
		{"https://example.test", "https://other.example.test", false},
		{"https://example.test", "https://example.test:444", false},
	} {
		err := safeCheckRedirect(request(tc.to), []*http.Request{request(tc.from)})
		if (err == nil) != tc.allow {
			t.Errorf("%s to %s: allowed=%v", tc.from, tc.to, err == nil)
		}
	}
	if err := safeCheckRedirect(request("https://example.test"), make([]*http.Request, 10)); errfmt.ExitCode(err) != errfmt.ExitRetryable {
		t.Error("redirect limit not enforced")
	}
}
