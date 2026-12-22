package auth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreResolveDeleteEncryptedFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WINGMINT_CONFIG_DIR", dir)
	t.Setenv("WINGMINT_KEYRING_BACKEND", "file")
	t.Setenv("WINGMINT_KEYRING_PASSPHRASE", "unit-test-secret")
	t.Setenv("WINGMINT_TOKEN", "")

	tok := "wm_sk_live_0123456789abcdef1234"
	backend, err := StoreToken("mintwood", tok, "https://example.test")
	if err != nil {
		t.Fatalf("StoreToken: %v", err)
	}
	if backend != "encrypted-file" {
		t.Fatalf("backend = %q, want encrypted-file", backend)
	}

	// Ensure plaintext secret is not stored on disk.
	raw, err := os.ReadFile(filepath.Join(dir, "tokens", "mintwood.enc"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(raw), tok) {
		t.Fatalf("token was stored in plaintext!")
	}

	got, err := ResolveToken("mintwood", "", "https://example.test")
	if err != nil {
		t.Fatalf("ResolveToken: %v", err)
	}
	if got.Token != tok || got.Source != "encrypted-file" {
		t.Fatal("unexpected stored token or source")
	}

	// Env overrides stored token.
	t.Setenv("WINGMINT_TOKEN", "wm_pk_live_envtoken1234567890")
	got, err = ResolveToken("mintwood", "", "https://example.test")
	if err != nil || got.Source != "env:WINGMINT_TOKEN" {
		t.Fatal("unexpected env override")
	}

	// Flag overrides env.
	got, err = ResolveToken("mintwood", "wm_pk_live_flagtoken123456789", "https://example.test")
	if err != nil || got.Source != "flag" {
		t.Fatal("unexpected flag override")
	}

	// Wrong passphrase surfaces ExitConfig (not masked as ExitAuth).
	t.Setenv("WINGMINT_TOKEN", "")
	t.Setenv("WINGMINT_KEYRING_PASSPHRASE", "wrong-pass")
	if _, err := ResolveToken("mintwood", "", "https://example.test"); err == nil || !strings.Contains(err.Error(), "decrypt") {
		t.Fatalf("expected decrypt error on wrong passphrase, got %v", err)
	}
	t.Setenv("WINGMINT_KEYRING_PASSPHRASE", "unit-test-secret")

	// Delete removes stored token.
	t.Setenv("WINGMINT_TOKEN", "")
	if err := DeleteToken("mintwood"); err != nil {
		t.Fatalf("DeleteToken: %v", err)
	}
	if _, err := ResolveToken("mintwood", "", "https://example.test"); err == nil {
		t.Fatalf("expected error after DeleteToken")
	}
}

func TestValidateTokenFormat(t *testing.T) {
	if err := ValidateTokenFormat("wm_pk_live_0123456789abcdef"); err != nil {
		t.Fatalf("valid pk rejected: %v", err)
	}
	if err := ValidateTokenFormat("wm_sk_live_0123456789abcdef"); err != nil {
		t.Fatalf("valid sk rejected: %v", err)
	}
	for _, bad := range []string{"", "wm_pk_live_short", "other_live_1234567890123456", "wm_pk_test_1234567890123456"} {
		if err := ValidateTokenFormat(bad); err == nil {
			t.Fatalf("bad token %q accepted", bad)
		}
	}
}
