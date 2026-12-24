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

## Public Mirror & Releases

`cli/` is the source of truth for the public CLI repository at `https://github.com/voska/wingmint`:

- Never put real flying club names, real tail numbers, member names, or internal org IDs in `cli/` (tests, help text, docs, or skills). Always use the fictional Mintwood canon (`Mintwood Flying Club`, `mintwood`, `N017WM`..`N048WM`, `Sarah`, `Ryan`, `Dan`, `Emily`, `@mintwoodflying.example`). `scripts/check-cli-public.sh` enforces this in CI.
- Merging changes under `cli/**` to `master` runs `cli-mirror` on GitLab CI, which publishes a clean snapshot commit (no private monorepo history) to `github.com/voska/wingmint` `main`.
- Pushing a protected annotated tag `cli/vX.Y.Z` mirrors `cli/` and pushes `vX.Y.Z` to `github.com/voska/wingmint`, triggering GitHub Actions + GoReleaser (GitHub Releases, `voska/homebrew-tap`, and `voska/scoop-bucket`).

## Limitless Skill Copy

`skills/wingmint/` is mirrored to `https://github.com/voska/wingmint/tree/main/skills/wingmint` and also copied into the Voska Limitless workspace (`912a3e35-6585-40f7-aa8e-c095eb328688`). After a merge that changes `skills/wingmint/`, update the Limitless copy once the binary on nightwatch runs the same CLI code (either `wingmint version` reports the merge commit, or `git diff --stat <its commit> <merge commit> -- cli ':!cli/*.md'` prints nothing):

```bash
limitless skill update 912a3e35-6585-40f7-aa8e-c095eb328688 --content-file cli/skills/wingmint/SKILL.md
limitless skill files upsert 912a3e35-6585-40f7-aa8e-c095eb328688 --path references/COMMANDS.md --content-file cli/skills/wingmint/references/COMMANDS.md
```

`skill update` replaces the whole body, so check for edits made in Limitless before you run it. `limitless skill get` reports a `content_hash` for the skill and for each file, which is the file's SHA-256. It should equal `shasum -a 256` of the file at the commit last synced. If it differs, bring that edit into the file here first. Afterwards the hashes should equal the files you pushed.
