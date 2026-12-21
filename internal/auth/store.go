package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zalando/go-keyring"

	"github.com/voska/wingmint/internal/config"
	"github.com/voska/wingmint/internal/errfmt"
)

const (
	keyringService = "wingmint-cli"
	envToken       = "WINGMINT_TOKEN" //nolint:gosec // Environment variable name, not a secret.
	envBackend     = "WINGMINT_KEYRING_BACKEND"
	envPassphrase  = "WINGMINT_KEYRING_PASSPHRASE" //nolint:gosec // Environment variable name, not a secret.
	saltLen        = 16
	pbkdf2Iter     = 200_000
	fileFormatV2   = "v2:"
)

// Wingmint API key format per docs/api/canonical-practices.md §13.
var apiKeyRe = regexp.MustCompile(`^wm_(pk|sk)_live_[A-Za-z0-9]{16,}$`)

// ResolvedToken pairs a resolved bearer token with its source label (never the secret itself).
type ResolvedToken struct {
	Token  string
	Source string
}

// ValidateTokenFormat checks the Wingmint API key prefix and body syntax.
func ValidateTokenFormat(token string) error {
	trimmed := strings.TrimSpace(token)
	if !apiKeyRe.MatchString(trimmed) {
		return errfmt.Usage("API key must start with wm_pk_live_ or wm_sk_live_ followed by at least 16 alphanumeric characters")
	}
	return nil
}

// MaskToken renders a safe prefix preview for display (never the full secret).
func MaskToken(token string) string {
	t := strings.TrimSpace(token)
	if len(t) <= 15 {
		return "wm_***"
	}
	return t[:15] + "…"
}

// ResolveToken resolves a bearer token with strict precedence:
// 1. --access-token flag
// 2. WINGMINT_TOKEN env var
// 3. OS keychain
// 4. Encrypted file keyring fallback
func ResolveToken(profile, flagToken string) (ResolvedToken, error) {
	if err := config.ValidateProfileName(profile); err != nil {
		return ResolvedToken{}, err
	}
	if t := strings.TrimSpace(flagToken); t != "" {
		return ResolvedToken{Token: t, Source: "flag"}, nil
	}
	if t := strings.TrimSpace(os.Getenv(envToken)); t != "" {
		return ResolvedToken{Token: t, Source: "env:" + envToken}, nil
	}
	if !forceFileBackend() {
		if t, err := keyring.Get(keyringService, profileKey(profile)); err == nil && strings.TrimSpace(t) != "" {
			return ResolvedToken{Token: strings.TrimSpace(t), Source: "keychain"}, nil
		}
	}
	t, err := loadEncryptedFile(profile)
	if err == nil && strings.TrimSpace(t) != "" {
		return ResolvedToken{Token: strings.TrimSpace(t), Source: "encrypted-file"}, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		// Propagate decryption/corruption/config errors instead of masking them as unauthenticated.
		return ResolvedToken{}, err
	}
	return ResolvedToken{}, errfmt.Auth("not authenticated for profile " + profile).
		WithHint("run `wingmint auth login` or set WINGMINT_TOKEN")
}

// StoreToken saves a token to the OS keychain, falling back to an AES-256-GCM
// encrypted file under the config tokens directory when the keychain is unavailable
// or WINGMINT_KEYRING_BACKEND=file is set.
func StoreToken(profile, token string) (string, error) {
	if err := config.ValidateProfileName(profile); err != nil {
		return "", err
	}
	trimmed := strings.TrimSpace(token)
	if err := ValidateTokenFormat(trimmed); err != nil {
		return "", err
	}
	if !forceFileBackend() {
		if err := keyring.Set(keyringService, profileKey(profile), trimmed); err == nil {
			_, _ = deleteEncryptedFile(profile)
			return "keychain", nil
		}
	}
	if err := saveEncryptedFile(profile, trimmed); err != nil {
		return "", err
	}
	return "encrypted-file", nil
}

// DeleteToken removes a stored token from both OS keychain and encrypted file fallback.
// On headless hosts where the OS keychain is unavailable, removing the encrypted file succeeds cleanly.
func DeleteToken(profile string) error {
	if err := config.ValidateProfileName(profile); err != nil {
		return err
	}
	if _, err := deleteEncryptedFile(profile); err != nil {
		return err
	}
	if !forceFileBackend() {
		// Best-effort cleanup in OS keychain (ignore not-found or unavailable daemon on headless hosts).
		_ = keyring.Delete(keyringService, profileKey(profile))
	}
	return nil
}

func forceFileBackend() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(envBackend)), "file")
}

func profileKey(profile string) string {
	return "profile:" + profile
}

func tokensDir() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tokens"), nil
}

func tokenFilePath(profile string) (string, error) {
	dir, err := tokensDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, profile+".enc"), nil
}

func localKeySeed(dir string, createIfMissing bool) ([]byte, error) {
	if pass := os.Getenv(envPassphrase); pass != "" {
		return []byte(pass), nil
	}
	keyPath := filepath.Join(dir, ".keyring-seed")
	raw, err := os.ReadFile(keyPath) //nolint:gosec // Local seed under user config dir with 0600 perms.
	if err == nil && len(raw) >= 32 {
		return raw, nil
	}
	if !createIfMissing {
		if err != nil {
			return nil, errfmt.Wrap(errfmt.ExitConfig, "cannot read encrypted token key seed", err)
		}
		return nil, errfmt.Config("corrupt encrypted token key seed")
	}
	seed := make([]byte, 32)
	if _, rerr := io.ReadFull(rand.Reader, seed); rerr != nil {
		return nil, errfmt.Wrap(errfmt.ExitConfig, "cannot generate local key seed", rerr)
	}
	if err := writeAtomic0600(dir, keyPath, seed); err != nil {
		return nil, err
	}
	return seed, nil
}

func deriveKeyPBKDF2(seed, salt []byte) ([]byte, error) {
	k, err := pbkdf2.Key(sha256.New, string(seed), salt, pbkdf2Iter, 32)
	if err != nil {
		return nil, errfmt.Wrap(errfmt.ExitConfig, "cannot derive encryption key", err)
	}
	return k, nil
}

func saveEncryptedFile(profile, token string) error {
	dir, err := tokensDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot create tokens directory", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // Directory requires owner execute bit (0o700).
		return errfmt.Wrap(errfmt.ExitConfig, "cannot secure tokens directory permissions", err)
	}
	seed, err := localKeySeed(dir, true)
	if err != nil {
		return err
	}
	salt := make([]byte, saltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot generate salt", err)
	}
	key, err := deriveKeyPBKDF2(seed, salt)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot initialize cipher", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot initialize AEAD", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot generate nonce", err)
	}
	ciphertext := gcm.Seal(nil, nonce, []byte(token), []byte(profile))
	payload := make([]byte, 0, len(salt)+len(nonce)+len(ciphertext))
	payload = append(payload, salt...)
	payload = append(payload, nonce...)
	payload = append(payload, ciphertext...)
	encoded := fileFormatV2 + base64.StdEncoding.EncodeToString(payload) + "\n"

	path, err := tokenFilePath(profile)
	if err != nil {
		return err
	}
	return writeAtomic0600(dir, path, []byte(encoded))
}

func loadEncryptedFile(profile string) (string, error) {
	dir, err := tokensDir()
	if err != nil {
		return "", err
	}
	path, err := tokenFilePath(profile)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(path) //nolint:gosec // Path is derived from validated profile name under config dir.
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", os.ErrNotExist
		}
		return "", errfmt.Wrap(errfmt.ExitConfig, "cannot read encrypted token file", err)
	}
	text := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(text, fileFormatV2) {
		return "", errfmt.Config("unsupported or corrupt encrypted token file format")
	}
	payload, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(text, fileFormatV2))
	if err != nil {
		return "", errfmt.Wrap(errfmt.ExitConfig, "corrupt encrypted token file", err)
	}
	seed, err := localKeySeed(dir, false)
	if err != nil {
		return "", err
	}
	if len(payload) < saltLen+12 {
		return "", errfmt.Config("corrupt encrypted token payload")
	}
	salt := payload[:saltLen]
	key, err := deriveKeyPBKDF2(seed, salt)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", errfmt.Wrap(errfmt.ExitConfig, "cannot initialize cipher", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", errfmt.Wrap(errfmt.ExitConfig, "cannot initialize AEAD", err)
	}
	ns := gcm.NonceSize()
	if len(payload) < saltLen+ns {
		return "", errfmt.Config("corrupt encrypted token payload")
	}
	nonce := payload[saltLen : saltLen+ns]
	ciphertext := payload[saltLen+ns:]
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte(profile))
	if err != nil {
		return "", errfmt.Wrap(errfmt.ExitConfig, "cannot decrypt stored token (check WINGMINT_KEYRING_PASSPHRASE)", err)
	}
	return string(plain), nil
}

func deleteEncryptedFile(profile string) (bool, error) {
	path, err := tokenFilePath(profile)
	if err != nil {
		return false, err
	}
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, errfmt.Wrap(errfmt.ExitConfig, "cannot remove encrypted token file", err)
	}
	return true, nil
}

func writeAtomic0600(dir, dest string, data []byte) error {
	f, err := os.CreateTemp(dir, ".wingmint-tok-*.tmp")
	if err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot create temp token file", err)
	}
	tmp := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return errfmt.Wrap(errfmt.ExitConfig, "cannot set token file permissions", err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return errfmt.Wrap(errfmt.ExitConfig, "cannot write temp token file", err)
	}
	if err := f.Close(); err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot close temp token file", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot persist encrypted token file", err)
	}
	cleanup = false
	return nil
}
