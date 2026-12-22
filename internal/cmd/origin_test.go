package cmd

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/voska/wingmint/internal/api"
	"github.com/voska/wingmint/internal/auth"
	"github.com/voska/wingmint/internal/config"
	"github.com/voska/wingmint/internal/errfmt"
)

func TestStoredKeyOrigin(t *testing.T) {
	for _, backend := range []string{"file", "keychain"} {
		t.Run(backend, func(t *testing.T) {
			keyring.MockInit()
			dir := t.TempDir()
			t.Setenv("WINGMINT_CONFIG_DIR", dir)
			t.Setenv("WINGMINT_KEYRING_BACKEND", backend)
			t.Setenv("WINGMINT_KEYRING_PASSPHRASE", rand.Text())
			t.Setenv("WINGMINT_PROFILE", "mintwood")
			t.Setenv("WINGMINT_BASE_URL", "")
			t.Setenv("WINGMINT_TOKEN", "")

			key := func() string { return "wm_sk_live_" + rand.Text() }
			stored, flag, env, replacement := key(), key(), key(), key()
			var aHits, bHits atomic.Int32
			var expectB atomic.Value
			expectB.Store("")
			serve := func(hits *atomic.Int32, expected func() string) string {
				s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					hits.Add(1)
					if r.Header.Get("Authorization") != "Bearer "+expected() {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					_ = json.NewEncoder(w).Encode(api.Club{Slug: "mintwood"})
				}))
				t.Cleanup(s.Close)
				return s.URL
			}
			a := serve(&aHits, func() string { return stored })
			b := serve(&bHits, func() string { return expectB.Load().(string) })

			run := func(want, hitsA, hitsB int, stdin string, args ...string) {
				t.Helper()
				var out bytes.Buffer
				beforeA, beforeB := aHits.Load(), bHits.Load()
				code := Execute(args, BuildInfo{}, strings.NewReader(stdin), &out, &out)
				gotA, gotB := int(aHits.Load()-beforeA), int(bHits.Load()-beforeB)
				if code != want || gotA != hitsA || gotB != hitsB {
					t.Errorf("exit=%d requests A=%d B=%d, want %d/%d/%d", code, gotA, gotB, want, hitsA, hitsB)
				}
				for _, token := range []string{stored, flag, env, replacement} {
					if strings.Contains(out.String(), token) {
						t.Fatal("command exposed a key")
					}
				}
			}
			login := []string{"auth", "login", "--token-stdin", "--base-url"}
			run(0, 1, 0, stored, append(login, a+"/api/v1/")...)
			run(0, 1, 0, "", "club", "show")
			run(4, 0, 0, "", "--base-url", b, "club", "show")
			run(4, 0, 0, "", "--base-url="+b, "club", "show")
			run(4, 0, 0, "", "club", "show", "--base-url", b)
			t.Setenv("WINGMINT_BASE_URL", b)
			run(4, 0, 0, "", "club", "show")
			t.Setenv("WINGMINT_BASE_URL", "")

			metadata, err := os.ReadFile(filepath.Join(dir, "config.json"))
			if err != nil || bytes.Contains(metadata, []byte(stored)) {
				t.Fatal("profile metadata missing or contains key")
			}
			pointAtB := func() {
				t.Helper()
				cfg := &config.Config{Profiles: map[string]config.Profile{"mintwood": {BaseURL: b}}}
				if err := config.Save(cfg); err != nil {
					t.Fatal(err)
				}
				run(4, 0, 0, "", "club", "show")
			}

			alt := t.TempDir()
			if backend == "file" {
				if err := os.CopyFS(filepath.Join(alt, "tokens"), os.DirFS(filepath.Join(dir, "tokens"))); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("WINGMINT_CONFIG_DIR", alt)
			pointAtB()
			run(0, 1, 0, "", "club", "show", "--base-url", a)
			t.Setenv("WINGMINT_CONFIG_DIR", dir)
			pointAtB()
			t.Setenv("WINGMINT_TOKEN", env)
			expectB.Store(flag)
			run(0, 0, 1, "", "club", "show", "--access-token", flag)
			expectB.Store(env)
			run(0, 0, 1, "", "club", "show")
			t.Setenv("WINGMINT_TOKEN", "")
			if err := os.WriteFile(filepath.Join(dir, "config.json"), metadata, 0o600); err != nil {
				t.Fatal(err)
			}
			run(0, 1, 0, "", "club", "show")

			expectB.Store(replacement)
			run(errfmt.ExitAuth, 0, 1, key(), append(login, b)...)
			run(0, 1, 0, "", "club", "show")
			run(0, 0, 1, replacement, append(login, b, "--dry-run")...)
			run(0, 1, 0, "", "club", "show")
			if backend == "keychain" {
				// A nonempty directory makes fallback removal fail even as root.
				blocker := filepath.Join(dir, "tokens", "mintwood.enc", "block")
				if err := os.MkdirAll(blocker, 0o700); err != nil {
					t.Fatal(err)
				}
				run(errfmt.ExitConfig, 0, 1, replacement, append(login, b)...)
				run(0, 1, 0, "", "club", "show")
				if err := os.Remove(blocker); err != nil {
					t.Fatal(err)
				}
			}
			run(0, 0, 1, replacement, append(login, b)...)
			run(0, 0, 1, "", "club", "show")
			run(4, 0, 0, "", "club", "show", "--base-url", a)
			run(0, 0, 0, "", "auth", "logout")
			run(4, 0, 0, "", "club", "show", "--base-url", b)
		})
	}
}

func TestLoginRedirectOrigin(t *testing.T) {
	t.Setenv("WINGMINT_CONFIG_DIR", t.TempDir())
	t.Setenv("WINGMINT_KEYRING_BACKEND", "file")
	t.Setenv("WINGMINT_KEYRING_PASSPHRASE", rand.Text())
	t.Setenv("WINGMINT_PROFILE", "mintwood")
	t.Setenv("WINGMINT_TOKEN", "")
	token := "wm_pk_live_" + rand.Text()
	var foreign, verified atomic.Int32
	b := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { foreign.Add(1) }))
	defer b.Close()
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/other/api/v1/club":
			http.Redirect(w, r, b.URL, http.StatusFound)
		case "/api/v1/club":
			http.Redirect(w, r, "/verified", http.StatusFound)
		case "/verified":
			if r.Header.Get("Authorization") == "Bearer "+token {
				verified.Add(1)
			}
			_ = json.NewEncoder(w).Encode(api.Club{Slug: "mintwood"})
		}
	}))
	defer a.Close()
	var output bytes.Buffer
	login := func(base string) int {
		return Execute([]string{"auth", "login", "--token-stdin", "--base-url", base},
			BuildInfo{}, strings.NewReader(token), &output, &output)
	}
	if code := login(a.URL + "/other"); code != errfmt.ExitConfig || foreign.Load() != 0 {
		t.Errorf("cross-origin login exit=%d foreign requests=%d", code, foreign.Load())
	}
	if code := login(a.URL); code != 0 || verified.Load() != 1 {
		t.Errorf("same-origin login exit=%d verified=%d", code, verified.Load())
	}
}

func TestLoginCannotSaveProfile(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	t.Setenv("WINGMINT_CONFIG_DIR", dir)
	t.Setenv("WINGMINT_KEYRING_BACKEND", "keychain")
	t.Setenv("WINGMINT_PROFILE", "mintwood")
	t.Setenv("WINGMINT_TOKEN", "")
	old := "wm_pk_live_" + rand.Text()
	const original = "https://example.test"
	if _, err := auth.StoreToken("mintwood", old, original); err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Make the config rename fail after the CLI has loaded the profile.
		if err := os.Mkdir(filepath.Join(dir, "config.json"), 0o700); err != nil {
			t.Error(err)
		}
		_ = json.NewEncoder(w).Encode(api.Club{Slug: "mintwood"})
	}))
	defer s.Close()
	code := Execute([]string{"auth", "login", "--token-stdin", "--base-url", s.URL}, BuildInfo{},
		strings.NewReader("wm_pk_live_"+rand.Text()), io.Discard, io.Discard)
	got, err := auth.ResolveToken("mintwood", "", original)
	if code != errfmt.ExitConfig || err != nil || got.Token != old {
		t.Errorf("failed login exit=%d, original key intact=%t", code, got.Token == old)
	}
}
