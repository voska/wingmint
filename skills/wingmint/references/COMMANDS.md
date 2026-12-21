# `wingmint` Command Reference

## Global Flags

| Flag             | Short / Aliases             | Env                                 | Description                                          |
| ---------------- | --------------------------- | ----------------------------------- | ---------------------------------------------------- |
| `--json`         | `-j`, `--machine`           | `WINGMINT_AUTO_JSON=1` (when piped) | Structured JSON on stdout                            |
| `--plain`        | `-p`, `--tsv`               |                                     | Tab-separated values, no color                       |
| `--results-only` |                             |                                     | Unwrap list envelope to JSON array                   |
| `--select`       | `--fields`                  |                                     | Comma-separated dot-path field projection            |
| `--quiet`        | `-q`                        |                                     | Suppress non-error stderr hints                      |
| `--no-color`     |                             | `NO_COLOR`                          | Disable ANSI colors                                  |
| `--profile`      |                             | `WINGMINT_PROFILE`                  | Club profile name                                    |
| `--base-url`     |                             | `WINGMINT_BASE_URL`                 | Wingmint origin (default `https://www.wingmint.com`) |
| `--access-token` |                             | `WINGMINT_TOKEN`                    | Explicit Bearer API key override                     |
| `--dry-run`      | `-n`, `--noop`, `--preview` |                                     | Validate/preview without writing                     |
| `--no-input`     |                             |                                     | Disable interactive prompts (auto on non-TTY)        |
| `--force`        | `--yes`, `--assume-yes`     |                                     | Confirm destructive operations                       |
| `--verbose`      | `-v`                        |                                     | Log HTTP requests to stderr (never logs tokens)      |

## Commands

### `auth`

- `wingmint auth login [--token-stdin] [--profile <name>] [--base-url <url>] [--no-default]`
- `wingmint auth status`
- `wingmint auth logout [--profile <name>]`
- `wingmint auth list`

### `club`

- `wingmint club show`

### `aircraft`

- `wingmint aircraft list [--status <active|maintenance|grounded|archived>] [--limit <n>] [--all]`
- `wingmint aircraft get <aircraft_id>`

### `members`

- `wingmint members list [--status <status>] [--role <owner|admin|member>] [--instructor <true|false>] [--query <text>] [--limit <n>] [--all]`
- `wingmint members get <member_id>`

### `reservations`

- `wingmint reservations list [--status <active|cancelled>] [--aircraft-id <id> | --tail <tail>] [--member-id <id> | --pilot <query>] [--from <time>] [--to <time>] [--limit <n>] [--all]`
- `wingmint reservations get <reservation_id>`
- `wingmint reservations create (--aircraft-id <id> | --tail <tail>) [--member-id <id> | --pilot <query>] [--instructor-id <id> | --instructor <query>] --start <time> --end <time> [--purpose <solo|dual|checkride|maintenance_ferry|club_event>] [--notes <text>] [--dry-run] [--idempotency-key <key>]`
- `wingmint reservations update <reservation_id> [--aircraft-id <id> | --tail <tail>] [--instructor-id <id> | --instructor <query> | --clear-instructor] [--start <time>] [--end <time>] [--purpose <purpose>] [--notes <text>] [--dry-run] [--idempotency-key <key>]`
- `wingmint reservations cancel <reservation_id> [--reason <text>] [--dry-run] [--force] [--idempotency-key <key>]`

### `flights`

- `wingmint flights list [--aircraft-id <id> | --tail <tail>] [--pilot-member-id <id> | --pilot <query>] [--limit <n>] [--all]`
- `wingmint flights get <flight_id>`
- `wingmint flights log (--aircraft-id <id> | --tail <tail>) [--reservation-id <id>] --date <YYYY-MM-DD> [--hobbs-out <n>] [--hobbs-in <n>] [--tach-out <n>] [--tach-in <n>] [--deviation-note <text>] [--dry-run] [--idempotency-key <key>]`
- `wingmint flights update <flight_id> (--aircraft-id <id> | --tail <tail>) --date <YYYY-MM-DD> [--hobbs-out <n>] [--hobbs-in <n>] [--tach-out <n>] [--tach-in <n>] [--dry-run] [--idempotency-key <key>]`

### `maintenance`

- `wingmint maintenance inspections list [--aircraft-id <id> | --tail <tail>] [--limit <n>] [--all]`
- `wingmint maintenance inspections get <inspection_id>`
- `wingmint maintenance squawks list [--aircraft-id <id> | --tail <tail>] [--status <open|resolved>] [--hazardous <true|false>] [--limit <n>] [--all]`
- `wingmint maintenance squawks get <squawk_id>`
- `wingmint maintenance squawks create (--aircraft-id <id> | --tail <tail>) --title <text> [--description <text>] [--origin <pilot_squawk|inspection_disapproval|mechanic_observation>] [--hazardous] [--dry-run] [--idempotency-key <key>]`
- `wingmint maintenance squawks resolve <squawk_id> [--notes <text>] [--dry-run] [--force] [--idempotency-key <key>]`

### Introspection

- `wingmint schema [command|exit-codes]`
- `wingmint exit-codes`
- `wingmint version`
