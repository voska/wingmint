package config

import (
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/voska/wingmint/internal/errfmt"
)

const (
	// DefaultBaseURL is the production Wingmint origin.
	DefaultBaseURL = "https://www.wingmint.com"
	// DefaultProfileName is used when no profile name is supplied.
	DefaultProfileName = "default"
)

var validProfileRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

// Profile stores non-secret metadata for a club connection.
// Tokens are NEVER persisted in config.json.
type Profile struct {
	BaseURL  string `json:"base_url"`
	ClubSlug string `json:"club_slug,omitempty"`
	ClubName string `json:"club_name,omitempty"`
	Timezone string `json:"timezone,omitempty"`
	KeyType  string `json:"key_type,omitempty"`
	Role     string `json:"role,omitempty"`
	Scope    string `json:"scope,omitempty"`
}

// Config is the root local CLI configuration file.
type Config struct {
	DefaultProfile string             `json:"default_profile,omitempty"`
	Profiles       map[string]Profile `json:"profiles,omitempty"`
}

// Dir returns the wingmint config directory (honoring WINGMINT_CONFIG_DIR).
func Dir() (string, error) {
	if d := strings.TrimSpace(os.Getenv("WINGMINT_CONFIG_DIR")); d != "" {
		return filepath.Clean(d), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", errfmt.Wrap(errfmt.ExitConfig, "cannot locate user config directory", err)
	}
	return filepath.Join(base, "wingmint"), nil
}

// Path returns the path to config.json.
func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// ValidateProfileName rejects unsafe or empty profile names.
func ValidateProfileName(name string) error {
	if !validProfileRe.MatchString(name) {
		return errfmt.Usage("profile name must match ^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$")
	}
	return nil
}

// NormalizeBaseURL validates and normalizes an API base URL.
// Cleartext http:// is permitted only for loopback hosts (local development/testing).
func NormalizeBaseURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return DefaultBaseURL, nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", errfmt.Usage("invalid --base-url: expected https://... (or http://localhost for local dev)")
	}
	if _, err := URLOrigin(u); err != nil {
		return "", err
	}
	// Strip a trailing /api/v1 if the user pasted the API root instead of the origin.
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/api/v1")
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/"), nil
}

// Origin returns the scheme, canonical host and effective port. An empty
// result is invalid, including an absent URL (never infer a binding).
func Origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	origin, _ := URLOrigin(u)
	return origin
}

// URLOrigin validates a parsed target, including redirect locations.
func URLOrigin(u *url.URL) (string, error) {
	if u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errfmt.Usage("invalid --base-url: expected https://... (or http://localhost for local dev)")
	}
	if u.User != nil {
		return "", errfmt.Usage("invalid --base-url: userinfo credentials in URL are not allowed")
	}
	if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
		return "", errfmt.Usage("insecure http:// --base-url is only allowed for loopback hosts (localhost, 127.0.0.1, ::1); use https://")
	}
	host := u.Hostname()
	port := "443"
	if u.Scheme == "http" {
		port = "80"
	}
	if u.Port() != "" {
		n, err := strconv.ParseUint(u.Port(), 10, 16)
		if err != nil || n == 0 {
			return "", errfmt.Usage("use a port from 1 to 65535 in --base-url")
		}
		port = strconv.Itoa(int(n))
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		host = ip.String()
	} else {
		if strings.ContainsAny(host, "[]:%") || strings.HasPrefix(u.Host, "[") {
			return "", errfmt.Usage("check the host name in --base-url")
		}
		// Avoid Unicode case folding across distinct internationalized names.
		if strings.IndexFunc(host, func(r rune) bool { return r > 127 }) < 0 {
			host = strings.ToLower(host)
		}
	}
	return u.Scheme + "://" + net.JoinHostPort(host, port), nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Load reads config.json, returning an empty Config if it does not exist yet.
func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p) //nolint:gosec // Path is derived from user config dir.
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Config{Profiles: map[string]Profile{}}, nil
		}
		return nil, errfmt.Wrap(errfmt.ExitConfig, "cannot read config file", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, errfmt.Wrap(errfmt.ExitConfig, "invalid config.json", err)
	}
	if cfg.Profiles == nil {
		cfg.Profiles = map[string]Profile{}
	}
	return &cfg, nil
}

// Save writes config.json atomically via a unique 0600 temp file.
func Save(cfg *Config) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot create config directory", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // Directory requires owner execute bit (0o700).
		return errfmt.Wrap(errfmt.ExitConfig, "cannot secure config directory permissions", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot serialize config", err)
	}
	data = append(data, '\n')
	dest := filepath.Join(dir, "config.json")
	return writeFileAtomic(dir, dest, data)
}

func writeFileAtomic(dir, dest string, data []byte) error {
	f, err := os.CreateTemp(dir, ".wingmint-cfg-*.tmp")
	if err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot create temp config file", err)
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
		return errfmt.Wrap(errfmt.ExitConfig, "cannot set config permissions", err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return errfmt.Wrap(errfmt.ExitConfig, "cannot write temp config file", err)
	}
	if err := f.Close(); err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot close temp config file", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "cannot replace config file", err)
	}
	cleanup = false
	return nil
}

// ResolveProfile selects the active profile name using flag > env > config default > "default".
func (c *Config) ResolveProfile(flagValue string) (string, error) {
	name := strings.TrimSpace(flagValue)
	if name == "" {
		name = strings.TrimSpace(os.Getenv("WINGMINT_PROFILE"))
	}
	if name == "" && c != nil {
		name = strings.TrimSpace(c.DefaultProfile)
	}
	if name == "" {
		name = DefaultProfileName
	}
	if err := ValidateProfileName(name); err != nil {
		return "", err
	}
	return name, nil
}

// ProfileNames returns configured profile names sorted alphabetically.
func (c *Config) ProfileNames() []string {
	if c == nil || len(c.Profiles) == 0 {
		return nil
	}
	names := make([]string, 0, len(c.Profiles))
	for k := range c.Profiles {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}
