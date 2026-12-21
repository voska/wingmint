# wingmint -- Wingmint Flying Club CLI

CLI for humans and AI agents. Data goes to stdout (parseable); hints/progress go to stderr.

## Build & Test

- `make build`: builds `bin/wingmint` (`CGO_ENABLED=0`)
- `make fmt`: goimports + gofumpt
- `make fmt-check`: verifies formatting is clean
- `make lint`: golangci-lint
- `make test`: unit tests with `-race`
- `make ci`: fmt-check + lint + test + build

## Project Structure

- `cmd/wingmint/main.go` — Thin entrypoint, wires Kong CLI
- `internal/cmd/` — Kong commands (`auth`, `club`, `aircraft`, `members`, `reservations`, `flights`, `maintenance`, `schema`, `exit-codes`, `version`)
- `internal/api/` — Typed `/api/v1` HTTP client, RFC 9457 error decoder, ID validation, text sanitizer
- `internal/auth/` — OS keychain + AES-256-GCM file keyring + env/flag token resolution
- `internal/config/` — `<user-config-dir>/wingmint/config.json` multi-club profiles (never stores tokens)
- `internal/output/` — Human table, `--json`, `--plain`, `--results-only`, `--select`, `--quiet`, `--no-color`
- `internal/errfmt/` — Fixed exit codes (`0..10`) and structured error formatting
- `skills/wingmint/` — Agent skill (`SKILL.md` + `references/COMMANDS.md`)

## Exit Codes

0=success, 1=error, 2=usage, 3=empty, 4=auth_required, 5=not_found, 6=forbidden, 7=rate_limited, 8=retryable, 9=domain_error, 10=config_error.

## Security

- Never commit tokens, API keys, or credential files.
- OS keychain is primary store; encrypted file keyring and `WINGMINT_TOKEN` are headless fallbacks.
- Reject control chars, `..`, `/`, `\`, `?`, `#`, `%` in resource IDs.
