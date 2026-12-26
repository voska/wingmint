package cmd

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/voska/wingmint/internal/api"
	"github.com/voska/wingmint/internal/errfmt"
)

func TestSchemaExitCodesAndVersion(t *testing.T) {
	info := BuildInfo{Version: "0.1.0", Commit: "abc1234", Date: "2026-12-21T00:00:00Z"}

	var out, errBuf bytes.Buffer
	code := Execute([]string{"schema", "exit-codes", "--json"}, info, strings.NewReader(""), &out, &errBuf)
	if code != errfmt.ExitOK {
		t.Fatalf("schema exit-codes exit=%d stderr=%s", code, errBuf.String())
	}
	var table []errfmt.ExitCodeEntry
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatalf("unmarshal exit-codes: %v (%s)", err, out.String())
	}
	if len(table) != 11 {
		t.Fatalf("expected 11 exit codes, got %d", len(table))
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"version", "--json"}, info, strings.NewReader(""), &out, &errBuf)
	if code != errfmt.ExitOK || !strings.Contains(out.String(), `"version":"0.1.0"`) {
		t.Fatalf("version failed: code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	// Regression: --help exits 0 on root and leaf commands and NEVER executes mutations.
	for _, helpArgs := range [][]string{
		{"--help"},
		{"version", "--help"},
		{"reservations", "cancel", "rsv_01hk8b2c8d9p0q1r2s3t4v5w6x", "--force", "--help"},
	} {
		out.Reset()
		errBuf.Reset()
		code = Execute(helpArgs, info, strings.NewReader(""), &out, &errBuf)
		if code != errfmt.ExitOK {
			t.Fatalf("%v exit=%d, want 0 (stderr=%s)", helpArgs, code, errBuf.String())
		}
		if errBuf.Len() != 0 {
			t.Fatalf("%v wrote unexpected stderr: %s", helpArgs, errBuf.String())
		}
	}
}

func TestAuthAndReservationEndToEnd(t *testing.T) {
	t.Setenv("WINGMINT_CONFIG_DIR", t.TempDir())
	t.Setenv("WINGMINT_KEYRING_BACKEND", "file")
	t.Setenv("WINGMINT_KEYRING_PASSPHRASE", "test-pass")
	t.Setenv("WINGMINT_TOKEN", "")

	var lastCreateBody map[string]any
	var lastDryRun string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer wm_sk_live_0123456789abcdef" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": "authentication_invalid", "detail": "bad key"})
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/club":
			_ = json.NewEncoder(w).Encode(api.Club{
				Object:   "club",
				ID:       "org_mintwood",
				Slug:     "mintwood",
				Name:     "Mintwood Flying Club",
				Timezone: "America/Chicago",
				Auth:     api.ClubAuth{KeyType: "service", Role: "admin", Scope: "write"},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/aircraft":
			_ = json.NewEncoder(w).Encode(api.ListEnvelope[api.Aircraft]{
				Object: "list",
				Data: []api.Aircraft{
					{ID: "aircraft_01hk7ap9z3pvrq6m8we4xtns52", TailNumber: "N017WM", Make: "Cessna", Model: "172S", Status: "active"},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/members":
			q := strings.ToLower(r.URL.Query().Get("q"))
			var data []api.Member
			if strings.Contains(q, "sarah") {
				data = []api.Member{{ID: "member_01hk7b0q2e9m8v4r3t5y6p1n7c", Name: "Sarah", Email: "sarah@mintwoodflying.example", Status: "active"}}
			} else if strings.Contains(q, "ryan") {
				data = []api.Member{{ID: "member_01hk7b0q2e9m8v4r3t5y6p1n7d", Name: "Ryan", Email: "ryan@mintwoodflying.example", Status: "active", IsInstructor: true}}
			}
			_ = json.NewEncoder(w).Encode(api.ListEnvelope[api.Member]{Object: "list", Data: data})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/reservations":
			lastDryRun = r.URL.Query().Get("dry_run")
			_ = json.NewDecoder(r.Body).Decode(&lastCreateBody)
			if lastDryRun == "true" {
				_ = json.NewEncoder(w).Encode(api.ReservationPreview{
					Object:     "reservation_preview",
					DryRun:     true,
					OK:         true,
					AircraftID: "aircraft_01hk7ap9z3pvrq6m8we4xtns52",
					MemberID:   "member_01hk7b0q2e9m8v4r3t5y6p1n7c",
					StartAt:    "2026-12-22T16:30:00Z",
					EndAt:      "2026-12-22T18:30:00Z",
					Purpose:    "dual",
				})
				return
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(api.Reservation{
				Object:     "reservation",
				ID:         "rsv_01hk8b2c8d9p0q1r2s3t4v5w6x",
				Status:     "active",
				AircraftID: "aircraft_01hk7ap9z3pvrq6m8we4xtns52",
				MemberID:   "member_01hk7b0q2e9m8v4r3t5y6p1n7c",
				StartAt:    "2026-12-22T16:30:00Z",
				EndAt:      "2026-12-22T18:30:00Z",
				Purpose:    "dual",
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/reservations/rsv_01hk8b2c8d9p0q1r2s3t4v5w6x":
			_ = json.NewEncoder(w).Encode(api.Reservation{
				Object: "reservation",
				ID:     "rsv_01hk8b2c8d9p0q1r2s3t4v5w6x",
				Status: "cancelled",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/reservations":
			_ = json.NewEncoder(w).Encode(api.ListEnvelope[api.Reservation]{Object: "list", Data: []api.Reservation{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	info := BuildInfo{Version: "test"}
	var out, errBuf bytes.Buffer

	// 1. Login via --token-stdin.
	code := Execute(
		[]string{"auth", "login", "--token-stdin", "--base-url", srv.URL, "--json"},
		info,
		strings.NewReader("wm_sk_live_0123456789abcdef\n"),
		&out,
		&errBuf,
	)
	if code != errfmt.ExitOK {
		t.Fatalf("auth login exit=%d err=%s", code, errBuf.String())
	}

	// 2. Dry-run reservation create with tail + pilot + instructor + club-local CST times.
	out.Reset()
	errBuf.Reset()
	code = Execute(
		[]string{
			"reservations", "create",
			"--tail", "N017WM",
			"--pilot", "Sarah",
			"--instructor", "Ryan",
			"--start", "2026-12-22 10:30",
			"--end", "2026-12-22 12:30",
			"--purpose", "dual",
			"--notes", "IFR currency flight",
			"--dry-run", "--json",
		},
		info,
		strings.NewReader(""),
		&out,
		&errBuf,
	)
	if code != errfmt.ExitOK {
		t.Fatalf("dry-run create exit=%d err=%s", code, errBuf.String())
	}
	if lastDryRun != "true" {
		t.Fatalf("expected dry_run=true, got %q", lastDryRun)
	}
	if lastCreateBody["start_at"] != "2026-12-22T16:30:00Z" || lastCreateBody["end_at"] != "2026-12-22T18:30:00Z" {
		t.Fatalf("CST conversion failed: %#v", lastCreateBody)
	}

	// 3. Live reservation create.
	out.Reset()
	errBuf.Reset()
	code = Execute(
		[]string{
			"reservations", "create",
			"--tail", "N017WM",
			"--pilot", "Sarah",
			"--instructor", "Ryan",
			"--start", "2026-12-22 10:30",
			"--end", "2026-12-22 12:30",
			"--purpose", "dual",
			"--json",
		},
		info,
		strings.NewReader(""),
		&out,
		&errBuf,
	)
	if code != errfmt.ExitOK || !strings.Contains(out.String(), "rsv_01hk8b2c8d9p0q1r2s3t4v5w6x") {
		t.Fatalf("live create exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	// 4. Cancel refuses without --force in non-interactive mode.
	out.Reset()
	errBuf.Reset()
	code = Execute(
		[]string{"reservations", "cancel", "rsv_01hk8b2c8d9p0q1r2s3t4v5w6x", "--no-input", "--json"},
		info,
		strings.NewReader(""),
		&out,
		&errBuf,
	)
	if code != errfmt.ExitUsage {
		t.Fatalf("cancel without --force exit=%d, want %d", code, errfmt.ExitUsage)
	}

	// 5. Cancel succeeds with --force.
	out.Reset()
	errBuf.Reset()
	code = Execute(
		[]string{"reservations", "cancel", "rsv_01hk8b2c8d9p0q1r2s3t4v5w6x", "--force", "--json"},
		info,
		strings.NewReader(""),
		&out,
		&errBuf,
	)
	if code != errfmt.ExitOK {
		t.Fatalf("cancel with --force exit=%d err=%s", code, errBuf.String())
	}

	// 6. Empty list returns ExitEmpty (3).
	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"reservations", "list", "--json"}, info, strings.NewReader(""), &out, &errBuf)
	if code != errfmt.ExitEmpty {
		t.Fatalf("empty list exit=%d, want %d", code, errfmt.ExitEmpty)
	}
}

func TestTokenOverrideUsesItsOwnClubTimezone(t *testing.T) {
	storedKey, otherKey := "wm_sk_live_"+rand.Text(), "wm_sk_live_"+rand.Text()
	var startAt any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/club":
			tz := "America/Chicago"
			if r.Header.Get("Authorization") == "Bearer "+otherKey {
				tz = "America/Los_Angeles"
			}
			_ = json.NewEncoder(w).Encode(api.Club{Object: "club", Slug: "club", Name: "Club", Timezone: tz})
		case "/api/v1/reservations":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			startAt = body["start_at"]
			_ = json.NewEncoder(w).Encode(api.ReservationPreview{Object: "reservation_preview", DryRun: true, OK: true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	run := func(args ...string) {
		t.Helper()
		var out, errBuf bytes.Buffer
		if code := Execute(args, BuildInfo{Version: "test"}, strings.NewReader(storedKey+"\n"), &out, &errBuf); code != errfmt.ExitOK {
			t.Fatalf("%v exit=%d err=%s", args, code, errBuf.String())
		}
	}
	t.Setenv("WINGMINT_CONFIG_DIR", t.TempDir())
	t.Setenv("WINGMINT_KEYRING_BACKEND", "file")
	t.Setenv("WINGMINT_KEYRING_PASSPHRASE", "test-pass")
	t.Setenv("WINGMINT_TOKEN", "")
	run("auth", "login", "--token-stdin", "--base-url", srv.URL)

	create := []string{
		"reservations", "create",
		"--aircraft-id", "aircraft_01hk7ap9z3pvrq6m8we4xtns52",
		"--start", "2026-12-22 10:30", "--end", "2026-12-22 12:30", "--dry-run", "--json",
	}
	for _, tc := range []struct{ name, env, flag, want string }{
		{"stored key", "", "", "2026-12-22T16:30:00Z"},
		{"WINGMINT_TOKEN", otherKey, "", "2026-12-22T18:30:00Z"},
		{"--access-token", "", otherKey, "2026-12-22T18:30:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("WINGMINT_TOKEN", tc.env)
			args := create
			if tc.flag != "" {
				args = append([]string{"--access-token", tc.flag}, create...)
			}
			run(args...)
			if startAt != tc.want {
				t.Fatalf("start_at = %v, want %s", startAt, tc.want)
			}
		})
	}
}
