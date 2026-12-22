# wingmint

The command-line interface for [Wingmint](https://www.wingmint.com) flying clubs.
A single pure-Go binary for pilots, club officers, scripts, and AI agents —
built over Wingmint's `/api/v1` API with structured JSON output, club-local
timestamps, dry-run booking previews, and OS keychain storage.

[Agent skill](skills/wingmint/SKILL.md) ·
[Command reference](skills/wingmint/references/COMMANDS.md) ·
[Specification](SPEC.md)

## Install

Homebrew (macOS and Linux):

```sh
brew install voska/tap/wingmint
wingmint --help
```

Scoop (Windows):

```powershell
scoop bucket add voska https://github.com/voska/scoop-bucket
scoop install wingmint
```

Go (1.25+):

```sh
go install github.com/voska/wingmint/cmd/wingmint@latest
```

Prebuilt archives with SHA-256 checksums are published on the
[releases page](https://github.com/voska/wingmint/releases).

### Install the Agent Skill

```sh
npx skills add voska/wingmint
```

The canonical skill lives at [`skills/wingmint/SKILL.md`](skills/wingmint/SKILL.md)
with the full command map in [`skills/wingmint/references/COMMANDS.md`](skills/wingmint/references/COMMANDS.md).

## Authenticate

Mint an API key in Wingmint under **Account › API keys** (`/settings/api-keys`).
Personal keys (`wm_pk_live_…`) act as your member account; club **Service keys**
(`wm_sk_live_…`) with `write` scope support admin and agentic booking on behalf
of club pilots.

Pipe the key into `auth login` so it never touches shell history or command arguments:

```sh
your-secret-command | wingmint auth login --token-stdin
wingmint auth status --json
```

Credentials are stored in the OS keychain (`wingmint-cli`) with an AES-256-GCM
encrypted file fallback for headless hosts (`WINGMINT_KEYRING_BACKEND=file`).
For CI or unattended containers, inject `WINGMINT_TOKEN` through your secret manager.

## Quick Start

```sh
# Club info and caller scope
wingmint club show

# List aircraft and members
wingmint aircraft list
wingmint members list --instructor true

# Preview a reservation in club-local time (zero DB writes, checks booking gates)
wingmint reservations create \
  --tail N017WM \
  --pilot "Sarah" \
  --instructor "Ryan" \
  --start "2026-12-22 10:30" \
  --end "2026-12-22 12:30" \
  --purpose dual \
  --dry-run --json

# Create it for real
wingmint reservations create \
  --tail N017WM \
  --pilot "Sarah" \
  --instructor "Ryan" \
  --start "2026-12-22 10:30" \
  --end "2026-12-22 12:30" \
  --purpose dual \
  --json

# Inspect upcoming bookings, flights, inspections, and squawks
wingmint reservations list --status active --from "2026-12-22 00:00"
wingmint flights list --tail N017WM
wingmint maintenance inspections list --tail N017WM
wingmint maintenance squawks list --status open
```

## Output Modes & Agent Introspection

- Human tables by default on a TTY (`--no-color` or `NO_COLOR` disables color)
- `--json` (`-j`) for structured JSON on stdout (errors as structured JSON on stderr)
- `--plain` (`-p`) for tab-separated values
- `--results-only` to unwrap paginated list envelopes to a JSON array
- `--select a,b` (`--fields`) for dot-path field projection
- `wingmint schema --json` and `wingmint schema exit-codes --json` for machine discovery

## Exit Codes

| Code | Name            | Meaning                                                  |
| ---- | --------------- | -------------------------------------------------------- |
| `0`  | `success`       | Completed                                                |
| `1`  | `error`         | General error                                            |
| `2`  | `usage`         | Invalid usage, flags, or validation error (`400`, `422`) |
| `3`  | `empty`         | Query returned zero results                              |
| `4`  | `auth_required` | Missing, invalid, or revoked API key (`401`)             |
| `5`  | `not_found`     | Resource not found (`404`)                               |
| `6`  | `forbidden`     | Permission denied or inactive membership (`403`)         |
| `7`  | `rate_limited`  | Rate limit exceeded (`429`)                              |
| `8`  | `retryable`     | Transient server or network error (`5xx`, timeout)       |
| `9`  | `domain_error`  | Booking conflict or pilot eligibility gate block (`409`) |
| `10` | `config_error`  | Local config or keyring error                            |

## Development

```sh
make ci        # fmt-check + golangci-lint + go test -race + CGO_ENABLED=0 build
make build     # builds ./bin/wingmint
make install   # installs to ~/.local/bin/wingmint
```

This repository is mirrored automatically from the `cli/` directory of
Wingmint's main monorepo. Bug reports, feature requests, and patches are welcome
via GitHub Issues and Pull Requests.

## License

[MIT](LICENSE)
