package cmd

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/alecthomas/kong"

	"github.com/voska/wingmint/internal/api"
	"github.com/voska/wingmint/internal/auth"
	"github.com/voska/wingmint/internal/config"
	"github.com/voska/wingmint/internal/errfmt"
	"github.com/voska/wingmint/internal/output"
)

// Globals carries resolved runtime state into every Kong command.
type Globals struct {
	Ctx         context.Context
	Out         output.Options
	Version     string
	Commit      string
	Date        string
	ProfileFlag string
	BaseURLFlag string
	TokenFlag   string
	DryRun      bool
	NoInput     bool
	Force       bool
	Verbose     bool
	Stdin       io.Reader
}

// CLI defines the top-level Kong command tree.
type CLI struct {
	// Output modes (per create-cli conventions + desire-path aliases).
	JSON        bool     `short:"j" aliases:"machine" help:"Output JSON to stdout."`
	Plain       bool     `short:"p" aliases:"tsv" help:"Output tab-separated values without color."`
	ResultsOnly bool     `name:"results-only" help:"Unwrap list envelope and emit only the data array."`
	Select      []string `name:"select" aliases:"fields" help:"Project output to comma-separated field paths."`
	Quiet       bool     `short:"q" help:"Suppress non-error hints and status lines on stderr."`
	NoColor     bool     `name:"no-color" help:"Disable terminal color output."`

	// Connection & auth.
	Profile     string `env:"WINGMINT_PROFILE" help:"Club profile name (default: active default profile)."`
	BaseURL     string `name:"base-url" env:"WINGMINT_BASE_URL" help:"Override Wingmint base URL (default: https://www.wingmint.com)."`
	AccessToken string `name:"access-token" help:"Explicit Bearer API key override (prefer keychain or WINGMINT_TOKEN)."`

	// Safety & automation.
	DryRun  bool `short:"n" name:"dry-run" aliases:"noop,preview" help:"Preview mutations without writing."`
	NoInput bool `name:"no-input" help:"Never prompt interactively; fail if confirmation or input is required."`
	Force   bool `name:"force" aliases:"yes,assume-yes" help:"Skip interactive confirmation on destructive operations."`
	Verbose bool `short:"v" help:"Log HTTP method/path/status to stderr (never logs tokens)."`

	// Noun-verb commands.
	Auth         AuthCmd         `cmd:"" help:"Manage Wingmint API key authentication and club profiles."`
	Club         ClubCmd         `cmd:"" help:"Inspect authenticated club metadata."`
	Aircraft     AircraftCmd     `cmd:"" help:"List and inspect club aircraft."`
	Members      MembersCmd      `cmd:"" help:"List and inspect club members."`
	Reservations ReservationsCmd `cmd:"" help:"List, preview, create, update, and cancel reservations."`
	Flights      FlightsCmd      `cmd:"" help:"List, log, and update flights."`
	Maintenance  MaintenanceCmd  `cmd:"" help:"Inspect recurring maintenance and manage squawks."`
	Schema       SchemaCmd       `cmd:"" help:"Dump CLI command tree or exit codes as JSON for agent introspection."`
	ExitCodes    ExitCodesCmd    `cmd:"" name:"exit-codes" help:"Show fixed semantic exit codes."`
	Version      VersionCmd      `cmd:"" help:"Show CLI version information."`
}

// BuildInfo carries ldflags metadata from main.
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

type kongExit int

// Execute parses args, runs the selected command, and returns a semantic exit code.
func Execute(args []string, info BuildInfo, stdin io.Reader, stdout, stderr io.Writer) (exitCode int) {
	var root CLI
	jsonRequested := hasJSONFlag(args, stdout)

	parser, err := kong.New(
		&root,
		kong.Name("wingmint"),
		kong.Description("Wingmint CLI for flying club admins, pilots, and AI agents."),
		kong.Writers(stdout, stderr),
		kong.Exit(func(code int) {
			panic(kongExit(code))
		}),
	)
	if err != nil {
		errfmt.WriteError(stderr, errfmt.Wrap(errfmt.ExitError, "failed to initialize CLI", err), jsonRequested)
		return errfmt.ExitError
	}

	var kctx *kong.Context
	var parseExited bool
	var parseExitCode int
	func() {
		defer func() {
			if r := recover(); r != nil {
				if ke, ok := r.(kongExit); ok {
					parseExited = true
					parseExitCode = int(ke)
					return
				}
				panic(r)
			}
		}()
		kctx, err = parser.Parse(args)
	}()
	if parseExited {
		if parseExitCode == 0 {
			return errfmt.ExitOK
		}
		return errfmt.ExitUsage
	}
	if err != nil {
		var parseErr *kong.ParseError
		if errors.As(err, &parseErr) {
			errfmt.WriteError(stderr, errfmt.Usage(parseErr.Error()), jsonRequested)
			return errfmt.ExitUsage
		}
		errfmt.WriteError(stderr, errfmt.Usage(err.Error()), jsonRequested)
		return errfmt.ExitUsage
	}

	outOpts := output.NewOptions(root.JSON, root.Plain, root.ResultsOnly, root.Quiet, root.NoColor, root.Select, stdout, stderr)

	noInput := root.NoInput || !isStdinTTY(stdin)
	g := &Globals{
		Ctx:         context.Background(),
		Out:         outOpts,
		Version:     info.Version,
		Commit:      info.Commit,
		Date:        info.Date,
		ProfileFlag: root.Profile,
		BaseURLFlag: root.BaseURL,
		TokenFlag:   root.AccessToken,
		DryRun:      root.DryRun,
		NoInput:     noInput,
		Force:       root.Force,
		Verbose:     root.Verbose,
		Stdin:       stdin,
	}

	if err := kctx.Run(g); err != nil {
		// ExitEmpty is an expected signal (e.g. list returned 0 rows); stdout already has [].
		if errfmt.ExitCode(err) == errfmt.ExitEmpty {
			if outOpts.Mode != output.ModeJSON {
				outOpts.Hint("no results")
			}
			return errfmt.ExitEmpty
		}
		errfmt.WriteError(stderr, err, outOpts.Mode == output.ModeJSON)
		return errfmt.ExitCode(err)
	}
	return errfmt.ExitOK
}

// ClientAndProfile resolves config, profile, base URL, and token into a ready API client.
func (g *Globals) ClientAndProfile() (*api.Client, string, config.Profile, string, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, "", config.Profile{}, "", err
	}
	profileName, err := cfg.ResolveProfile(g.ProfileFlag)
	if err != nil {
		return nil, "", config.Profile{}, "", err
	}
	prof := cfg.Profiles[profileName]
	rawBase := g.BaseURLFlag
	if rawBase == "" {
		rawBase = prof.BaseURL
	}
	baseURL, err := config.NormalizeBaseURL(rawBase)
	if err != nil {
		return nil, "", config.Profile{}, "", err
	}
	prof.BaseURL = baseURL

	tok, err := auth.ResolveToken(profileName, g.TokenFlag, baseURL)
	if err != nil {
		return nil, "", config.Profile{}, "", err
	}
	// A token from a flag or WINGMINT_TOKEN can belong to another club than the
	// profile, so its cached timezone doesn't apply.
	if tok.Source == "flag" || strings.HasPrefix(tok.Source, "env:") {
		prof.Timezone = ""
	}
	client := api.NewClient(baseURL, tok.Token, g.Version, g.Verbose, g.Out.Stderr)
	return client, profileName, prof, tok.Source, nil
}

// ClubTimezone returns the cached profile timezone or fetches /api/v1/club once.
func (g *Globals) ClubTimezone(c *api.Client, prof config.Profile) (string, error) {
	if strings.TrimSpace(prof.Timezone) != "" {
		return prof.Timezone, nil
	}
	club, err := c.GetClub(g.Ctx)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(club.Timezone) == "" {
		return "UTC", nil
	}
	return club.Timezone, nil
}

// RequireConfirmation enforces safe unattended destructive operations.
func (g *Globals) RequireConfirmation(action string) error {
	if g.Force {
		return nil
	}
	if g.NoInput {
		return errfmt.Usage(action + " requires --force (or --yes) when running non-interactively")
	}
	return errfmt.Usage(action + " requires --force (or --yes) to confirm")
}

func hasJSONFlag(args []string, stdout io.Writer) bool {
	for _, a := range args {
		if a == "--json" || a == "-j" || a == "--machine" {
			return true
		}
	}
	return os.Getenv("WINGMINT_AUTO_JSON") == "1" && !isFileTTY(stdout)
}

func isFileTTY(w io.Writer) bool {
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

func isStdinTTY(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}
