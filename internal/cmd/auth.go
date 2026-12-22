package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/voska/wingmint/internal/api"
	"github.com/voska/wingmint/internal/auth"
	"github.com/voska/wingmint/internal/config"
	"github.com/voska/wingmint/internal/errfmt"
)

// AuthCmd manages Wingmint API keys and club profiles.
type AuthCmd struct {
	Login  AuthLoginCmd  `cmd:"" help:"Verify and store a Wingmint API key (wm_pk_live_... or wm_sk_live_...)."`
	Status AuthStatusCmd `cmd:"" help:"Verify current credentials against GET /api/v1/club."`
	Logout AuthLogoutCmd `cmd:"" help:"Delete stored credentials for a profile."`
	List   AuthListCmd   `cmd:"" help:"List configured club profiles."`
}

// AuthLoginCmd authenticates a club profile and stores the key in keychain/encrypted file.
type AuthLoginCmd struct {
	TokenStdin bool `name:"token-stdin" help:"Read API key from stdin (recommended for scripts/agents)."`
	NoDefault  bool `name:"no-default" help:"Do not set this profile as the default profile."`
}

func (c *AuthLoginCmd) Run(g *Globals) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	baseURL, err := config.NormalizeBaseURL(g.BaseURLFlag)
	if err != nil {
		return err
	}

	token := strings.TrimSpace(g.TokenFlag)
	if token == "" && c.TokenStdin {
		b, rerr := io.ReadAll(io.LimitReader(g.Stdin, 4096))
		if rerr != nil {
			return errfmt.Wrap(errfmt.ExitUsage, "failed to read token from stdin", rerr)
		}
		token = strings.TrimSpace(string(b))
	}
	if token == "" {
		token = strings.TrimSpace(os.Getenv("WINGMINT_TOKEN"))
	}
	if token == "" {
		if g.NoInput {
			return errfmt.Usage("API key required in non-interactive mode").
				WithHint("pass --token-stdin, --access-token, or set WINGMINT_TOKEN")
		}
		var rerr error
		token, rerr = readSecretLine(g.Stdin, g.Out.Stderr, "Wingmint API key (wm_pk_live_... or wm_sk_live_...): ")
		if rerr != nil {
			return errfmt.Wrap(errfmt.ExitUsage, "failed reading API key", rerr)
		}
	}
	if err := auth.ValidateTokenFormat(token); err != nil {
		return err
	}

	client := api.NewClient(baseURL, token, g.Version, g.Verbose, g.Out.Stderr)
	club, err := client.GetClub(g.Ctx)
	if err != nil {
		return err
	}

	profileName := strings.TrimSpace(g.ProfileFlag)
	if profileName == "" {
		if club.Slug != "" {
			profileName = club.Slug
		} else {
			profileName = config.DefaultProfileName
		}
	}
	if err := config.ValidateProfileName(profileName); err != nil {
		return err
	}

	if g.DryRun {
		g.Out.Hint("dry-run: verified token for %s (%s); nothing stored", club.Name, profileName)
		return g.Out.Write(map[string]any{
			"dry_run":    true,
			"profile":    profileName,
			"base_url":   baseURL,
			"token_hint": auth.MaskToken(token),
			"club":       club,
		}, "dry_run", "profile", "club.slug", "club.name", "club.auth.key_type", "club.auth.role", "club.auth.scope")
	}

	// Save routing metadata first so a config write failure can't replace
	// a working key. Restore the previous routes if storage fails.
	previous := *cfg
	previous.Profiles = maps.Clone(cfg.Profiles)
	cfg.Profiles[profileName] = config.Profile{
		BaseURL:  baseURL,
		ClubSlug: club.Slug,
		ClubName: club.Name,
		Timezone: club.Timezone,
		KeyType:  club.Auth.KeyType,
		Role:     club.Auth.Role,
		Scope:    club.Auth.Scope,
	}
	if !c.NoDefault || cfg.DefaultProfile == "" {
		cfg.DefaultProfile = profileName
	}
	if err := config.Save(cfg); err != nil {
		return err
	}

	backend, err := auth.StoreToken(profileName, token, baseURL)
	if err != nil {
		return errors.Join(err, config.Save(&previous))
	}

	g.Out.Success("authenticated %s (%s) as %s/%s [%s] (stored in %s)", club.Name, profileName, club.Auth.KeyType, club.Auth.Role, club.Auth.Scope, backend)
	return g.Out.Write(map[string]any{
		"profile":    profileName,
		"default":    cfg.DefaultProfile == profileName,
		"base_url":   baseURL,
		"store":      backend,
		"token_hint": auth.MaskToken(token),
		"club":       club,
	}, "profile", "club.slug", "club.name", "club.auth.key_type", "club.auth.role", "club.auth.scope", "store")
}

func readSecretLine(r io.Reader, promptOut io.Writer, prompt string) (string, error) {
	_, _ = fmt.Fprint(promptOut, prompt)
	if f, ok := r.(*os.File); ok && term.IsTerminal(int(f.Fd())) { //nolint:gosec // File descriptor fits in int.
		b, err := term.ReadPassword(int(f.Fd())) //nolint:gosec // File descriptor fits in int.
		_, _ = fmt.Fprintln(promptOut)
		if err != nil {
			return "", fmt.Errorf("read password from tty: %w", err)
		}
		return strings.TrimSpace(string(b)), nil
	}
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && line == "" {
		return "", fmt.Errorf("read line: %w", err)
	}
	return strings.TrimSpace(line), nil
}

// AuthStatusCmd verifies current auth live against GET /api/v1/club.
type AuthStatusCmd struct{}

func (c *AuthStatusCmd) Run(g *Globals) error {
	client, profileName, prof, source, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	club, err := client.GetClub(g.Ctx)
	if err != nil {
		return err
	}
	return g.Out.Write(map[string]any{
		"authenticated": true,
		"profile":       profileName,
		"source":        source,
		"base_url":      prof.BaseURL,
		"club_id":       club.ID,
		"club_slug":     club.Slug,
		"club_name":     club.Name,
		"timezone":      club.Timezone,
		"home_airport":  club.HomeAirport,
		"key_type":      club.Auth.KeyType,
		"role":          club.Auth.Role,
		"scope":         club.Auth.Scope,
		"member_id":     club.Auth.MemberID,
	}, "profile", "club_slug", "club_name", "timezone", "key_type", "role", "scope", "source")
}

// AuthLogoutCmd removes stored credentials and profile entry.
type AuthLogoutCmd struct{}

func (c *AuthLogoutCmd) Run(g *Globals) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	profileName, err := cfg.ResolveProfile(g.ProfileFlag)
	if err != nil {
		return err
	}
	if g.DryRun {
		g.Out.Hint("dry-run: would remove stored credentials for profile %s", profileName)
		return g.Out.Write(map[string]any{
			"dry_run": true,
			"action":  "logout",
			"profile": profileName,
		}, "dry_run", "action", "profile")
	}
	if err := auth.DeleteToken(profileName); err != nil {
		return err
	}
	delete(cfg.Profiles, profileName)
	if cfg.DefaultProfile == profileName {
		names := cfg.ProfileNames()
		if len(names) > 0 {
			cfg.DefaultProfile = names[0]
		} else {
			cfg.DefaultProfile = ""
		}
	}
	if err := config.Save(cfg); err != nil {
		return err
	}
	g.Out.Success("removed stored credentials for profile %s", profileName)
	return g.Out.Write(map[string]any{
		"logged_out": true,
		"profile":    profileName,
	}, "profile", "logged_out")
}

// AuthListCmd lists configured non-secret club profiles.
type AuthListCmd struct{}

func (c *AuthListCmd) Run(g *Globals) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	names := cfg.ProfileNames()
	rows := make([]map[string]any, 0, len(names))
	for _, name := range names {
		p := cfg.Profiles[name]
		rows = append(rows, map[string]any{
			"profile":   name,
			"default":   name == cfg.DefaultProfile,
			"club_slug": p.ClubSlug,
			"club_name": p.ClubName,
			"timezone":  p.Timezone,
			"key_type":  p.KeyType,
			"role":      p.Role,
			"scope":     p.Scope,
			"base_url":  p.BaseURL,
		})
	}
	if err := g.Out.Write(rows, "profile", "default", "club_slug", "club_name", "key_type", "role", "scope", "base_url"); err != nil {
		return err
	}
	if len(rows) == 0 {
		return errfmt.Empty()
	}
	return nil
}
