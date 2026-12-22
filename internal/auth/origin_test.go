package auth

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/voska/wingmint/internal/errfmt"
)

func TestLegacyCredentialMigration(t *testing.T) {
	const target = "https://example.test"
	for _, backend := range []string{"file", "keychain"} {
		t.Run(backend, func(t *testing.T) {
			keyring.MockInit()
			t.Setenv("WINGMINT_CONFIG_DIR", t.TempDir())
			t.Setenv(envToken, "")
			t.Setenv(envPassphrase, rand.Text())
			t.Setenv(envBackend, backend)
			legacy := "wm_pk_live_" + rand.Text()
			if err := saveEncryptedFile("demo", legacy); err != nil {
				t.Fatal(err)
			}
			if backend == "keychain" {
				if err := keyring.Set(keyringService, profileKey("demo"), legacy); err != nil {
					t.Fatal(err)
				}
			}
			got, err := ResolveToken("demo", "", target)
			var problem *errfmt.Error
			if got.Token != "" || !errors.As(err, &problem) || problem.Code != 4 ||
				!strings.Contains(problem.Hint, "auth login") || strings.Contains(problem.Error()+problem.Hint, legacy) {
				t.Fatal("legacy key must require a new login without revealing the key")
			}
			fresh := "wm_pk_live_" + rand.Text()
			if _, err := StoreToken("demo", fresh, target); err != nil {
				t.Fatal(err)
			}
			got, err = ResolveToken("demo", "", "https://EXAMPLE.test:443/api/v1")
			if err != nil || got.Token != fresh {
				t.Fatal("could not use replacement at equivalent origin")
			}
			raw, err := loadEncryptedFile("demo")
			if backend == "keychain" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatal("superseded legacy file still present")
				}
				raw, err = keyring.Get(keyringService, profileKey("demo"))
			}
			if err != nil || strings.Contains(raw, legacy) || !strings.Contains(strings.TrimSpace(raw), "\n") {
				t.Fatal("replacement must remove the old key and be invalid as an HTTP header")
			}
			if err := DeleteToken("demo"); err != nil {
				t.Fatal(err)
			}
			if _, err := ResolveToken("demo", "", target); errfmt.ExitCode(err) != 4 {
				t.Fatal("logout did not clear the profile")
			}
		})
	}
}

func TestInvalidBindingStopsResolution(t *testing.T) {
	keyring.MockInit()
	t.Setenv("WINGMINT_CONFIG_DIR", t.TempDir())
	t.Setenv(envToken, "")
	t.Setenv(envPassphrase, rand.Text())
	t.Setenv(envBackend, "file")
	const target = "https://example.test"
	token := "wm_sk_live_" + rand.Text()
	if _, err := StoreToken("demo", token, target); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envBackend, "")
	for _, record := range []string{"", token, "v1\n\n" + token, "v1\nbad\n" + token, "v1\nhttps://other.test:443\n" + token, "v2\nhttps://example.test:443\n" + token} {
		if err := keyring.Set(keyringService, profileKey("demo"), record); err != nil {
			t.Fatal(err)
		}
		got, err := ResolveToken("demo", "", target)
		if errfmt.ExitCode(err) != 4 || got.Token != "" || strings.Contains(err.Error(), token) {
			t.Fatal("invalid keychain binding must stop before file fallback")
		}
	}
	t.Setenv(envBackend, "file")
	t.Setenv(envPassphrase, rand.Text())
	if _, err := ResolveToken("demo", "", target); errfmt.ExitCode(err) != 10 {
		t.Fatal("decryption failure must remain a config error")
	}
}

func TestStorageErrors(t *testing.T) {
	t.Setenv("WINGMINT_CONFIG_DIR", t.TempDir())
	t.Setenv(envToken, "")
	t.Setenv(envPassphrase, "")
	t.Setenv(envBackend, "")
	keyring.MockInitWithError(errors.New("unavailable"))
	t.Cleanup(keyring.MockInit)
	const target = "https://example.test"
	_, err := ResolveToken("demo", "", target)
	if errfmt.ExitCode(err) != 10 {
		t.Fatal("keychain read error masked as missing credentials")
	}
	var problem *errfmt.Error
	if !errors.As(err, &problem) || problem.Hint != "unlock the OS keychain and retry, or set WINGMINT_KEYRING_BACKEND=file on a host without one" {
		t.Fatal("keychain read error missing recovery hint")
	}
	token := "wm_sk_live_" + rand.Text()
	if backend, err := StoreToken("demo", token, target); backend != "encrypted-file" || err != nil {
		t.Fatal("unavailable keychain should use file storage")
	}
	if got, err := ResolveToken("demo", "", target); err != nil || got.Token != token {
		t.Fatal("could not use file fallback")
	}
	t.Setenv(envBackend, "file")
	dir, err := tokensDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, ".keyring-seed")); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveToken("demo", "", target); errfmt.ExitCode(err) != 10 {
		t.Fatal("missing seed masked as missing credentials")
	}
}
