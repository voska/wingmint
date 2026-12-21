package cmd

import (
	"github.com/voska/wingmint/internal/errfmt"
)

// SchemaCmd exposes machine-readable CLI introspection for agents.
type SchemaCmd struct {
	Topic string `arg:"" optional:"" help:"Specific command name or 'exit-codes'."`
}

func (c *SchemaCmd) Run(g *Globals) error {
	if c.Topic == "exit-codes" {
		return g.Out.Write(errfmt.ExitCodeTable(), "code", "name", "description")
	}
	schema := fullSchema(g.Version)
	if c.Topic == "" {
		return g.Out.Write(schema)
	}
	cmds, _ := schema["commands"].([]map[string]any)
	for _, entry := range cmds {
		if entry["name"] == c.Topic {
			return g.Out.Write(entry)
		}
	}
	return errfmt.Usage("unknown schema topic: " + c.Topic).
		WithHint("run `wingmint schema --json` or `wingmint schema exit-codes --json`")
}

// ExitCodesCmd outputs the fixed semantic exit code table.
type ExitCodesCmd struct{}

func (c *ExitCodesCmd) Run(g *Globals) error {
	return g.Out.Write(errfmt.ExitCodeTable(), "code", "name", "description")
}

// VersionCmd outputs CLI build metadata.
type VersionCmd struct{}

func (c *VersionCmd) Run(g *Globals) error {
	return g.Out.Write(map[string]any{
		"name":    "wingmint",
		"version": g.Version,
		"commit":  g.Commit,
		"date":    g.Date,
	}, "name", "version", "commit", "date")
}

func fullSchema(version string) map[string]any {
	return map[string]any{
		"name":       "wingmint",
		"version":    version,
		"exit_codes": errfmt.ExitCodeTable(),
		"global_flags": []map[string]any{
			{"name": "--json", "short": "-j", "aliases": []string{"--machine"}, "help": "Output JSON to stdout"},
			{"name": "--plain", "short": "-p", "aliases": []string{"--tsv"}, "help": "Output TSV without color"},
			{"name": "--results-only", "help": "Unwrap list envelope and emit only data array"},
			{"name": "--select", "aliases": []string{"--fields"}, "help": "Project output to comma-separated field paths"},
			{"name": "--quiet", "short": "-q", "help": "Suppress non-error stderr hints"},
			{"name": "--no-color", "help": "Disable terminal colors"},
			{"name": "--profile", "env": "WINGMINT_PROFILE", "help": "Club profile name"},
			{"name": "--base-url", "env": "WINGMINT_BASE_URL", "help": "Override Wingmint base URL"},
			{"name": "--access-token", "help": "Explicit Bearer API key override"},
			{"name": "--dry-run", "short": "-n", "aliases": []string{"--noop", "--preview"}, "help": "Preview mutations without writing"},
			{"name": "--no-input", "help": "Never prompt interactively"},
			{"name": "--force", "aliases": []string{"--yes", "--assume-yes"}, "help": "Skip confirmations on destructive commands"},
			{"name": "--verbose", "short": "-v", "help": "Verbose HTTP logging to stderr (never logs tokens)"},
		},
		"commands": []map[string]any{
			{
				"name": "auth",
				"help": "Manage API key authentication and club profiles",
				"subcommands": []map[string]any{
					{"name": "login", "flags": []string{"--token-stdin", "--no-default", "--profile", "--base-url"}},
					{"name": "status"},
					{"name": "logout", "flags": []string{"--profile"}},
					{"name": "list"},
				},
			},
			{
				"name": "club",
				"help": "Inspect authenticated club metadata",
				"subcommands": []map[string]any{
					{"name": "show"},
				},
			},
			{
				"name": "aircraft",
				"help": "List and inspect club aircraft",
				"subcommands": []map[string]any{
					{"name": "list", "flags": []string{"--status", "--limit", "--all"}},
					{"name": "get", "args": []string{"id"}},
				},
			},
			{
				"name": "members",
				"help": "List and inspect club members",
				"subcommands": []map[string]any{
					{"name": "list", "flags": []string{"--status", "--role", "--instructor", "--query", "--limit", "--all"}},
					{"name": "get", "args": []string{"id"}},
				},
			},
			{
				"name": "reservations",
				"help": "List, preview, create, update, and cancel reservations",
				"subcommands": []map[string]any{
					{"name": "list", "flags": []string{"--status", "--aircraft-id", "--tail", "--member-id", "--pilot", "--from", "--to", "--limit", "--all"}},
					{"name": "get", "args": []string{"id"}},
					{"name": "create", "flags": []string{"--aircraft-id", "--tail", "--member-id", "--pilot", "--instructor-id", "--instructor", "--start", "--end", "--purpose", "--notes", "--dry-run", "--idempotency-key"}},
					{"name": "update", "args": []string{"id"}, "flags": []string{"--aircraft-id", "--tail", "--instructor-id", "--instructor", "--clear-instructor", "--start", "--end", "--purpose", "--notes", "--dry-run", "--idempotency-key"}},
					{"name": "cancel", "args": []string{"id"}, "flags": []string{"--reason", "--dry-run", "--force", "--idempotency-key"}},
				},
			},
			{
				"name": "flights",
				"help": "List, log, and update flights",
				"subcommands": []map[string]any{
					{"name": "list", "flags": []string{"--aircraft-id", "--tail", "--pilot-member-id", "--pilot", "--limit", "--all"}},
					{"name": "get", "args": []string{"id"}},
					{"name": "log", "flags": []string{"--aircraft-id", "--tail", "--reservation-id", "--date", "--hobbs-out", "--hobbs-in", "--tach-out", "--tach-in", "--deviation-note", "--dry-run", "--idempotency-key"}},
					{"name": "update", "args": []string{"id"}, "flags": []string{"--aircraft-id", "--tail", "--date", "--hobbs-out", "--hobbs-in", "--tach-out", "--tach-in", "--dry-run", "--idempotency-key"}},
				},
			},
			{
				"name": "maintenance",
				"help": "Inspect recurring maintenance and manage squawks",
				"subcommands": []map[string]any{
					{"name": "inspections list", "flags": []string{"--aircraft-id", "--tail", "--limit", "--all"}},
					{"name": "inspections get", "args": []string{"id"}},
					{"name": "squawks list", "flags": []string{"--aircraft-id", "--tail", "--status", "--hazardous", "--limit", "--all"}},
					{"name": "squawks get", "args": []string{"id"}},
					{"name": "squawks create", "flags": []string{"--aircraft-id", "--tail", "--title", "--description", "--origin", "--hazardous", "--dry-run", "--idempotency-key"}},
					{"name": "squawks resolve", "args": []string{"id"}, "flags": []string{"--notes", "--dry-run", "--force", "--idempotency-key"}},
				},
			},
			{"name": "schema", "args": []string{"topic?"}},
			{"name": "exit-codes"},
			{"name": "version"},
		},
	}
}
