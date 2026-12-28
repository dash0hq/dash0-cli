# Command reference

This document is a comprehensive reference for the `dash0` CLI, aimed at enabling AI agents and automation workflows to use it effectively.

For every command, this reference lists the exact syntax, all flags, expected outputs, and concrete examples.

## Command taxonomy

Every command falls into one of nine categories.
Each category has distinct patterns for flags, output, and behavior.

| Category | Commands | Characteristics |
|----------|----------|-----------------|
| [Authentication](#authentication) | `login`, `logout` | Browser-based OAuth 2.0 + PKCE; per-profile |
| [Configuration](#configuration) | `config profiles`, `config show` | Profile management, no API calls |
| [Asset CRUD](#asset-crud-commands) | `dashboards`, `views`, `check-rules`, `synthetic-checks`, `slos`, `evals`, `recording-rules`, `notification-channels`, `spam-filters`, `time-series-aggregations`, `signal-to-metrics-rules`, `sampling-rules`, `telemetry-transformation-rules`, `apply`, `diff` | File-based input, `--dry-run`, five standard subcommands |
| [Query](#query-commands) | `logs query`, `spans query`, `traces get`, `metrics instant`, `metrics range`, `failed-checks query` | Time range, filters |
| [Send](#send-commands) | `logs send`, `spans send`, `debuginfo upload` | `logs send` and `spans send` are OTLP-based, with repeatable attribute flags; `debuginfo upload` is experimental and uploads to the Dash0 debuginfo gRPC service |
| [Daemon](#daemon-commands) | `otlp proxy` | Long-running, signal-driven shutdown, experimental |
| [Interactive](#interactive-commands) | `k8s pods watch`, `k8s deployments watch`, `k8s statefulsets watch`, `k8s daemonsets watch`, `k8s replicasets watch`, `k8s jobs watch`, `k8s cronjobs watch` | Full-screen terminal page, refreshes on a timer, experimental |
| [Organizational](#organizational-commands) | `teams`, `members`, `notification-channels`, `datasets`, `auth-tokens`, `agent0 skills`, `automerge settings`, `aws-metric-scrape-configs`, `aws-log-group-policies` | Flag-based input, no dataset, experimental |
| [Raw HTTP](#raw-http-command) | `api` | Passthrough to any Dash0 API endpoint, experimental |
| [Agent tooling](#agent-tooling-commands) | `skill install`, `skill show` | No API calls; local filesystem only; not gated by `--experimental`; no `-o`/JSON output — content is always plain markdown |

**Authentication commands** populate or revoke the OAuth tokens of a profile.
A profile can be in one of three auth states: **static** (holds a long-lived `dash0_sk_*` or `auth_*` token), **OAuth-active** (holds a `dash0_at_*` access token and a refresh token; auto-refreshes), or **OAuth-empty** (marked as OAuth but not yet logged in).
A public `dash0_pk_*` token only sends Web SDK data and the Dash0 API rejects it, so every command that calls the API or sends data, including `logs send`, `spans send`, `otlp proxy`, and `debuginfo upload`, fails on it before sending a request.
Beyond that, the CLI does not check a token's prefix, so a new Dash0 token type works without a CLI upgrade; when the API answers 401 to an asset, query, or other typed command for a token that does not start with `auth_`, `dash0_sk_`, or `dash0_at_`, the error adds a hint saying so. Raw requests, such as `dash0 api`, `metrics instant`, and `k8s pods watch`, report the 401 without the hint.
`dash0 login` completes in the browser, so it also runs when an AI coding agent hands it to the user, and it never silently mutates a static profile.
`dash0 logout` clears the OAuth tokens from a profile but keeps the profile shell for re-login.

**Asset CRUD commands** create, list, get, update, and delete dataset-scoped assets (dashboards, views, check rules, synthetic checks, recording rules).
They use file-based input (`-f`), support `--dry-run`, and offer five output formats (`table`, `wide`, `json`, `yaml`, `csv`).
The `apply` command provides create-or-update semantics across all asset types, and (experimentally, via `--since`) delete semantics based on git history.
The experimental `diff` command previews what `apply` would do, fetching each document's current state from Dash0 first so it can tell a create from an update, without creating, updating, or deleting anything.

**Query commands** search and retrieve telemetry signals.
They accept time range flags (`--from`, `--to`), a repeatable `--filter` flag with the standard [filter syntax](#filter-syntax), and customizable columns via `--column`.
Output formats are `table`, `json`, and `csv`.

**Send commands** transmit data to Dash0 and require `otlp-url` (not `api-url`).
`logs send` and `spans send` send telemetry via OTLP and use repeatable attribute flags (`--resource-attribute`, `--scope-attribute`, and a signal-specific attribute flag); `debuginfo upload` uploads debug information to the Dash0 debuginfo gRPC service instead.

**Organizational commands** manage entities (teams, members, notification channels, datasets, auth tokens, Agent0 skills, AutoMerge settings, AWS metric scrape configs, AWS log-group policies) scoped to the organization, not to a dataset.
They use flag-based input (no `-f`, no `--dry-run`) and are all experimental.
Notification channels, datasets, auth tokens, Agent0 skills, AWS metric scrape configs, and AWS log-group policies are exceptions: they use file-based input (`-f`) and support `--dry-run`, but are still organization-level (no `--dataset`).
Notification channels, datasets, Agent0 skills, AWS metric scrape configs, and AWS log-group policies are also wired into `apply`; auth tokens are not, because `apply` has no safe place to deliver a new token's secret.

**Raw HTTP command** (`api`) is an escape hatch for endpoints that do not yet have a dedicated subcommand.
It reuses the active profile's `api-url`, `auth-token`, and (by default) `dataset`, and emits a plain HTTP request.
It is experimental.

**Agent tooling commands** (`skill install`, `skill show`) distribute the dash0-cli Agent Skill — a bundle that teaches AI coding agents this CLI's command surface without spending turns on `--help` exploration.
They never call the Dash0 API, so they take no `--api-url`, `--auth-token`, or `--dataset`, and they are not gated behind `--experimental` since the entire point is frictionless discovery.
Unlike every other command, their output is always plain markdown, in both human and agent mode — see [Agent tooling commands](#agent-tooling-commands) for why.

## Prerequisites

Every command that talks to the Dash0 API or OTLP endpoint needs credentials.
The CLI resolves each individual setting (`api-url`, `otlp-url`, `auth-token`, `dataset`) in this order (first match wins):

1. CLI flags (`--api-url`, `--otlp-url`, `--auth-token` or `--auth-token-file`, `--dataset`)
2. Environment variables (`DASH0_API_URL`, `DASH0_OTLP_URL`, `DASH0_AUTH_TOKEN`, `DASH0_DATASET`)
3. The selected profile (see below)

Each setting is resolved independently.
Setting `DASH0_AUTH_TOKEN` and `DASH0_API_URL` does not discard the rest of the selected profile: `dataset` and `otlp-url` still come from the profile unless `DASH0_DATASET`, `--dataset`, `DASH0_OTLP_URL`, or `--otlp-url` names them explicitly.
Run `dash0 config show` to see the effective values and where each one came from.

The profile itself is selected in this order (first match wins):

1. `--profile <name>` flag
2. `DASH0_PROFILE` environment variable
3. The active profile recorded on disk (set via `config profiles select`, stored in `~/.dash0/`)

Using `--profile` or `DASH0_PROFILE` does not modify the active profile on disk — it only changes which profile is read for the current invocation.
Passing `--profile ""` or `DASH0_PROFILE=""` is treated as "not set" and falls through to the next step.
If the selected profile does not exist, the command fails before making any API call with a message listing the available profile names.

Commands that read from the API (asset CRUD, `logs query`, `spans query`, `traces get`, `metrics instant`, `metrics range`) require `api-url` and `auth-token`.
Commands that write via OTLP (`logs send`, `spans send`) and `debuginfo upload` require `otlp-url` and `auth-token`.

### Read the auth token from a file

`--auth-token-file <path>` reads the auth token from a file that contains only the token.
Use it with secrets that are mounted as files, such as [Kubernetes secrets](https://kubernetes.io/docs/concepts/configuration/secret/), [Docker secrets](https://docs.docker.com/compose/how-tos/use-secrets/), or [systemd credentials](https://systemd.io/CREDENTIALS/).
The token then does not appear in the process list or in the shell history.

The CLI removes leading and trailing whitespace, such as a trailing newline, from the file content.
An empty file, or a file with more than one line, is an error.
The token from the file resolves in the same way as a token from `--auth-token`, and the two flags are mutually exclusive.
The CLI reads the file only when the command calls the Dash0 API or the OTLP endpoint.

Query logs with a token from a Kubernetes secret mounted at `/var/run/secrets/dash0`:

```bash
dash0 logs query --auth-token-file /var/run/secrets/dash0/auth-token
```

Apply assets with a token from a Docker secret:

```bash
dash0 apply -f assets/ --auth-token-file /run/secrets/dash0_auth_token
```

Send a log record with a token from a systemd credential (`LoadCredential=dash0-auth-token:...` in the unit file):

```bash
dash0 logs send "Backup completed" --auth-token-file "$CREDENTIALS_DIRECTORY/dash0-auth-token"
```

## Global flags

These flags are available on every command:

| Flag | Short | Env variable | Description |
|------|-------|--------------|-------------|
| `--api-url` | | `DASH0_API_URL` | API endpoint URL |
| `--otlp-url` | | `DASH0_OTLP_URL` | OTLP HTTP endpoint URL |
| `--auth-token` | | `DASH0_AUTH_TOKEN` | Authentication token |
| `--auth-token-file` | | | Read the authentication token from a file (see [Read the auth token from a file](#read-the-auth-token-from-a-file)); mutually exclusive with `--auth-token` |
| `--dataset` | | `DASH0_DATASET` | Dataset identifier (not display name) |
| `--profile` | | `DASH0_PROFILE` | Profile to use for this invocation; overrides the active profile on disk |
| `--agent-mode` | | `DASH0_AGENT_MODE` | Enable agent mode for AI coding agents (see below) |
| `--color` | | `DASH0_COLOR` | `semantic` (default) or `none` |
| `--experimental` | `-X` | | Enable experimental commands |
| `--config-dir` | | `DASH0_CONFIG_DIR` | Override config directory (default: `~/.dash0`); the flag takes precedence over the environment variable |
| `--max-retries` | | `DASH0_MAX_RETRIES` | Maximum number of retries for failed API requests (default: `3`, max: `5`; set to `0` to disable retries) |
| `--no-skill-hint` | | `DASH0_NO_SKILL_HINT` | Suppress the agent-mode error hint pointing at `dash0 skill install` / `dash0 skill show` (see [Agent tooling commands](#agent-tooling-commands)) |

### Agent mode

Agent mode optimizes the CLI for consumption by AI coding agents.
When active, the CLI:

1. Defaults output format to JSON instead of tables.
2. Returns `--help` as structured JSON with flags, subcommands, and metadata.
3. Emits errors as JSON objects on stderr.
4. Skips confirmation prompts automatically (same as `--force`).
5. Disables colored output.

Agent mode is resolved in this priority order (first match wins):

1. `--agent-mode` flag — explicitly enabled, or explicitly disabled with `--agent-mode=false`.
2. `DASH0_AGENT_MODE=0|false` — explicitly disabled via environment variable.
3. `DASH0_AGENT_MODE=1|true` — explicitly enabled via environment variable.
4. Auto-detection via known AI agent environment variables: `AIDER`, `CLAUDE_CODE`, `CLAUDECODE`, `CLINE`, `CLINE_TASK_ID`, `CODEX`, `CURSOR_AGENT`, `CURSOR_SESSION_ID`, `GITHUB_COPILOT`, `MCP_SESSION_ID`, `OPENAI_CODEX`, `WINDSURF_AGENT`, `WINDSURF_SESSION_ID`.

## Authentication

`dash0 login` and `dash0 logout` manage the OAuth tokens of a profile.
Both commands operate on the active profile by default; pass `--profile <name>` to target a specific one.

### Profile auth states

A profile is in exactly one of three auth states:

| State | `Auth Token:` in `config show` | How to get there |
|-------|--------------------------------|------------------|
| **Static** | masked `...auth_*` | `dash0 config profiles create <name> --auth-token auth_<...>` |
| **OAuth-empty** | `(OAuth, not logged in)` | `dash0 config profiles create <name> --oauth`, `dash0 config profiles update <name> --oauth`, or `dash0 logout` from OAuth-active |
| **OAuth-active** | masked `...dash0_at_*` with `(OAuth, expires in …)` | `dash0 login` on any profile; converting a static profile or creating a missing one asks for confirmation, or `--force` |

OAuth-empty profiles cannot serve API calls — running a CLI command against one prints `the active profile is OAuth-typed but not authenticated. Hint: Run \`dash0 login\` to log in.` (or `profile "<name>" is OAuth-typed but not authenticated.` when `--profile` was passed).

In agent mode (`--agent-mode` or `DASH0_AGENT_MODE=1`), the hint tells the agent to ask the user to run `dash0 login`, because the login needs the user in the browser.
In Claude Code, the hint asks the user to type `! dash0 login` in the prompt, which runs the command in the agent's session.
The hint names a static `dash0_sk_*` or `auth_*` token in `DASH0_AUTH_TOKEN` as the alternative, and tells the agent not to ask for the token in the conversation or to pass it on the command line, where it would end up in the transcript and the shell history.
The same agent-mode hint appears when an OAuth refresh fails at the API layer (token revoked or expired server-side).

### `login`

Authenticate to Dash0 via OAuth 2.0 with PKCE.
Opens the system browser, listens on a localhost TCP port for the callback, exchanges the authorization code for tokens, and saves them in the target profile.

```bash
dash0 login [--profile <name>] [--api-url <url>] [--port <n>] [--timeout <duration>] [--force]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--profile` | active profile | Profile to save tokens under |
| `--api-url` | active profile's URL / `DASH0_API_URL` | Dash0 API URL to authenticate against |
| `--port` | OS-assigned ephemeral | Local TCP port for the OAuth callback listener |
| `--timeout` | `2m` | How long to wait for the browser callback before aborting |
| `--force` | `false` | Create the profile, or convert a static-token profile to OAuth, without a confirmation prompt |

State machine:

- **OAuth-empty / OAuth-active target** — proceeds silently.
  Re-login on an OAuth-active profile revokes the prior refresh token best-effort.
- **Static target** — prompts: `<profile> uses a static auth token. Convert it to an OAuth profile (the existing auth token will be discarded)? [y/N]:`.
  Aborts cleanly on `n`.
- **No-auth target** — proceeds silently and marks the profile as OAuth, because it holds no token to discard.
- **Missing target** — prompts to create the profile as OAuth before proceeding.
- **No active profile and no `--profile`** — fails immediately with a hint pointing at `dash0 config profiles create` and `dash0 login --profile <name>`.

`--force` answers the static and missing-target prompts with yes.
Where nobody can answer a prompt, because stdin is not a terminal or agent mode is on, those two targets fail with a hint to re-run the same command with `--force`.
The hint repeats the flags you passed, and for a static target says that `--force` discards the static token; in agent mode, it tells the agent to ask the user first.
Agent mode never answers these prompts by itself, because converting a static profile discards its token.

The command needs no terminal, because the login completes in the browser.
When an AI coding agent needs you to log in, it asks you to run `dash0 login`; in Claude Code, type `! dash0 login` in the prompt, which runs it in the agent's session and shows the result to the agent.
The command prints the URL it opens on stderr, and never prints a token.

Declining the login on the consent page ends the command at once with `the login was declined in the browser; nothing was changed`.
When Dash0 refuses the login, the error is `the login was not authorized: <reason>; nothing was changed` instead.
The profile keeps its earlier tokens, if it had any.
In agent mode, the hint tells the agent not to run `dash0 login` again unless the user asks for it.

In CI, where the `CI` environment variable is set and stdin is not a terminal, nobody can complete the browser login, so the command fails at once and points at `DASH0_AUTH_TOKEN` and `--auth-token-file`.
In a terminal, `dash0 login` runs even when `CI` is set, for example by a devcontainer.

Log in to the active profile:

```bash
$ dash0 login
Opening your browser to log in to https://api.eu-west-1.aws.dash0.com
If the browser does not open automatically, paste this URL:
  https://api.eu-west-1.aws.dash0.com/oauth/authorize?...
Logged in as profile "prod" (access token expires in 1h0m0s).
```

Log in to a specific profile:

```bash
dash0 login --profile staging
```

Log in to a Dash0 region different from the active profile:

```bash
dash0 login --profile eu --api-url https://api.eu-west-1.aws.dash0.com
```

The first `login` against an API URL registers an OAuth client for the CLI ([RFC 7591](https://www.rfc-editor.org/rfc/rfc7591)) and caches it in `~/.dash0/oauth-clients.json`.
Later logins against the same API URL reuse that client, also when the callback listener gets another port, because Dash0 accepts any port for a callback on `127.0.0.1` ([RFC 8252, section 7.3](https://www.rfc-editor.org/rfc/rfc8252#section-7.3)).
A login that you decline or abort in the browser also keeps the client for the next login.
Before it opens the browser, `login` checks that Dash0 still accepts the cached client, and registers a new one when Dash0 rejects it.

OAuth access tokens are organization-scoped: each token is bound to whichever Dash0 organization the user picks during the browser consent step.
Profiles for different organizations must each go through their own `dash0 login`.

### `logout`

Clear the OAuth tokens of a profile and best-effort revoke them server-side.
The profile shell is kept so a future `dash0 login` can re-fill it.

```bash
dash0 logout [--profile <name>] [--force]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--profile` | active profile | Profile to log out of |
| `--force` | `false` | Skip the confirmation prompt |

Refuses to operate on static-token profiles and points the user at `dash0 config profiles delete` instead.
Logging out of an OAuth-empty profile is a no-op and exits 0.

In agent mode (`--agent-mode` or `DASH0_AGENT_MODE=1`, also auto-detected from agent env vars like `CLAUDE_CODE`), `logout` requires an explicit `--force` before it revokes a refresh token, and otherwise refuses with an error.
Ending a session needs deliberate intent, so an AI agent invoking `dash0 logout` cannot silently revoke the refresh token of whichever profile the env points at.
A static profile and a profile that is already logged out need no `--force`: the first fails with the hint to delete the profile, and the second succeeds without changes.

Log out of the active profile:

```bash
$ dash0 logout
Log out of the active profile "prod" (revoking its OAuth refresh token)? [y/N]: y
Logged out.
```

Log out of a named profile without confirmation:

```bash
$ dash0 logout --profile staging --force
Logged out of profile "staging".
```

> [!NOTE]
> To leave OAuth behind entirely (not just log out), use `dash0 config profiles update <name> --oauth=false`.
> That clears the OAuth marker and lets the profile take a static token again.

## Configuration

### `config profiles create`

Create a new named profile.
All fields are optional at creation time.
The first profile created becomes the active profile automatically.

```bash
dash0 config profiles create <name> \
    [--api-url <url>] \
    [--otlp-url <url>] \
    [--auth-token <token>] \
    [--dataset <dataset>] \
    [--oauth]
```

Pass `--oauth` to mark the profile as OAuth-authenticated.
An OAuth profile is created in the **OAuth-empty** state — `--api-url` is required (so `dash0 login` knows where to authenticate), and `--oauth` is mutually exclusive with `--auth-token`.
Run `dash0 login` afterwards to obtain the access and refresh tokens.

Example — static-token profile:

```bash
$ dash0 config profiles create dev \
    --api-url https://api.us-west-2.aws.dash0.com \
    --otlp-url https://ingress.us-west-2.aws.dash0.com \
    --auth-token auth_xxx
Profile "dev" added
```

Example — OAuth profile:

```bash
$ dash0 config profiles create dev --oauth \
    --api-url https://api.us-west-2.aws.dash0.com
Profile "dev" created (OAuth).
Hint: Run `dash0 login` to authenticate.
```

Aliases: `add`

### `config profiles update`

Update an existing profile.
Only the specified flags are changed; unspecified flags are left as-is.
Pass an empty string to remove a field.

```bash
dash0 config profiles update <name> \
    [--api-url <url>] \
    [--otlp-url <url>] \
    [--auth-token <token>] \
    [--dataset <dataset>] \
    [--oauth[=true|=false]] \
    [--force]
```

`--oauth` is the off-ramp for switching a profile between **static** and **OAuth** authentication.
Both transitions are destructive and prompt for confirmation unless `--force` is set:

- `--oauth` (or `--oauth=true`) on a static profile discards the existing static token and marks the profile as OAuth-empty (run `dash0 login` next).
- `--oauth=false` on an OAuth profile revokes its refresh token (best-effort) and clears the OAuth block.
  Pair it with `--auth-token auth_<...>` to land in a static profile in one command; otherwise the profile is left token-less and `dash0 config profiles update` must be used again to set one.

`--oauth=true` and `--auth-token` are mutually exclusive in the same invocation.
Setting `--auth-token` on an OAuth-active profile without also passing `--oauth=false` is rejected — the library cannot interpret a profile that holds both a static token and an OAuth block.

Update the API URL of a profile:

```bash
$ dash0 config profiles update prod --api-url https://api.us-east-1.aws.dash0.com
Profile "prod" updated
```

Convert a static-token profile to OAuth (prompts unless `--force`):

```bash
$ dash0 config profiles update prod --oauth --force
Profile "prod" updated
Hint: Run `dash0 login` to authenticate.
```

Convert an OAuth profile back to static in one command:

```bash
$ dash0 config profiles update prod --oauth=false --auth-token auth_xxx --force
Profile "prod" updated
```

Convert an OAuth profile back to no-auth (the user can set a token later):

```bash
$ dash0 config profiles update prod --oauth=false --force
Profile "prod" updated
Hint: This profile has no auth token configured. Set one with `dash0 config profiles update prod --auth-token auth_<...>`.
```

Remove a field by passing an empty string:

```bash
$ dash0 config profiles update prod --dataset ''
Profile "prod" updated
```

### `config profiles list`

List all profiles.
The active profile is marked with `*` in table output and with `"active": true` in JSON output.

```bash
dash0 config profiles list [-o <format>] [--skip-header]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--output` | `-o` | `table` | Output format: `table` or `json` |
| `--skip-header` | | `false` | Omit the header row from `table` output |

Example output:

```
  NAME  API URL                              OTLP URL                                    DATASET  AUTH
* dev   https://api.us-west-2.aws.dash0.com  https://ingress.us-west-2.aws.dash0.com     default  oauth ...dash0_at_xx (47m)
  prod  https://api.eu-west-1.aws.dash0.com  https://ingress.eu-west-1.aws.dash0.com     default  static ...uth_yyy
  cold  https://api.eu-west-1.aws.dash0.com                                              default  oauth (not logged in)
```

The `AUTH` column carries the auth state per profile:

- `static <masked-token>` for a profile with a long-lived `dash0_sk_*` or `auth_*` token.
- `oauth <masked-token> (<remaining-lifetime>)` for an OAuth-active profile.
- `oauth (not logged in)` for an OAuth-empty profile (created with `--oauth` but `dash0 login` not yet run, or just logged out).
- `(none)` when no token is configured.

JSON output keeps the existing `authToken` field and adds a sibling `authKind` field with values `static`, `oauth-active`, `oauth-empty`, or `none`.

Use `-o json` to get structured output (the default in agent mode):

```bash
$ dash0 config profiles list -o json
```

Use `--skip-header` to omit the header row from table output:

```bash
$ dash0 config profiles list --skip-header
```

Aliases: `ls`

### `config profiles select`

Set the active profile.

```bash
dash0 config profiles select <name>
```

Example:

```bash
$ dash0 config profiles select prod
Profile 'prod' is now active
```

Aliases: `activate`

### `config profiles delete`

Delete a profile.

```bash
dash0 config profiles delete <name>
```

Aliases: `remove`

### `config show`

Display the resolved configuration (selected profile + environment variable overrides).

```bash
dash0 config show
```

Example output for a static-token profile:

```
Profile:    prod
API URL:    https://api.eu-west-1.aws.dash0.com
OTLP URL:   https://ingress.eu-west-1.aws.dash0.com
Dataset:    default
Auth Token: ...uth_yyy
```

When the profile is OAuth, the `Auth Token:` line is annotated:

```
Profile:    dev
API URL:    https://api.us-west-2.aws.dash0.com
OTLP URL:   (not set)
Dataset:    default
Auth Token: ...dash0_at_xx    (OAuth, expires in 47m23s)
```

When the profile is OAuth but not yet logged in (OAuth-empty), the line points the user at `dash0 login`:

```
Profile:    dev
API URL:    https://api.us-west-2.aws.dash0.com
OTLP URL:   (not set)
Dataset:    default
Auth Token: (OAuth, not logged in)
            Hint: Run `dash0 login` to authenticate.
```

The hint elides `--profile <name>` when the displayed profile is already the active one.

`-o json` (the default in agent mode) emits the same fields plus an `oauth` object on OAuth profiles.
For OAuth-active profiles the object contains `clientId`, `expiresAt` (RFC 3339), and `"authenticated": true`.
For OAuth-empty profiles the object contains `"authenticated": false` plus a `hint` field that tells an agent to ask the user to run `dash0 login`, with `DASH0_AUTH_TOKEN` as the alternative.
The `oauth` object is omitted entirely when `DASH0_AUTH_TOKEN` is set, because the static token shadows the OAuth state.

```bash
$ dash0 config show -o json
{
  "profile": {"value": "dev"},
  "apiUrl": {"value": "https://api.us-west-2.aws.dash0.com"},
  ...
  "oauth": {
    "authenticated": false,
    "hint": "Ask the user to run `dash0 login` in their terminal, which opens their browser to log in. To use a static `dash0_sk_*` or `auth_*` token instead, ask the user to set DASH0_AUTH_TOKEN in the environment the agent runs in; do not ask for the token in the conversation or pass it on the command line."
  }
}
```

When an environment variable overrides a profile value, the output indicates the source:

```bash
$ DASH0_API_URL='http://test' dash0 config show
Profile:    dev
API URL:    http://test    (from DASH0_API_URL environment variable)
OTLP URL:   https://ingress.us-west-2.aws.dash0.com
Dataset:    default
Auth Token: ...ULSzVkM
```

When a profile is selected via `--profile` or `DASH0_PROFILE`, the `Profile:` line is annotated with the source:

```bash
$ dash0 --profile prod config show
Profile:    prod    (from --profile flag)
...

$ DASH0_PROFILE=prod dash0 config show
Profile:    prod    (from DASH0_PROFILE environment variable)
...
```

## Asset CRUD commands

Asset CRUD commands create, list, get, update, and delete Dash0 assets.
Dash0 calls dashboards, views, synthetic checks, and check rules "assets" (not "resources", which is an overloaded term in OpenTelemetry).

All fifteen of these command groups (`dashboards`, `check-rules`, `synthetic-checks`, `slos`, `evals`, `views`, `recording-rules`, `notification-channels`, `spam-filters`, `time-series-aggregations`, `signal-to-metrics-rules`, `sampling-rules`, `telemetry-transformation-rules`, and the organization-level `teams` and `datasets`) share the same CRUD subcommands.
Twelve of them are dataset-scoped assets; `notification-channels`, `teams`, and `datasets` are organization-level (no `--dataset`) but share the same subcommand shape.
The examples below use `dashboards`, but the same patterns apply to every command group.
Telemetry transformation rules have different create, replacement, and export semantics, described in [Telemetry transformation rules](#telemetry-transformation-rules).

### `list`

List all assets in the dataset.

```bash
dash0 dashboards list [--limit <n>] [-o <format>] [--skip-header]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--limit` | `-l` | 50 | Maximum number of results |
| `--output` | `-o` | `table` | `table`, `wide`, `json`, `yaml`, or `csv` |
| `--skip-header` | | `false` | Omit the header row from `table` and `wide` output |

Example:

```bash
$ dash0 dashboards list
NAME                                      ID
Production Overview                       a1b2c3d4-5678-90ab-cdef-1234567890ab
Staging Overview                          d4e5f6a7-8901-23de-f012-4567890abcde
...
```

The `wide` format adds `DATASET`, `ORIGIN`, and `URL` columns:

```bash
$ dash0 dashboards list -o wide
NAME                  ID                                    DATASET   ORIGIN                         URL
Production Overview   a1b2c3d4-5678-90ab-cdef-1234567890ab  default   dash0-cli_production-overview  https://app.dash0.com/goto/dashboards?dashboard_id=a1b2c3d4-...
```

Use `-o json` or `-o yaml` to get the full asset definitions, suitable for backup or re-applying with `apply -f -`.
The YAML output is a multi-document stream (documents separated by `---`) so it can be piped directly to `dash0 apply -f -`.
This is not a complete backup for telemetry transformation rules: their list endpoint omits stored `spec.examples` in every output format.
Fetch each rule with `telemetry-transformation-rules get <origin-or-id> -o yaml` to include examples; reapplying a list export removes those examples.
Use `-o csv` for a pipe-friendly, machine-readable format with the same columns as `wide`:

```bash
$ dash0 dashboards list -o csv
name,id,dataset,origin,url
Production Overview,a1b2c3d4-5678-90ab-cdef-1234567890ab,default,dash0-cli_production-overview,https://app.dash0.com/goto/dashboards?dashboard_id=a1b2c3d4-...
```

For dashboards, a failed name lookup emits a warning to stderr and shows `<name>` in `table` and `wide` output, or an empty name in `csv` output.
Listing continues with the remaining dashboards, and name lookup failures do not change the exit status.
JSON and YAML exports fail on any dashboard fetch error instead of producing incomplete definitions.
A dashboard deleted between the list and its fetch, such as an ephemeral dashboard whose ttl ran out, is left out of the export.

Aliases: `ls`

### `get`

Retrieve a single asset by ID.

```bash
dash0 dashboards get <id> [-o <format>]
```

Example (default table output):

```bash
$ dash0 dashboards get a1b2c3d4-5678-90ab-cdef-1234567890ab
Kind: Dashboard
Name: Production Overview
Dataset: default
Origin: dash0-cli_production-overview
URL: https://app.dash0.com/goto/dashboards?dashboard_id=a1b2c3d4-5678-90ab-cdef-1234567890ab
Created: 2026-01-15 10:30:00
Updated: 2026-01-20 14:45:00
```

Use `-o yaml` to get the full definition, suitable for editing and re-applying:

```bash
$ dash0 dashboards get a1b2c3d4-5678-90ab-cdef-1234567890ab -o yaml
kind: Dashboard
metadata:
  name: a1b2c3d4-5678-90ab-cdef-1234567890ab
  ...
spec:
  display:
    name: Production Overview
  ...
```

`get` also returns a deleted asset, because the API keeps deleted assets instead of removing them.
This applies to dashboards, check rules, synthetic checks, SLOs, evals, views, recording rules, time series aggregations, and signal-to-metrics rules.
The table output then shows a `Deleted:` line with the deletion time, and `-o yaml` and `-o json` carry it as the `dash0.com/deleted-at` annotation under `metadata.annotations`:

```bash
$ dash0 dashboards get a1b2c3d4-5678-90ab-cdef-1234567890ab
Kind: Dashboard
Name: Production Overview
Dataset: default
Deleted: 2026-01-21 09:15:00
Origin: dash0-cli_production-overview
URL: https://app.dash0.com/goto/dashboards?dashboard_id=a1b2c3d4-5678-90ab-cdef-1234567890ab
Created: 2026-01-15 10:30:00
Updated: 2026-01-20 14:45:00
```

`list` does not show deleted assets.
The API does not keep a deleted sampling rule: the delete is permanent, so `get` fails with "not found".

### `create`

Create a new asset from a YAML or JSON file.

```bash
dash0 dashboards create -f <file> [--dry-run] [-o <format>]
```

Use `-f -` to read from stdin.
The `--dry-run` flag validates the file without creating anything.

Example:

```bash
$ dash0 dashboards create -f dashboard.yaml
Dashboard "My Dashboard" created
```

`dashboards create` also accepts PersesDashboard CRD files (`perses.dev/v1alpha1` and `perses.dev/v1alpha2`).

```bash
$ dash0 dashboards create -f persesdashboard.yaml
Dashboard "My Perses Dashboard" created
```

`check-rules create` also accepts PrometheusRule CRD files.
Each alerting rule in the CRD is created as a separate check rule (recording rules are skipped).
The check rule name is composed as `<group name> - <alert name>`, matching the name produced by the Dash0 Kubernetes operator and the Terraform provider for the same CRD.
The CRD's top-level `metadata.annotations` are merged into every rule it contains (see [PrometheusRule annotation merge](#prometheusrule-annotation-merge)).

```bash
$ dash0 check-rules create -f prometheus-rules.yaml
Check rule "High Error Rate Alert" created
```

`create` with the identifier of a deleted asset brings that asset back (see [Asset identifiers and idempotent upsert](#asset-identifiers-and-idempotent-upsert)).
It then prints `restored` instead of `created`:

```bash
$ dash0 dashboards create -f dashboard.yaml
Dashboard "My Dashboard" restored
```

Aliases: `add`

### `update`

Update an existing asset from a YAML or JSON file.
If the ID argument is omitted, `update` takes the identifier from the file that `apply` upserts the asset by (see [Asset identifiers and idempotent upsert](#asset-identifiers-and-idempotent-upsert)).
For the kinds that follow the [routing rule](#routing-rule), `update` reads `dash0.com/id` first, then `dash0.com/origin` when the id is not found, as `apply` does.
For check rules, an id that is not found fails, because `apply` would create the check rule at that id.
`update` never creates an asset, so it fails when neither exists.
AWS log-group policies are the exception: `aws-log-group-policies update` creates the policy of an integration that has none, or only a deleted one.
For datasets, AWS metric scrape configs, and AWS log-group policies, a file without that identifier fails, even when it carries the other one.
The output shows a unified diff of what changed.
The `--dry-run` flag shows the diff without applying the update.

The diff is computed semantically, not as a raw text diff: cosmetic differences, such as key order, duration formatting (`2m` vs. `2m0s`), int-vs-float representation, and API-populated defaults absent from the local file, never produce a spurious "changed" result.
See [`diff`](#diff-experimental) for what the comparison does and does not normalize.

```bash
dash0 dashboards update [id] -f <file> [--dry-run]
```

Update a dashboard from a file:

```bash
$ dash0 dashboards update <id> -f dashboard.yaml
--- Dashboard (before)
+++ Dashboard (after)
@@ -2,7 +2,7 @@
 spec:
   display:
-    name: Old Dashboard Name
+    name: New Dashboard Name
```

Preview changes without applying:

```bash
$ dash0 dashboards update -f dashboard.yaml --dry-run
--- Dashboard (before)
+++ Dashboard (after)
@@ -2,7 +2,7 @@
 spec:
   display:
-    name: Old Dashboard Name
+    name: New Dashboard Name
```

When nothing changed:

```bash
$ dash0 dashboards update -f dashboard.yaml
Dashboard "My Dashboard": no changes
```

`update` on a deleted asset brings it back.
It prints `restored`, followed by a diff of any other fields that changed:

```bash
$ dash0 dashboards update -f dashboard.yaml
Dashboard "New Dashboard Name" restored
--- Dashboard (before)
+++ Dashboard (after)
@@ -2,7 +2,7 @@
 spec:
   display:
-    name: Old Dashboard Name
+    name: New Dashboard Name
```

With `--dry-run`, the asset stays deleted.
The output is the same, with `would be restored` instead of `restored`.
The diff never shows the `dash0.com/deleted-at` annotation, so a file exported with `get -o yaml` while the asset was deleted also works.
If the API saves the asset but still shows it as deleted, `apply`, `create`, and `update` fail with an error.
`apply` then lists that asset under `Applied before error`.

### `delete`

Delete an asset by ID.
Prompts for confirmation unless `--force` is passed.

```bash
dash0 dashboards delete <id> [--force]
```

Interactive deletion (prompts for confirmation):

```bash
$ dash0 dashboards delete a1b2c3d4-5678-90ab-cdef-1234567890ab
Are you sure you want to delete dashboard "a1b2c3d4-..."? [y/N]: y
Dashboard "a1b2c3d4-..." deleted
```

Non-interactive deletion (`--force` skips the prompt):

```bash
$ dash0 dashboards delete a1b2c3d4-5678-90ab-cdef-1234567890ab --force
Dashboard "a1b2c3d4-..." deleted
```

With `--force`, an already-deleted asset is treated as success (exit 0) — a short "already deleted" line is printed to stderr and the command returns without error.
This makes `delete --force` safe to run from CI/CD and agent-driven pipelines where the asset may have been removed concurrently by another actor:

```bash
$ dash0 dashboards delete a1b2c3d4-5678-90ab-cdef-1234567890ab --force
Dashboard "a1b2c3d4-5678-90ab-cdef-1234567890ab" was already deleted
$ echo $?
0
```

Without `--force`, an asset that is genuinely missing surfaces as a non-zero exit with a "not found" error.
Most Dash0 delete endpoints rarely reach that branch, though, because they answer a missing asset with 2xx rather than 404.
For `dashboards`, `check-rules`, `views`, `spam-filters`, `time-series-aggregations`, `sampling-rules`, and `datasets`, `delete <typo>` therefore exits 0 whether or not you pass `--force`.
For `datasets`, a mistyped slug prints `Dataset "<typo>" deleted`, and no dataset is deleted.
The CLI does not preflight with a GET to close that gap, because one command that did would be the only one to error on a missing asset.

The idempotent behavior applies uniformly to every `delete` subcommand (`dashboards`, `check-rules`, `synthetic-checks`, `views`, `recording-rules`, `notification-channels`, `spam-filters`, `time-series-aggregations`, `signal-to-metrics-rules`, `sampling-rules`, `telemetry-transformation-rules`, `teams`, `datasets`) as well as the `remove`-shaped variants (`members remove`, `teams remove-members`).
In the multi-target `remove` variants the check runs per member, so one concurrently-removed member does not fail the whole `--force` call — the loop keeps going.
See also the [Non-interactive deletion (for automation)](#non-interactive-deletion-for-automation) workflow.

Aliases: `remove`

### Asset type quick reference

| Asset type | Command | Notes |
|------------|---------|-------|
| Dashboards | `dash0 dashboards <subcommand>` | `create` also accepts PersesDashboard CRD files, and the same dashboard document with `kind: EphemeralDashboard` and a `spec.ttl`. Also has the experimental `preview`; see [Ephemeral dashboards](#ephemeral-dashboards-experimental) |
| Check rules | `dash0 check-rules <subcommand>` | `create` also accepts PrometheusRule CRD files |
| Synthetic checks | `dash0 synthetic-checks <subcommand>` | |
| SLOs | `dash0 slos <subcommand>` | Dataset-scoped; documents use `apiVersion: openslo.com/v1`, `kind: SLO` — a supported subset of OpenSLO v1 with a domain-qualified `apiVersion`, not upstream-identical |
| Evals | `dash0 --experimental evals <subcommand>` | Experimental. Dataset-scoped generative AI evaluations; `kind: Dash0GenerativeAiEvaluation`; `dash0.com/id` is read first, then `dash0.com/origin`, as for the [routing rule](#routing-rule). See [Eval documents](#eval-documents-experimental) |
| Views | `dash0 views <subcommand>` | |
| Recording rules | `dash0 recording-rules <subcommand>` | Uses PrometheusRule CRD format |
| Notification channels | `dash0 notification-channels <subcommand>` | Organization-level (no `--dataset`) |
| Spam filters | `dash0 spam-filters <subcommand>` | Dataset-scoped; `create`/`update` accept v1alpha1 (`spec.contexts`) and v1alpha2 (`spec.context`). The `dash0.com/enabled` annotation turns a filter off; see [Spam filters](#spam-filters) |
| Time series aggregations | `dash0 time-series-aggregations <subcommand>` (alias `tsa`) | Dataset-scoped. Every endpoint requires the organization admin role. `dash0.com/id` is read first, then `dash0.com/origin`; without an origin, the CLI infers one. The `wide` and `csv` list formats add [`LABELS`](#rule-labels) |
| Signal-to-metrics rules | `dash0 signal-to-metrics-rules <subcommand>` (alias `s2m`) | Dataset-scoped. `kind: Dash0SignalToMetrics`; `dash0.com/id` is read first, then `dash0.com/origin`, as for the [routing rule](#routing-rule). Also has `test`, which counts the signals a rule matches without creating it; see [Signal-to-metrics rules](#signal-to-metrics-rules) |
| Sampling rules | `dash0 sampling-rules <subcommand>` | Dataset-scoped. `kind: Dash0Sampling`; `dash0.com/id` is read first, then `dash0.com/origin`, as for the [routing rule](#routing-rule). Writes require the organization admin role. The first enabled rule in a dataset turns sampling on; see [Sampling rules](#sampling-rules) |
| Telemetry transformation rules | `dash0 telemetry-transformation-rules <subcommand>` | Dataset-scoped, no short top-level alias. `kind: Dash0TelemetryTransformationRule`; `dash0.com/id` is read first, then `dash0.com/origin`, as for the [routing rule](#routing-rule). List output omits stored examples |
| Datasets | `dash0 --experimental datasets <subcommand>` | Organization-level (no `--dataset`). Experimental. `create` and `apply` need a slug in `metadata.labels["dash0.com/id"]` or `spec.slug`. Deleting a dataset keeps its dashboards, check rules, synthetic checks, and views for 30 days; see [`datasets delete`](#datasets-delete-experimental) |
| AutoMerge settings | `dash0 --experimental automerge settings <subcommand>` | Organization-level (no `--dataset`). Experimental. Only `get` and `update`: each repository AutoMerge observes has exactly one settings document, addressed by its `owner/repo` slug or id, so there is no `list`, `create`, or `delete`. `apply` accepts `DarkplaneRepositorySettings` documents, and `apply --since` resets the settings of a removed document to the defaults |
| AWS metric scrape configs | `dash0 --experimental aws-metric-scrape-configs <subcommand>` | Organization-level (no `--dataset`). Experimental. Only `get`, `update`, and `delete`: each AWS integration has exactly one config, addressed by the integration id, so there is no `list` or `create`. `delete` clears the config and keeps the integration |
| AWS log-group policies | `dash0 --experimental aws-log-group-policies <subcommand>` | Organization-level (no `--dataset`). Experimental. Only `get`, `update`, and `delete`: each AWS integration has at most one policy, addressed by the integration id. `update` creates or replaces it. `delete` keeps forwarding the matched log groups unless `--remove-forwarding` is given |
| Agent0 skills | `dash0 --experimental agent0 skills <subcommand>` | Organization-level (no `--dataset`). Experimental. `kind: Dash0Skill`; `dash0.com/id` is read first, then `dash0.com/origin`, as for the [routing rule](#routing-rule), and the skill name comes from the `SKILL.md` frontmatter |
| Teams | `dash0 --experimental teams <subcommand>` | Organization-level (no `--dataset`). Experimental. `create` accepts `-f <file>` for a declarative `TeamDefinitionV1Alpha1` document, or a positional `<name>` for the imperative form. `spec.members` and `--member` accept either an email address or an internal member id; the server resolves emails. |

### Asset identifiers and idempotent upsert

Every asset type accepts a user-defined identifier in its YAML/JSON document.
When the identifier is present, both `create` and `apply` perform an **upsert** (PUT) against that identifier: the asset is created on the first call and replaced on every subsequent call.

#### Routing rule

Every kind follows one routing rule in `create` and `apply`: dashboards, ephemeral dashboards, PersesDashboards, check rules, PrometheusRules (alerting and recording rules), synthetic checks, views, spam filters, time series aggregations, notification channels, teams, SLOs, evals, signal-to-metrics rules, sampling rules, telemetry transformation rules, Agent0 skills, and datasets.
AWS metric scrape configs and AWS log-group policies have their own rules, described below.

1. When the document has a `dash0.com/id`, the CLI reads the asset by that id, and updates it at the id when it exists.
   If the stored asset has a `dash0.com/origin` other than the one in the document, the write fails, because the CLI never changes a stored origin.
2. When the id is not found, or the document has no id, the CLI writes by the document's `dash0.com/origin`, or else by the origin it infers.
   A PUT to an origin that does not exist yet creates the asset with that origin.
   Check rules and the alerting rules of a PrometheusRule are the exception: when the id is not found, the CLI creates the check rule at that id, so the id in the file is kept.
   A check rule whose id and `dash0.com/origin` differ fails validation, because the CLI creates it at the id, and a later apply could not match the origin.

These kinds are never created by POST, so applying the same document again updates the same asset.
The CLI sends `dash0.com/origin` when it creates an asset, and never sends another origin on an update.
An update of a view, synthetic check, or recording rule at its stored origin sends that same origin back, so a later read by id still shows it.

For a document without `dash0.com/origin`, the CLI infers `dash0-cli_` followed by a hash of the kind, `metadata.name`, and the dataset.
For an Agent0 skill, the hash uses the skill name from the `SKILL.md` frontmatter instead of `metadata.name`.
For a check rule, it uses the top-level `name`.
For a PrometheusRule, each alert hashes `metadata.name` together with its check rule name, `<group name> - <alert name>`, and the recording rules hash `metadata.name`; see [Multi-alert PrometheusRule CRDs](#multi-alert-prometheusrule-crds).
A PersesDashboard hashes the kind `Dashboard`, because `apply` converts it to a dashboard first.
The same document gets the same origin from every checkout, and a different one in every dataset.
Renaming `metadata.name` changes the inferred origin, so the next apply creates a new asset.
Plain `apply` leaves the old asset, and `apply --since` deletes it.
Set `dash0.com/origin` to keep the asset across a rename.
A document read from stdin (`-f -`) gets the same inferred origin as the same document read from a file, because the hash uses no file path.
The dataset is not part of the document: it is the `--dataset` of the run, and every document of the run uses it.
Applying the same file with another `--dataset` creates the asset in that dataset and leaves the one in the first dataset.
Moving a document without `dash0.com/origin` to a directory that is applied with another `--dataset` leaves the old asset in the first dataset.
`apply --since` cannot tell which dataset a directory is applied with, so it does not delete at an inferred origin that a document elsewhere in the repository still writes, and prints a warning instead.
Delete the old asset by hand in its dataset.
Two documents in one run without `dash0.com/id` or `dash0.com/origin` that would get the same inferred origin fail validation before anything is written.
So does a document whose `dash0.com/origin` is the inferred origin of another document in the run.
A document with only a `dash0.com/id` writes by its inferred origin when the id is not found, so `apply` and `diff` fail at that document when another document of the run already writes there.
`apply --since` deletes a removed document without `dash0.com/id` or `dash0.com/origin` at the inferred origin it had at `<ref>`, in the dataset of the run, because that is where `apply` wrote it.
For a PrometheusRule, that is each alert's inferred origin and the inferred origin of its recording rules.
`apply --since` deletes a removed document with only a `dash0.com/id` at that id, or at its inferred origin when the id is not found, for the same reason.
A removed document with both labels is deleted at its `dash0.com/id`, or at its `dash0.com/origin` when the id is not found, for the same reason.

Origins are unique per organization, while each dataset-scoped asset belongs to one dataset.
So a document with an explicit `dash0.com/origin` applies to one dataset only, and the apply to a second dataset fails, for every dataset-scoped kind except spam filters.
To apply one document to several datasets, leave `dash0.com/origin` out: the inferred origin includes the dataset, so each dataset gets its own asset.

An earlier dash0 version created an asset from a document without an identifier by POST, at a server-assigned origin such as `api-<uuid>`.
The inferred origin misses that asset, so the first apply after the upgrade creates a second one.
For evals and Agent0 skills, whose names are unique, that apply fails with a name collision instead.
To keep updating the old asset, find its origin with `list -o wide`, set it as `dash0.com/origin` in the document, and apply again.
To remove a duplicate that already exists, delete it by its origin or id:

```bash
dash0 views delete <origin-or-id> --force
```

Datasets, AWS metric scrape configs, and AWS log-group policies always have an id, so their inferred origin hashes the id in place of `metadata.name`:

- A dataset's id is its slug.
  A dataset whose slug is not found is created by its origin.
  The PUT also restores a dataset deleted in the last 30 days.
  A document whose `dash0.com/origin` belongs to a dataset with another slug fails before the write, because the slug cannot change.
- An AWS metric scrape config does not follow the routing rule: its only key is the id of its AWS integration.
  The CLI reads the config at that id, and an integration that is not found fails, because the CLI cannot create one.
  The first config of an integration, and the first after `aws-metric-scrape-configs delete`, is the create, so it sends the origin.
  Dash0 ignores the origin on later writes.
- An AWS log-group policy does not follow the routing rule either: its only key is the id of its AWS integration.
  The first policy of an integration, and the first after `aws-log-group-policies delete`, is the create, so it sends the origin; an update never sends it.

If the CLI reports an invalid API response after a create or update, the server may already have applied the write.
Check the asset in Dash0 before retrying.
The error identifies the asset type and endpoint, includes decoding details when available, and warns about this possibility for POST and PUT responses.

For the kinds that follow the routing rule, a failed read by id stops the write, because that read decides where the write goes.
A failed read by origin still allows the PUT, because the origin is the target either way.
Time series aggregations are the exception: any failed read stops the write, because every endpoint for this kind needs the admin role, so the PUT would fail the same way.
For SLOs, evals, signal-to-metrics rules, sampling rules, and Agent0 skills, any failed read other than "not found" also stops the write.
A failed read by origin lets a valid local document replace an asset whose current response cannot be decoded, although the CLI cannot show a before/after diff when that read fails.

The identifier field location varies by asset kind:

| Kind | Identifier field | Notes |
|------|------------------|-------|
| `Dashboard` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` or `metadata.dash0Extensions.id` | Follows the [routing rule](#routing-rule). `dash0.com/id` is the server UUID that `get -o yaml` exports, so an exported file updates the dashboard it came from. `metadata.dash0Extensions.id` names the origin too, but Kubernetes drops this unknown field from a custom resource, so prefer `dash0.com/origin`. When both `dash0.com/origin` and `dash0Extensions.id` are set, they must be equal, or the document fails validation before anything is written. An origin that is a UUID is stored as the dashboard's id. `apply --since` deletes a dashboard at its `dash0.com/id`, or at its origin when the id is not found, and a dashboard with only a `dash0.com/id` that is not found at its inferred origin. When the file keeps the dashboard under the same `metadata.name` without a `dash0.com/id`, `apply` writes it at that inferred origin, so `--since` does not delete it there |
| `EphemeralDashboard` | Same as `Dashboard` | Shares its identifiers with `Dashboard` and `PersesDashboard`, and the API does not change the kind of an existing dashboard. Its inferred origin differs from that of a `Dashboard` with the same name |
| `PersesDashboard` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Follows the [routing rule](#routing-rule), as a dashboard |
| `CheckRule` | top-level `id`, then `labels["dash0.com/origin"]` | Follows the [routing rule](#routing-rule). A check rule keeps its labels at the top level, not under `metadata`. These labels are the labels of its alerts, so the CLI reads the origin from them but never sends it there. A document whose `id` and `dash0.com/origin` differ fails validation. An `id` that is not found creates the check rule at that id |
| `PrometheusRule` (alerting rules) | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Follows the [routing rule](#routing-rule) per alert. For a single-alert CRD, the labels are the alert's id and origin directly. For a CRD with two or more alerting rules, each alert derives its own id and origin from them (the label plus a slug of the alert's own composed name), see [Multi-alert PrometheusRule CRDs](#multi-alert-prometheusrule-crds). An alert whose id is not found is created at that id, and an alert whose id and origin differ fails validation |
| `PrometheusRule` (recording rules) | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Follows the [routing rule](#routing-rule). A CRD's recording rules are one asset |
| `SyntheticCheck` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Follows the [routing rule](#routing-rule) |
| `SLO` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | OpenSLO v1 document (`apiVersion: openslo.com/v1`). Follows the [routing rule](#routing-rule). SLO IDs are server-assigned (`slo_<ulid>`), so a hand-written document pins `dash0.com/origin`, or relies on the inferred origin. An exported SLO keeps its `dash0.com/id`, so reapplying a YAML downloaded from the Dash0 platform UI updates the SLO it came from. A `dash0.com/id` from another organization is not found, so the SLO is created by its origin, and the next apply updates the same SLO |
| `View` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Follows the [routing rule](#routing-rule) |
| `Dash0GenerativeAiEvaluation` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Eval (experimental). Follows the [routing rule](#routing-rule). `PUT /api/generative-ai-evaluations/{origin}` creates the eval when the origin is new, replaces it otherwise, and restores it when it was deleted. `metadata.name` is unique per dataset, so an eval that an earlier CLI version created by POST, at a server-assigned origin, makes the next apply fail with a name collision. Delete that eval, or set its origin in the document, to manage it with `apply` |
| `Dash0SpamFilter` (v1alpha1 and v1alpha2) | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Follows the [routing rule](#routing-rule). `apply --since` prints a warning before it deletes a spam filter identified by `dash0.com/id` alone, because a filter that an earlier CLI version created by POST has a server-assigned id that the delete misses. Use `dash0.com/origin` for spam filters you intend to manage with `--since` |
| `Dash0TimeSeriesAggregation` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Follows the [routing rule](#routing-rule). The body never carries the origin, because the API reads it from the URL path. Origins are unique per **organization** while each aggregation belongs to exactly one dataset, so you cannot apply one document with an explicit origin to two datasets. See [`apply`](#apply) |
| `Dash0SignalToMetrics` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Follows the [routing rule](#routing-rule). The body carries `dash0.com/id` only on a write at that id. As for time series aggregations, origins are unique per **organization** while each rule belongs to one dataset, so you cannot apply one document with an explicit origin to two datasets |
| `Dash0Sampling` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Follows the [routing rule](#routing-rule). IDs are unique across organizations, so an id that is not found is never written to; the rule is created by its origin instead. Origins are unique per **organization** while each rule belongs to one dataset, so you cannot apply one document with an explicit origin to two datasets |
| `Dash0NotificationChannel` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Organization-level. Follows the [routing rule](#routing-rule) |
| `Dash0Dataset` | `spec.slug`, or `metadata.labels["dash0.com/id"]` when `spec.slug` is absent (the dataset slug) | Organization-level. Follows the [routing rule](#routing-rule), with the slug as the id. The slug is required and cannot change after creation, so a document whose `dash0.com/origin` belongs to a dataset with another slug fails. Without `dash0.com/origin`, the inferred origin hashes the slug. `create` and `apply` create a dataset for a slug that does not exist yet, so a mistyped slug creates a new dataset; `datasets update` fails with "not found" instead. |
| `Dash0AwsMetricScrapeConfig` | `metadata.labels["dash0.com/id"]` (the AWS integration's id) | Organization-level. Does not follow the [routing rule](#routing-rule): every AWS integration has exactly one scrape config, so the integration id is required, and an unknown integration fails. `apply` always replaces the whole config (PUT). The first config of an integration sends `dash0.com/origin`, or the origin inferred from the integration id; later writes do not |
| `Dash0AwsLogGroupInstrumentationPolicy` | `metadata.labels["dash0.com/id"]` (the AWS integration's id) | Organization-level. Does not follow the [routing rule](#routing-rule): each AWS integration has at most one log-group policy, so the integration id is required. The read cannot tell an unknown integration from one without a policy, so a dry run or diff shows it as a create, and the write fails. `apply` creates or replaces the whole policy (PUT), and recreates a deleted one. The write is fenced by the revision the CLI read, so a policy changed since then fails instead of being overwritten. The first policy of an integration sends `dash0.com/origin`, or the origin inferred from the integration id; later writes do not. A document whose `dash0.com/origin` differs from the stored one fails, as for the other kinds |
| `DarkplaneRepositorySettings` | `metadata.labels["dash0.com/id"]` (the repository id), then `metadata.name` (the `owner/repo` slug) | Organization-level AutoMerge settings of a repository. Does not follow the [routing rule](#routing-rule): every repository AutoMerge observes has exactly one settings document and no origin, so an unknown repository fails. `apply` always replaces the whole spec (PUT) |
| `Dash0Skill` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Organization-level Agent0 custom skill. Follows the [routing rule](#routing-rule). The inferred origin comes from the skill name in the `SKILL.md` frontmatter, not from `metadata.name`. Use a `dash0-cli_` prefix in an explicit origin so Dash0 shows the skill as managed by the CLI. The skill name is unique per organization, so a skill that an earlier CLI version created by POST, at a server-assigned origin, makes the next apply fail with a name collision. Delete that skill, or set its origin in the document, to manage it with `apply` |
| `Dash0Team` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Organization-level. Follows the [routing rule](#routing-rule). An exported SSO/SCIM team keeps its `dash0.com/id`, so it updates at the id even though the teams endpoint cannot resolve its `saml://...` origin. `spec.members` accepts email addresses or internal member ids interchangeably |
| `Dash0TelemetryTransformationRule` | `metadata.labels["dash0.com/id"]`, then `metadata.labels["dash0.com/origin"]` | Follows the [routing rule](#routing-rule). IDs are server-assigned, so a hand-written document pins `dash0.com/origin` or relies on the inferred one. A PUT to the origin of a deleted rule restores it. The body never carries the origin or the id, because the path carries them |

The `dash0.com/id` label identifies an asset and is distinct from `dash0.com/origin`, which records the system of record (`dash0-cli`, `terraform`, `ui`, `operator`) and is the external identifier for some kinds.
Which of the two is the upsert key depends on the asset kind, and the split is not an exception list — it follows the shape of the underlying API.

For the kinds that follow the [routing rule](#routing-rule), `dash0.com/origin` is the key a create writes by, in the request path (for example `PUT /api/slos/{origin}`).

An update never sends an origin other than the stored one, so an `apply` never changes the owner of an asset that Terraform or the Kubernetes operator manages.
The kinds that follow the [routing rule](#routing-rule) read `dash0.com/id` first and `dash0.com/origin` second.
The deprecated `metadata.dash0Extensions.origin` field is never used as a key.

When `list -o yaml` or `get -o yaml` exports an existing asset, the server-assigned ID is rendered into the correct field, so the export-edit-reapply workflow round-trips through the identifier automatically.
For telemetry transformation rules, use `get`, not `list`, to preserve stored examples in this workflow.

#### Multi-alert PrometheusRule CRDs

A `PrometheusRule` CRD's `dash0.com/id` label is the CRD's own identifier, not one specific alert's.
For a single alerting rule, that label unambiguously names its one check rule, so it's used verbatim.
For two or more alerting rules, each one instead gets its own identifier: the CRD's label, plus `--`, plus a slug of that alert's own composed name (`<group name> - <alert name>`, lowercased, with every run of non-alphanumeric characters collapsed to a single hyphen).
For example, a CRD labeled `dash0.com/id: app-rules` with alerts `HighErrorRate` and `DiskFull` in a group named `test-group` reads check rules `app-rules--test-group-higherrorrate` and `app-rules--test-group-diskfull`.
A `dash0.com/origin` label is derived per alert the same way.
Each alert follows the [routing rule](#routing-rule): it updates the check rule at its id when that exists, and creates it at that id when it does not.
Without `dash0.com/origin`, each alert's inferred origin hashes the CRD's `metadata.name` and the alert's composed name, so it stays the same when the CRD gains or loses alerts.

This derivation exists because upsert is PUT (create-or-*replace*), and the CRD-level label is the only identifier a multi-alert CRD has to work with — reusing it verbatim for every alert would upsert them all to the exact same check rule, so only the last alert applied in document order would end up with a real check rule at all, silently losing every other one.
The derived id is stable across repeated applies of unchanged content (neither the CRD's label nor an unrenamed alert's composed name changes) and across reordering the CRD's rules (it depends on the alert's name, not its position), so upsert idempotency holds the same way it does for a single-alert CRD.
Renaming an alert changes its derived id, the same way `--since` already treats a renamed alert as a delete-and-recreate (see [`apply --since`](#apply---since-experimental)'s PrometheusRule CRD handling) — there is no separate, more stable identity for one alert within a CRD to fall back to.

> [!NOTE]
> If a multi-alert CRD with a `dash0.com/id` label was applied before this derivation existed, its literal `dash0.com/id` held whichever alert last applied under the old, colliding behavior.
> Re-applying that CRD now creates a fresh check rule per alert at each alert's own derived id, and leaves the old check rule at the literal `dash0.com/id` untouched — it becomes an orphaned duplicate.
> Delete it by hand (`dash0 check-rules delete <dash0.com/id>`) once the new per-alert check rules look correct.

### PrometheusRule annotation merge

A PrometheusRule document's top-level `metadata.annotations` are merged into each alerting rule's own annotations, key by key. A rule that sets the same key wins for that key only, and still inherits the rest.
Use this to define a common setting once instead of repeating it on every rule in a multi-rule CRD.
The recurring example is `dash0.com/notification-channel-ids`, whose value is a comma-separated list of notification channel ids (`dash0 notification-channels list` prints the available ids).
This applies to `check-rules create`, `apply`, and `check-rules update`, though `update` operates on a single check rule and rejects a CRD containing more than one.

Below, `CheckoutHighLatency` inherits the top-level channel and `CheckoutHighErrorRate` replaces it with its own:

```yaml
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: checkout-alerts
  annotations:
    dash0.com/notification-channel-ids: ded5721c-2bf0-4a10-ab33-511fef734b0f
spec:
  groups:
    - name: Alerting
      rules:
        - alert: CheckoutHighLatency
          expr: histogram_quantile(0.99, sum by (le) (rate(http_server_request_duration_seconds_bucket{service_name="checkout"}[5m]))) > 1
        - alert: CheckoutHighErrorRate
          expr: sum(rate(http_server_request_duration_seconds_count{service_name="checkout", http_response_status_code=~"5.."}[5m])) > 0.1
          annotations:
            dash0.com/notification-channel-ids: 56aaacb2-10c6-4cef-8aeb-d7c862ad863e
```

```bash
$ dash0 check-rules create -f checkout-alerts.yaml
Check rule "Alerting - CheckoutHighLatency" created
Check rule "Alerting - CheckoutHighErrorRate" created
```

`CheckoutHighLatency` declared no annotations of its own and still carries the top-level channel:

```bash
$ dash0 check-rules get a1b2c3d4-5678-90ab-cdef-1234567890ab -o yaml
annotations:
  dash0.com/notification-channel-ids: ded5721c-2bf0-4a10-ab33-511fef734b0f
enabled: true
expression: histogram_quantile(0.99, sum by (le) (rate(http_server_request_duration_seconds_bucket{service_name="checkout"}[5m])))
  > 1
id: a1b2c3d4-5678-90ab-cdef-1234567890ab
name: Alerting - CheckoutHighLatency
...
```

#### Annotations that control rule behavior

A few annotations configure how a rule evaluates rather than describing it:

| Annotation | Controls | Also accepted |
|---|---|---|
| `dash0-enabled` | whether the rule evaluates at all | |
| `dash0-threshold-critical` | the critical threshold | `threshold-critical` |
| `dash0-threshold-degraded` | the degraded threshold | `threshold-degraded` |
| `dash0.com/on-no-data` | what the rule reports when its query returns no data: `ignored` (the default), `degraded`, or `critical` | |

The `dash0-` annotations are unprefixed, unlike the `dash0.com/`-prefixed annotations above, so they are easy to mistake for ordinary metadata.
They inherit and override like any other annotation, so a value set at the top level reaches every rule that does not name its own.
Setting `dash0-enabled: "false"` there stops all of those rules from firing:

```yaml
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: checkout-defaults
  annotations:
    dash0-enabled: "false"
    dash0-threshold-critical: "5"
spec:
  groups:
    - name: Alerting
      rules:
        - alert: InheritsDisabled
          expr: up == 0
        - alert: OverridesToEnabled
          expr: up == 1
          annotations:
            dash0-enabled: "true"
            dash0-threshold-critical: "9"
```

The critical and degraded thresholds are two separate annotations, so a document can set one at the top level and a rule can set the other.
Both then apply to that rule.
Below, the rule inherits a critical threshold of 1000 milliseconds and sets a degraded threshold of 500 milliseconds:

```yaml
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: checkout-latency
  annotations:
    dash0-threshold-critical: "1000"
spec:
  groups:
    - name: Alerting
      rules:
        - alert: Checkout P99 Latency
          expr: histogram_quantile(0.99, sum by (le) (rate(http_server_request_duration_seconds_bucket{service_name="checkout"}[5m]))) * 1000 > $__threshold
          annotations:
            dash0-threshold-degraded: "500"
```

```bash
$ dash0 check-rules get c3d4e5f6-7890-12cd-ef01-345678901bcd -o yaml
id: c3d4e5f6-7890-12cd-ef01-345678901bcd
name: Alerting - Checkout P99 Latency
...
thresholds:
  degraded: 500
  failed: 1000
```

The check then reports critical above 1000 milliseconds, degraded between 500 and 1000 milliseconds, and healthy below 500 milliseconds.
A measurement that crosses both thresholds is reported as critical, never as both.

Dash0 evaluates the critical threshold first, so the critical value has to be the more severe one for the comparison used in the expression: the higher number for `>`, the lower number for `<`.
Swapping them in the rule above, to a critical threshold of 500 and a degraded threshold of 1000, reports critical from 500 milliseconds upwards and never reports degraded at all.

The prefixed and unprefixed spellings of a setting are different annotation keys, and the prefixed one wins wherever both are present.
That takes precedence over the rule-beats-document behavior above: a rule setting `threshold-critical` does not override a top-level `dash0-threshold-critical`.
The losing value is not discarded either, it stays on the check rule as an ordinary annotation, which is usually how you notice.
Use one spelling throughout a document.

By default, a check rule whose query returns no data produces no failed check.
Set `dash0.com/on-no-data` to `degraded` or `critical` to report a failed check instead, for example when a service stops sending telemetry.
The values are lowercase, and the Dash0 API rejects any other value.
See [No Data](https://dash0.com/docs/dash0/monitoring/alerting/alerting-model#no-data) for when Dash0 treats a query result as "no data".
Like the other annotations, a value set at the top level reaches every rule that does not name its own.
Below, `Checkout request rate` inherits `critical`, and `Checkout p99 latency` sets `degraded` for itself:

```yaml
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: checkout-no-data
  annotations:
    dash0.com/on-no-data: critical
spec:
  groups:
    - name: Alerting
      rules:
        - alert: Checkout request rate
          expr: sum(rate(http_server_request_duration_seconds_count{service_name="checkout"}[5m])) < $__threshold
          annotations:
            dash0-threshold-critical: "1"
        - alert: Checkout p99 latency
          expr: histogram_quantile(0.99, sum by (le) (rate(http_server_request_duration_seconds_bucket{service_name="checkout"}[5m]))) > $__threshold
          annotations:
            dash0-threshold-critical: "1"
            dash0.com/on-no-data: degraded
```

```bash
$ dash0 check-rules get d4e5f6a7-8901-23de-f012-456789012cde -o yaml
annotations:
  dash0.com/on-no-data: critical
...
name: Alerting - Checkout request rate
...
```

The setting only has an effect when the expression has a comparison at the top level, like the expressions above.
Do not set it on a query that only returns series while something is wrong, for example one that filters for failed requests: such a query returns no data whenever nothing fails, and the rule would report that as a failure.

### `telemetry-transformation-rules`

`telemetry-transformation-rules` manages dataset-scoped rules with no short top-level alias.
Preview and policy commands are out of scope.

The command uses the shared asset flags: `--dataset`, `--api-url`, `--auth-token`, and `-o`/`--output`, plus the operation-specific flags below.
Dataset resolution follows the common flag, environment, and profile precedence.
Human output defaults to `table`; agent mode defaults to `json`.

| Subcommand | Alias | Syntax |
|------------|-------|--------|
| `list` | `ls` | `dash0 telemetry-transformation-rules list` |
| `get` | | `dash0 telemetry-transformation-rules get <origin-or-id>` |
| `create` | `add` | `dash0 telemetry-transformation-rules create -f <file>` |
| `update` | | `dash0 telemetry-transformation-rules update [origin-or-id] -f <file>` |
| `delete` | `remove` | `dash0 telemetry-transformation-rules delete <origin-or-id>` |

| Flag | Short | Applies to | Description |
|------|-------|------------|-------------|
| `--output` | `-o` | All subcommands | Shared output flag; default `table`, or `json` in agent mode; list formats below |
| `--limit` | `-l` | `list` | Maximum number of results, default 50 |
| `--all` | `-a` | `list` | Return all results, ignoring the limit |
| `--skip-header` | | `list` | Omit the header from `table`, `wide`, and `csv` |
| `--label` | | `list` | Only list rules that carry this [label](#rule-labels); repeat to require several |
| `--file` | `-f` | `create`, `update` | Required YAML/JSON input path, or `-` for stdin |
| `--dry-run` | | `create`, `update` | Validate or show a replacement diff without writing |
| `--force` | | `delete` | Skip confirmation; tolerate a not-found response |

`list` supports `table`, `wide`, `csv`, `json`, and `yaml`.
Table output has `NAME`, `ID`, `SIGNAL`, and `ENABLED` columns; `wide` and CSV add `DATASET`, `ORIGIN`, and `LABELS`.
It deliberately omits stored `spec.examples`, including in JSON and YAML, so it is not a safe complete backup.
Single-rule `get -o yaml` or `get -o json` returns the full rule with its examples.
Do not feed a list export into a replacement unless deleting all stored examples is intentional.

Export one complete rule, including its examples:

```bash
dash0 telemetry-transformation-rules get dash0-cli_synthetic-log-normalization --dataset default -o yaml > transformation-rule.yaml
```

`create` follows the [routing rule](#routing-rule), as `apply` does: it updates the rule at `dash0.com/id` when that exists, and otherwise writes by `dash0.com/origin` or the inferred origin.
So a second `create` of the same file updates the rule instead of creating a duplicate.
A rule is never created by POST.
A create at the origin of a deleted rule restores it with its id.
Use `-f -` for stdin; `--dry-run` validates without writing.

```bash
dash0 telemetry-transformation-rules create -f transformation-rule.yaml --dry-run
```

`update` replaces an existing rule, not a patch and not a create.
If the positional argument is absent, the target is the file's `dash0.com/id`, or its `dash0.com/origin` when the id is not found, as for `apply`.
The CLI rejects path/body identifier mismatches rather than writing to a different rule.
It GETs the full rule before replacement PUT; an unknown rule returns 404 and never falls back to create.
GET does not return deleted rules, so use `create` or `apply`, not `update`, to restore a deleted rule.

```bash
dash0 telemetry-transformation-rules update -f transformation-rule.yaml
```

Replacement PUT preserves an explicitly supplied `metadata.annotations["dash0.com/updated-at"]` concurrency token.
If the file omits it, the CLI uses the token from the full-rule preflight GET.
A stale explicit token remains stale and the API rejects it with `superseded_version`; the CLI does not silently overwrite it with a fresh one.
Omitting `spec.examples` removes stored examples, because PUT replaces the whole rule.

Delete by origin or ID, using `--force` to skip confirmation:

```bash
dash0 telemetry-transformation-rules delete dash0-cli_synthetic-log-normalization --force
```

The document kind is `Dash0TelemetryTransformationRule`.
The current model has no `apiVersion` field; do not add one or require it.
Use `spec.transformations`, an ordered list of objects with `name` and `statements`, not the obsolete flat `spec.statements` field.
Transformations and their statements run in their listed order.

`spec.priority` accepts only `0`, `100`, `200`, `300`, or `400`, defaults to `200`, and runs lower values first.
Rules with the same priority sort by `metadata.name`, then creation time, then ID.
`spec.conditions` is a list of OTTL conditions combined with OR that gates all transformations of the rule.
The required fields are `kind`, `metadata.name`, `spec.enabled`, `spec.signal`, `spec.context`, and a non-empty `spec.transformations` list.
Every transformation requires a `name` and `statements`.

| `spec.signal` | Valid `spec.context` values |
|---------------|-----------------------------|
| `logs` | `resource`, `scope`, `log` |
| `traces` | `resource`, `scope`, `span`, `spanevent` |
| `metrics` | `resource`, `scope`, `metric`, `datapoint` |
| `profiles` | `resource`, `scope`, `profile` |

Each `spec.examples` entry has a `name` and an `otlp` object containing an OTLP/JSON export request for the rule's signal.
These objects can contain arbitrary nested OTLP objects and arrays, including resource and scope data.
There may be at most 10 examples, each at most 64 KiB of compact JSON, with at least 1 telemetry item.
Examples are stored configuration, not telemetry subject to telemetry retention; use synthetic data without secrets or personal information.

### `apply`

Apply asset definitions from a file, directory, or stdin.
If an asset already exists, matched by its kind-specific origin or ID, it is updated; otherwise it is created where that kind supports creation.

```bash
dash0 apply -f <file|directory> [--dry-run[=client|server]] [--since <ref> [--force] [--accept-non-ancestor-ref]]
```

| Flag | Short | Description |
|------|-------|-------------|
| `--file` | `-f` | Path to a YAML/JSON file, a directory, or `-` for stdin |
| `--dry-run` | | Apply nothing. `client`, the default for a bare `--dry-run`, validates locally; `server` also has Dash0 check every write |
| `--since` | | [experimental] Delete assets removed from `-f`'s contents since this git ref (requires `--experimental`/`-X`) |
| `--force` | | Skip the confirmation prompt for deletions triggered by `--since`; also accepts a non-ancestor `--since` ref |
| `--accept-non-ancestor-ref` | | Accept a non-ancestor `--since` ref on its own, without also skipping the per-deletion confirmation prompt |

For assets that are updated, a unified diff of the changes is shown.
Assets that are created show the standard creation message.
A document whose identifier belongs to a deleted asset brings that asset back.
It shows `restored`, followed by a diff of any other fields that changed.

When a directory is specified, all `.yaml` and `.yml` files are discovered recursively.
Hidden files and directories (starting with `.`) are skipped, except for the directory passed to `-f` itself — a dot-prefixed target (e.g. `-f .dash0-assets/`) is a deliberate choice and is scanned normally.
All documents are validated before any are applied.
If any document fails validation, no changes are made.

Supported `kind` values: `Dashboard`, `EphemeralDashboard`, `PersesDashboard`, `CheckRule`, `PrometheusRule`, `SyntheticCheck`, `SLO`, `View`, `Dash0SpamFilter`, `Dash0NotificationChannel`, `Dash0Dataset`, `Dash0Team`, `Dash0TimeSeriesAggregation`, `Dash0SignalToMetrics`, `Dash0Sampling`, `Dash0TelemetryTransformationRule`, `Dash0Skill`, `Dash0AwsMetricScrapeConfig`, `Dash0AwsLogGroupInstrumentationPolicy`, `Dash0GenerativeAiEvaluation`, `DarkplaneRepositorySettings`.
`Dash0AuthToken` is not supported yet and fails validation: the API returns a new token's secret only once, and `apply` has no safe place to deliver it.
Use [`auth-tokens create`](#auth-tokens-create-experimental) instead.
A single file may contain multiple documents separated by `---`.

For `Dash0SpamFilter`, the `apiVersion` field on the document selects the schema (`v1alpha1` or `v1alpha2`); a missing value defaults to `v1alpha1`.
An unknown value fails validation up front, before any document is applied.

For `PrometheusRule`, `apply` inspects each rule entry and dispatches by type.
Alerting rules (entries with `alert:`) are sent to the check-rule endpoint as one check rule per alert, named `<group name> - <alert name>` to match the Dash0 Kubernetes operator and the Terraform provider (see [PrometheusRule annotation merge](#prometheusrule-annotation-merge)).
Recording rules (entries with `record:`) are sent to the recording-rule endpoint as a single PrometheusRule CRD with the alerting rules removed.
A CRD that mixes both kinds is dispatched to both endpoints in a single apply.
A CRD that contains no alerting and no recording rules fails validation up front.

Two check rules in one run that resolve to the same ID, or without an ID to the same `dash0.com/origin`, fail validation up front, because only the last one applied would be kept.
This covers `CheckRule` documents and the per-alert IDs of `PrometheusRule` CRDs, in one file or across files.

`Dash0NotificationChannel` documents are dispatched to the organization-level notification-channels endpoint and are not associated with a dataset.
They follow the [routing rule](#routing-rule), so a document without an identifier is created by its inferred origin, and the next apply updates the same channel.
`spec.routing.assets` is API-managed: the API populates it as a back-reference when a check rule or synthetic check binds to the channel, and ignores any value supplied on write.
Exported definitions never carry the field (`get`/`list` omit it from `-o yaml`/`-o json` output).
The CLI warns when an applied document carries a non-empty `spec.routing.assets`.
To bind a check rule, set the `dash0.com/notification-channel-ids` annotation on the check rule; to bind a synthetic check, set `spec.notifications.channels` on the synthetic check.

`SLO` documents follow the [routing rule](#routing-rule): `dash0.com/id` first, then `dash0.com/origin`, never POST.
SLO IDs are assigned by the server (`slo_<ulid>`), so a hand-written SLO document pins `dash0.com/origin`, or relies on the inferred origin.
An SLO exported from the Dash0 platform UI keeps its `dash0.com/id`, so applying it again updates the SLO it came from.
An SLO exported from another organization has an id that is not found there, so the SLO is created by its origin, and the next apply updates the same SLO.

`Dash0GenerativeAiEvaluation` documents are evals, dispatched to the dataset-scoped generative AI evaluations endpoint.
They follow the [routing rule](#routing-rule), the same as `SLO` documents above.
`metadata.name` is unique per dataset, so an eval that an earlier CLI version created by POST, at a server-assigned origin, makes the next apply fail with a name collision until you delete that eval or set its origin in the document.
See [Eval documents](#eval-documents-experimental) for the fields the CLI removes before it writes and the fields that cannot change after create.

`Dash0Dataset` documents are dispatched to the organization-level datasets endpoint (not associated with a dataset).
The slug, in `spec.slug` or `metadata.labels["dash0.com/id"]`, is required: a document without it fails during the validation phase, before any document in the run is applied.
So does a document whose `apiVersion` is missing or not `dash0.com/v1alpha1`.
Two datasets with different slugs that would be created at the same `dash0.com/origin`, explicit or inferred, also fail validation, because a slug cannot change and the second write would fail after the first was applied.
They follow the [routing rule](#routing-rule), with the slug as the id: on hit the CLI updates the dataset at its slug, and on 404 it creates the dataset by its `dash0.com/origin`, or by the origin it infers from the slug.
Creating a dataset with the slug of a dataset deleted in the last 30 days restores that dataset: a view created in it before the delete is back after the create.
Only the creation time and the version reset, and the settings come from the request.
`apply` prints `created` for a restore, as it does for a new dataset.
`apply` applies `Dash0Dataset` documents before every other kind, whatever the file order, because the API rejects an asset whose dataset does not exist yet.
A dataset document has no telemetry filters: spam filters own them, and creating or updating a dataset never changes them.
`apply --since` deletes a dataset whose document was removed from git, like any other kind (see [`apply --since`](#apply---since-experimental)).

`Dash0Skill` documents are Agent0 custom skills, dispatched to the organization-level custom skills endpoint (not associated with a dataset).
A document without a `SKILL.md` file in `spec.files` fails during the validation phase.
They follow the [routing rule](#routing-rule): `dash0.com/id` first, then `dash0.com/origin`, never POST.
Without an origin, the CLI infers one from the skill name in the `SKILL.md` frontmatter, so renaming the skill there creates a new skill.
A skill that an earlier CLI version created by POST has a server-assigned origin, so applying the same document again fails with a name collision.
Find that skill's origin with `dash0 -X agent0 skills list -o wide`, set it as `dash0.com/origin` in the document, and apply again to update it, or delete that skill.
`apply` never sends `spec.source`, `metadata.annotations["dash0.com/enabled"]`, or the server-managed `metadata.name`, version, and timestamps, so a `get -o yaml` export applies as is.
`spec.permissions` is sent as written, `defaultEnabled` included; when it is absent, the stored grants stay unchanged.
The `admin` grant the server adds to every skill is left out of the request and the diff, unless it sets `defaultEnabled: false`.
A skill name already used by another skill, and a `defaultEnabled` the caller may not change, fail with an error that names the cause and the fix.

`Dash0Team` documents are dispatched to the organization-level teams endpoint (also not associated with a dataset).
They follow the [routing rule](#routing-rule): `dash0.com/id` first, then `dash0.com/origin`, never POST.
An exported SSO/SCIM-provisioned team keeps its `dash0.com/id`, so it updates at the id, even though the teams endpoint cannot resolve its `saml://...` origin.
A team exported from another organization has an id that is not found there, so the team is created by its origin.
`spec.members` accepts either email addresses (recommended for GitOps) or internal member ids; the server resolves emails during reconciliation and rejects unresolvable ones with a single 400 listing every offender.
Requires `--experimental`.

`Dash0TimeSeriesAggregation` documents are dispatched to the dataset-scoped time series aggregations endpoint.
They follow the [routing rule](#routing-rule), so a document without `dash0.com/origin` is created by its inferred origin.
Every call requires the organization admin role.
The CLI does not check the role before it starts, so a non-admin token fails partway through the apply instead of during validation.
In a directory that holds an aggregation next to other kinds, the run stops at the aggregation.
Whatever applied before it stays applied, and the CLI never attempts the kinds ordered after it.
Grant the admin role, or keep aggregations in their own `-f` target, so a role failure cannot half-apply the rest of the directory.

> [!IMPORTANT]
> Time series aggregation origins are unique per organization, while each aggregation belongs to exactly one dataset.
> You therefore cannot apply one document with an explicit origin to two datasets; see [Routing rule](#routing-rule).
> The second apply fails with `400 ... associated with a different dataset`, and the CLI adds a hint naming the organization-wide origin namespace.
> Use a distinct origin per dataset, for example `dash0-cli_http-server-request-duration-staging`.

`Dash0SignalToMetrics` documents are signal-to-metrics rules, dispatched to the dataset-scoped signal-to-metrics endpoint.
They follow the [routing rule](#routing-rule): `dash0.com/id` first, then `dash0.com/origin`, never POST.
A rule exported from another organization has an id that is not found there, so the rule is created by its origin, without the id, and the next apply updates the same rule.
Origins are unique per organization while each rule belongs to one dataset, as for time series aggregations.
The GET finds a rule whatever `--dataset` says, so the CLI compares the stored rule's dataset with `--dataset` before it writes.
Applying a document to a second dataset therefore fails with an error that names the rule's dataset, before anything is written, and `diff` reports the same error instead of "No differences".
Use a distinct origin per dataset.

`Dash0Sampling` documents are sampling rules, dispatched to the dataset-scoped sampling rules endpoint.
They follow the [routing rule](#routing-rule), the same as `Dash0SignalToMetrics` documents above.
A document without `spec.enabled` or `spec.conditions`, with more than 32 `ottl` and `error` conditions, or with `spec.rateLimit` on a rule whose conditions are all `probabilistic`, fails during the validation phase, before any document in the run is applied.
Origins and IDs are unique per organization while each rule belongs to one dataset.
The GET honors `--dataset`, so a rule stored in another dataset fails it with an error that names the cause, before anything is written, and `diff` reports the same error.
Every write requires the organization admin role, and a write that turns sampling on for the dataset prints a warning; see [Sampling rules](#sampling-rules).

`Dash0TelemetryTransformationRule` documents use the dataset-scoped telemetry transformation rules endpoint.
They follow the [routing rule](#routing-rule), and support multi-document files, `--dry-run`, and `--since`.
An update sends the stored `metadata.annotations["dash0.com/updated-at"]` and ignores the file's, so a file exported with `get` can be applied again after the rule changed.
Use `update -f` with an explicit token to fail with `superseded_version` when the rule changed since the export.
A create never sends `dash0.com/updated-at`.
The GET does not return deleted rules or rules in another dataset, so both are written as a create: the PUT restores a deleted rule at its origin, and fails with a conflict for an origin that belongs to another dataset.

Every replacement includes exactly the document's examples; missing `spec.examples` removes stored examples.
Use single-rule `get` exports when examples must survive, not `list` exports.
The [rule document format](#telemetry-transformation-rules) uses ordered named transformations and has no `apiVersion` field.

`Dash0AwsMetricScrapeConfig` documents replace the CloudWatch metric scrape config of the AWS integration named by `metadata.labels["dash0.com/id"]`.
They are organization-level: the integration decides the dataset, and `--dataset` is not sent.
These checks run during the validation phase, before any document in the run is applied:

- A document without `dash0.com/id` fails, because there is nothing to address it by.
- A missing or `null` `spec.namespaces` fails, because the API would read it as `[]` and stop all scraping.
  Write `namespaces: []` to stop scraping on purpose.
- An unknown field under `spec` fails, so a misspelled key is not silently dropped.
- A label or annotation that the API ignores prints a warning.
  The labels and annotations that `aws-metric-scrape-configs get -o yaml` exports are not warned about.

They do not follow the [routing rule](#routing-rule): the integration id is the only key, and an unknown integration fails, because the CLI cannot create an integration.
The first config of an integration sends `dash0.com/origin`, or the origin the CLI infers from the integration id.
Dash0 keeps the origin of the first writer until the config is cleared, and ignores it on later writes, so an update never sends it.
A document whose `dash0.com/origin` differs from the stored one fails, as for the other kinds.
`apply` prints `created` when the integration had no config before, and a diff otherwise.

`Dash0AwsLogGroupInstrumentationPolicy` documents create or replace the log-group instrumentation policy of the AWS integration named by `metadata.labels["dash0.com/id"]`.
They are organization-level: the integration decides the dataset, and `--dataset` is not sent.
These checks run during the validation phase, before any document in the run is applied:

- A document without `dash0.com/id`, or with one that is not a UUID, fails.
- A missing or `null` `spec.rules` fails, because the API would read it as `[]` and match no log group.
  Write `rules: []` for that on purpose.
- An unknown field under `spec`, an unsupported operator, or an `onNoLongerMatching` other than `keep` or `remove` fails.
- A label or annotation that the API ignores prints a warning.
  The labels and annotations that `aws-log-group-policies get -o yaml` exports are not warned about.

They do not follow the [routing rule](#routing-rule): the integration id is the only key.
The read cannot tell an unknown integration from one without a policy, so the plan, a dry run, and `diff` show it as a create; the write then fails with the integration not found.
The CLI sends the revision it read as `dash0.com/version`, so the write fails when the policy changed between that read and the write, and the printed diff is always the one written; re-run the command to read the policy again.
A `dash0.com/version` in the file is ignored, so the file still replaces changes made in the UI since it was exported.
The first policy of an integration, or the first after a delete, sends `dash0.com/origin`, or the origin the CLI infers from the integration id; an update never sends it.
A document whose `dash0.com/origin` differs from the stored one fails, as for the other kinds.
`apply` prints `created` when the integration had no policy or a deleted one, and a diff otherwise.

`DarkplaneRepositorySettings` documents replace the AutoMerge settings of a repository, as [`automerge settings update`](#automerge-settings-update-experimental) does.
The repository is the one in `metadata.labels["dash0.com/id"]`, or else the `owner/repo` slug in `metadata.name`.
They are organization-level, so `--dataset` is not sent, and `apply` accepts them without `--experimental`.
These checks run during the validation phase, before any document in the run is applied:

- A document with neither `dash0.com/id` nor `metadata.name` fails, because it names no repository.
- A missing `botMode`, `triggerMode`, `waitForChecks`, `softThreshold`, or `softRiskCriteria` fails, because the write replaces the whole spec.
- An unknown field under `spec` fails, so a misspelled key is not silently dropped.
- A label or annotation that the API ignores prints a warning.

A repository that AutoMerge does not observe fails, because the CLI cannot add one.
A document without `spec.pathRules` fails when the repository has `protected` path rules, since the write would remove them; set `pathRules: []` to remove every path rule on purpose.
An exported `dash0.com/version` label makes the write fail when someone changed the settings since that version.
`apply` prints a diff of the spec, or `no changes`.

> [!NOTE]
> The `-f` flag accepts a single path.
> Do not use shell glob patterns like `-f assets/*` — the shell expands the glob into multiple arguments and only the first file is passed to `-f`.
> Use `-f assets/` (the directory) instead.

Apply a single file:

```bash
$ dash0 apply -f dashboard.yaml
Dashboard "Production Overview" (a1b2c3d4-...) created
```

Apply a directory recursively.
Each line is prefixed with the file's path relative to `-f`'s own target, not the shell's current directory — a nested `assets/dashboards/dashboard.yaml` would print as `dashboards/dashboard.yaml` here:

```bash
$ dash0 apply -f assets/
dashboard.yaml: Dashboard "Production Overview" (a1b2c3d4-...) created
rule.yaml: Check rule "High Error Rate" (b2c3d4e5-...) updated
...
```

Apply from stdin (the `cat … | dash0 apply -f -` pipeline counts as one command):

```bash
$ cat assets.yaml | dash0 apply -f -
Dashboard "Production Overview" (a1b2c3d4-...) created
...
```

Dry-run validation:

```bash
$ dash0 apply -f assets.yaml --dry-run
Dry run: 1 document validated
  * Apply Dashboard "Production Overview" (a1b2c3d4-5678-90ab-cdef-1234567890ab)
```

`--dry-run` and `--dry-run=client` validate the documents locally and send nothing to Dash0.
They cannot catch what only Dash0 checks, such as permissions, limits, conflicts with stored assets, and annotation templates.

`--dry-run=server` also sends every write to Dash0 as a dry run: Dash0 runs every check of the write, answers with what the write would return, and stores nothing.
Every document Dash0 rejects is reported, not only the first, and the command fails:

```bash
$ dash0 apply -f alerts/ --dry-run=server
alerts/disk.yaml: Check rule "Disk almost full" would be created
Error: dry run: Dash0 rejected 1 document:
alerts/edge.yaml:1 (CheckRule): invalid request (status: 400):
  template: description:1: undefined variable "$annotations"
```

Check rules (including the alerting and recording rules of a PrometheusRule), dashboards, views, synthetic checks, notification channels, signal-to-metrics rules, SLOs, sampling rules, time series aggregations, spam filters, telemetry transformation rules, datasets, teams, Agent0 skills, evals, AWS metric scrape configs and AWS log-group policies have a server dry run.
AutoMerge settings (`DarkplaneRepositorySettings`) have none yet: they are validated locally only, with a warning, and no write is sent for them.
When the run creates the dataset its assets go to (`--dataset`), or Dash0 rejects that dataset, those assets are validated locally only too, because Dash0 can check them only once the dataset exists.
An error that is not about a document, such as an expired token, a rate limit, a server or network error, stops the dry run at the first document it hits.
In agent mode, the JSON plan lists every document with a pending change, an `error` (rejected) or a `warning` (validated locally only).
`--dry-run=server` cannot be combined with `--since` yet.

#### `apply --since` (experimental)

`--since <ref>` turns `apply` into a full GitOps sync, not just create/update: it additionally deletes any asset whose definition existed in `-f`'s scanned scope at `<ref>` but is no longer present in the current contents.
`<ref>` accepts any revision expression `git` itself accepts — a commit SHA, a branch or tag name, or a relative expression like `HEAD~1` — and `-f`'s target must be inside a git repository (a single file or a directory both work).

Deletion detection is by identifier — the asset's `dash0.com/id` or `dash0.com/origin`, per the [asset identifiers table](#asset-identifiers-and-idempotent-upsert), or the [inferred origin](#routing-rule) of a document without either — never by file path, so moving or renaming a file within the scanned scope is not a deletion.
`--since` requires `--experimental`/`-X`.
`apply` itself is not gated: every other flag, including `--dry-run`, is completely unaffected when `--since` is not passed.

Preview a `--since` deletion without applying anything.
The deletion is merged into the same per-file `--dry-run` listing used for creates and updates, sorted by identifier within each file:

```bash
$ dash0 --experimental apply -f dashboards/ --since HEAD~1 --dry-run
Dry run: 1 document from 1 file validated; 1 deletion pending due to --since 'HEAD~1'
  keep.yaml
    * Apply Dashboard "Production Overview" (a1b2c3d4-5678-90ab-cdef-1234567890ab)
  removed.yaml
    * Delete Dashboard "Old Dashboard" (b2c3d4e5-6789-01bc-def0-234567890abc)
```

A deleted asset's name is resolved by reading its content from git history at `<ref>`; if that lookup fails, `<name>` is shown as a placeholder instead.
In agent mode, `--dry-run` reports the same information as JSON: an array of `{path, changes: [{op, kind, name, originOrId, since}]}`, `op` being `"apply"` or `"delete"`, `kind` the asset's display kind (e.g. `"View"`, `"Dashboard"`), and `since` the `--since` ref that determined the change (present only for `op: "delete"`, since an `"apply"` row comes from `-f`'s current contents, not from any ref).

Apply for real, deleting assets removed since `<ref>`.
Each deletion prompts for confirmation, the same as a standalone `<kind> delete`:

```bash
$ dash0 --experimental apply -f dashboards/ --since HEAD~1
keep.yaml: Dashboard "Production Overview" (a1b2c3d4-...) created
Are you sure you want to delete Dashboard "Old Dashboard" (b2c3d4e5-...), removed since --since ref? [y/N]: y
Dashboard "Old Dashboard" (b2c3d4e5-...) deleted
```

Skip the confirmation prompt (for CI/CD and agent-driven pipelines, where there is no terminal to answer it):

```bash
dash0 --experimental apply -f dashboards/ --since HEAD~1 --force
```

If an asset `--since` planned to delete is already gone by the time the confirmed deletion runs — someone deleted it directly in the Dash0 UI, for example — that is treated as the desired end state already reached, regardless of `--force`.
This is unconditional (unlike a standalone `<kind> delete`, whose own `--force` flag gates the same idempotent-404 tolerance): `--since`'s job is reconciling Dash0 to match git across a whole scanned scope, and one asset a concurrent change already removed matching that goal is not a reason to fail the run, confirmed or not.
`--force` still controls only whether the confirmation prompt itself is skipped:

```bash
$ dash0 --experimental apply -f dashboards/ --since HEAD~1
keep.yaml: Dashboard "Production Overview" (a1b2c3d4-...) created
Are you sure you want to delete Dashboard "Old Dashboard" (b2c3d4e5-...), removed since --since ref? [y/N]: y
Dashboard "Old Dashboard" was already deleted
$ echo $?
0
```

Declining a deletion does not stop the rest of the run — creates and updates for the surviving documents still go through — but the command exits non-zero, since the sync's desired end state ("this asset is gone, matching git") was not reached:

```bash
$ dash0 --experimental apply -f dashboards/ --since HEAD~1
keep.yaml: Dashboard "Production Overview" (a1b2c3d4-...) created
Are you sure you want to delete Dashboard "Old Dashboard" (b2c3d4e5-...), removed since --since ref? [y/N]: n
Dashboard "Old Dashboard" (b2c3d4e5-...): deletion declined
$ echo $?
1
```

Two `--since` values get a dedicated, CI-agnostic error message instead of a generic git-resolution failure, since both are common results of imperfect GitHub Actions wiring rather than a typo'd ref:

- The empty string (`--since ""`) — the value a quoted `--since "${{ github.event.before }}"` interpolates to on trigger types that don't define `before` (e.g. `workflow_dispatch`, `schedule`).
- Git's all-zeros SHA sentinel (`0000000000000000000000000000000000000000`) — the value GitHub gives `github.event.before` on a branch's first push.

Both errors recommend skipping `--since` for that invocation, or passing an explicit ref.

A ref written as `<base>~N` or `<base>^N` (including the bare `<base>~`/`<base>^` shorthand for `N=1`) whose base resolves fine, but whose own history has fewer than `N+1` commits — `--since HEAD~1` against a fresh, single-commit repository, for example, the first thing many people try when setting up a test or demo repository for `--since` — names that specifically, rather than suggesting a typo or a too-shallow clone:

```bash
$ dash0 --experimental apply -f dashboards/ --since HEAD~1 --dry-run
Error: --since 'HEAD~1' could not be resolved: "HEAD" has only 1 commit of history, not enough for "HEAD~1" to resolve 1 commit further back
Hint: pass a ref that exists this far back in the repository's history, or skip --since for this invocation
```

Any other unresolvable ref (a genuine typo, a too-shallow clone) still surfaces the generic suggestion instead, since git's own error text for those cases doesn't distinguish the reason on its own:

```bash
$ dash0 --experimental apply -f dashboards/ --since bogus-ref --dry-run
Error: --since 'bogus-ref' could not be resolved
Hint: check the ref for a typo; if this is a shallow clone (actions/checkout defaults to fetch-depth: 1), re-run the checkout with fetch-depth: 0 so the ref's history is available
```

`-f`'s target not being inside a git repository at all gets a direct, single-sentence error rather than git's own nested plumbing failure:

```bash
$ dash0 --experimental apply -f /tmp/assets/ --since HEAD~1 --dry-run
Error: --since 'HEAD~1' requires /tmp/assets/ to be inside a git repository, but it is not (no .git found there or in any parent directory)
Hint: point -f at a path inside the repository that tracks these assets, or drop --since to apply without deletion detection
```

A `--since` ref that resolves to a real commit but is not an ancestor of the current commit — the result of a force-push or history rewrite on the tracked branch — prints a warning naming the likely cause, then goes through the same per-asset confirmation as any other deletion.
It does not hard-fail, so a legitimate force-push still has a recovery path:

```bash
$ dash0 --experimental apply -f dashboards/ --since <orphaned-sha> --force
warning: --since '<orphaned-sha>' is not an ancestor of HEAD (likely a force-push or history rewrite); deletion detection may be inaccurate
keep.yaml: Dashboard "Production Overview" (a1b2c3d4-...) created
Dashboard "Old Dashboard" (b2c3d4e5-...) deleted
```

`--force` accepts the doubtful ref and skips every per-asset deletion confirmation together, since it always meant "run unattended" end to end.
These are two separate decisions, though: accepting a ref that might be from a force-push is not the same as wanting no further prompts at all.
`--accept-non-ancestor-ref` answers only the first one, leaving the per-asset confirmation in place:

```bash
$ dash0 --experimental apply -f dashboards/ --since <orphaned-sha> --accept-non-ancestor-ref
warning: --since '<orphaned-sha>' is not an ancestor of HEAD (likely a force-push or history rewrite); deletion detection may be inaccurate
keep.yaml: Dashboard "Production Overview" (a1b2c3d4-...) created
Are you sure you want to delete Dashboard "Old Dashboard" (b2c3d4e5-...), removed since --since ref? [y/N]: y
Dashboard "Old Dashboard" (b2c3d4e5-...) deleted
```

A removed view, check rule, synthetic check, SLO, eval, signal-to-metrics rule, sampling rule, or Agent0 skill document is deleted where `apply` wrote it, as for the other kinds that follow the [routing rule](#routing-rule): at its `dash0.com/id`, or at its `dash0.com/origin` or inferred origin when the id is not found.
A removed check rule with an `id` is always deleted at that id, because `apply` creates a check rule whose id is not found at that id.
Each uses the same API call as its `delete` command.
For an SLO, eval, signal-to-metrics rule, or sampling rule identified by `dash0.com/id` alone, `--since` prints a warning, because one that an earlier CLI version created by POST sits at a server-assigned id that the delete misses.

A `Dash0Dataset` document removed since `<ref>` deletes the dataset, like any other kind, with the same API call as `datasets delete`.
`--since` deletes a removed dataset after every other removed asset, because the API ignores an asset delete in a dataset that is already deleted.
The delete is a 30-day soft delete.
The dataset's evaluators pause at once.
Applying the same slug again within 30 days restores the dataset, and the restore also brings back assets made in the UI.
After 30 days, Dash0 removes the dataset and its dashboards, check rules, synthetic checks, and views.
Telemetry is removed as its retention expires, not by the delete.

In agent mode (`--agent-mode` or `DASH0_AGENT_MODE=1`), a `--since` run that would delete a dataset requires an explicit `--force`, as `datasets delete` does.
Without it, the run refuses with an error before it applies anything.
A dataset that is already gone counts as deleted, and a removed dataset document with no slug fails the "no identifier" check below, like any other kind.

A `Dash0AwsMetricScrapeConfig` document removed since `<ref>` clears the integration's scrape config, with the same API call as `aws-metric-scrape-configs delete`.
Dash0 stops scraping CloudWatch metrics for that integration, and the integration itself is kept.

A `Dash0AwsLogGroupInstrumentationPolicy` document removed since `<ref>` deletes the integration's policy with the `keep` disposition: the log groups it forwards keep forwarding.
A policy that is already deleted with `keep` is deleted with `keep` again, which restarts a cleanup that failed to start; one deleted with `remove` is left alone, so the `remove` stays in effect.
Removing forwarding needs explicit consent, which only [`aws-log-group-policies delete --remove-forwarding`](#aws-log-group-policies-delete-experimental) gives.

A `DarkplaneRepositorySettings` document removed since `<ref>` resets the repository's AutoMerge settings to the defaults and prints `cleared`.
The repository and its earlier settings versions are kept.
`--since` finds the document by its `dash0.com/id` label, or by its `metadata.name` slug when it has no label, and matches slugs case-insensitively. A file that only switches between the slug and the id label, or only changes the case of the slug, still names the same repository and is not reset. A slug AutoMerge no longer observes counts as already reset.

A removed `Dash0Sampling` document's delete is permanent, and deleting the last enabled rule of a dataset turns sampling off.
In agent mode, a `--since` run that would delete a sampling rule requires an explicit `--force`, as `sampling-rules delete` does, and otherwise refuses before it applies anything.

A `Dash0Team` document removed since `<ref>` deletes the team at its `dash0.com/id`, or, when the id is not found, at its `dash0.com/origin` or its inferred origin, with the same API call as `teams delete`.
`--since` warns before it deletes a team identified by `dash0.com/id` alone, because a team that an earlier CLI version created by POST sits at a server-assigned ID that the delete misses.

A removed document without `dash0.com/id` or `dash0.com/origin` is deleted at the origin `apply` inferred for it, from its kind, its `metadata.name` at `<ref>`, and the dataset of the run:

```bash
$ dash0 --experimental apply -f views/ --since HEAD~1 --force
View "Checkout errors" (dash0-cli_3f2a9c0e5d7b41a8b6e1c2d4f5a6b7c8) deleted
```

`--since` reads the inferred origin before it deletes there, because several delete endpoints report success for an asset that does not exist.
When nothing is there, it prints a warning and deletes nothing, for example for an asset that an earlier dash0 version created at a server-assigned origin, or one applied with another dataset.
`--dry-run` never reads from Dash0, so it still lists that deletion; use [`diff --since`](#diff-experimental) to see only the deletions `apply` makes.

When the current files hold a document of the same kind and `metadata.name` with only a `dash0.com/id`, `--since` does not delete at the inferred origin, because `apply` writes that document there when its id is not found.

`--since` also does not delete at an inferred origin that a document anywhere else in the repository still writes for the dataset of the run, and prints a warning that names that document.
For this check, `--since` reads the YAML files outside `-f` that git tracks or does not ignore, including files in dot directories, but only when the plan has a deletion at an inferred origin.
The dataset a directory was applied with is not recorded in git, so a document moved to a directory applied with another dataset gets the same inferred origin, and deleting there would remove the asset the moved document still declares:

```bash
$ dash0 --experimental apply -f old/ --since HEAD~1 --dataset staging --force
warning: --since does not delete View dash0-cli_3f2a9c0e5d7b41a8b6e1c2d4f5a6b7c8: new/view.yaml still declares it in dataset "staging"; if that document was moved to a directory applied with another dataset, delete the old asset in its own dataset
```

Run `--since` with the dataset the removed document was applied to, and delete the old asset in that dataset by hand.

A dataset without a slug, and an AWS metric scrape config or log-group policy without `dash0.com/id`, have no inferred origin.
A removed document of these kinds that carried no identifier at `<ref>` fails the entire `--since` run before creating, updating, or deleting anything, since there is no reliable way to know which live asset (if any) it corresponds to.

```bash
$ dash0 --experimental apply -f datasets/ --since HEAD~1
Error: --since 'HEAD~1' found 1 document deleted with no identifier its kind is upserted by, so deletion cannot be determined reliably:
  removed.yaml
Hint: without a stable identifier there is no way to tell which live asset each document was; delete these assets directly in Dash0, or skip --since for this invocation
```

For a `PrometheusRule` CRD, identity is CRD-level: removing one alerting rule while others remain in the same CRD is detected too, resolved by its composed check-rule name (`<group name> - <alert name>`) rather than by the CRD's shared identifier, since there is no per-alert id to delete by:

```bash
$ dash0 --experimental apply -f rules/ --since HEAD~1 --force
alerts.yaml: PrometheusRule "service-alerts" (c3d4e5f6-...) created
Check rule "service-alerts - HighLatency" deleted
```

Removing the whole CRD (the file or document disappears entirely, rather than one alert within it) deletes every alerting rule the CRD had, plus its recording rule if it had one — for a [multi-alert CRD](#multi-alert-prometheusrule-crds), that means one delete call per alert's own derived id, not one call against the CRD's literal `dash0.com/id` label, since that label alone was never each alert's real check-rule id to begin with.
Each alert and the recording rule are deleted where `apply` wrote them.
An alert with an id is deleted at that id, found or not, and the recording rule at its id, or at its origin or inferred origin when the id is not found.

The `--dry-run` preview and `diff --since` list one deletion per alert, at its derived id, plus a `Delete Recording rule` line when the CRD had recording rules:

```bash
$ dash0 --experimental apply -f rules/ --since HEAD~1 --dry-run
Dry run: 0 documents from 0 files validated; 2 deletions pending due to --since 'HEAD~1'
  alerts.yaml
    * Delete Check rule "service-alerts - HighErrorRate" (app-rules--service-alerts-higherrorrate)
    * Delete Check rule "service-alerts - HighLatency" (app-rules--service-alerts-highlatency)
```

The run itself prints one line for the whole CRD:

```bash
$ dash0 --experimental apply -f rules/ --since HEAD~1 --force
PrometheusRule "service-alerts" (app-rules) deleted
```

Recording rules get the symmetric treatment, but at CRD granularity rather than per-record: Dash0 models a CRD's recording rules as a single server-side resource, not one per `record:` entry, so there is no per-record id to delete by the way there is a per-alert composed name.
Removing the last `record:` entry from a CRD that keeps at least one `alert:` entry (so the CRD's own identifier survives) is detected as a deletion of that recording rule, even though the surviving alerting rule is only ever a plain update:

```bash
$ dash0 --experimental apply -f rules/ --since HEAD~1 --force
rules.yaml: PrometheusRule "app-rules" (c3d4e5f6-...) updated
Recording rule "app-rules" (c3d4e5f6-...) deleted
```

When every asset definition under `-f`'s target has been deleted, `--since` still detects and reports every one of them, rather than failing outright.
This holds whether the target directory survives (now empty of `.yaml`/`.yml` files) or was removed entirely along with its files (e.g. `rm -rf dashboards/`) — both count as "nothing currently there," so every asset found at `<ref>` becomes a deletion candidate:

```bash
$ dash0 --experimental apply -f dashboards/ --since HEAD~1 --dry-run
Dry run: 0 documents from 0 files validated; 2 deletions pending due to --since 'HEAD~1'
  dashboard-a.yaml
    * Delete Dashboard "Dashboard A" (dash-a)
  view-b.yaml
    * Delete View "View B" (view-b)
```

Without `--since`, an empty or missing `-f` target is a plain usage error instead — `apply` on its own has nothing to fall back to when there is nothing to apply, so it fails fast rather than silently doing nothing.
`--since` changes this because "everything under this target was deleted" is itself the meaningful, actionable outcome it exists to detect.

`--since` needs a real `git` binary on `PATH`.
It is unavailable from the `ghcr.io/dash0hq/cli` Docker image, which is built `FROM scratch` and has no shell or other tools installed.

##### Using `--since` from a GitHub Actions workflow

Quote the interpolated ref and gate the whole step on the event actually providing a usable value, so an unquoted expansion or an undefined `before` never reaches `dash0` as an ambiguous or wrong ref:

```yaml
- name: Sync deletions since the last push
  if: github.event.before != '0000000000000000000000000000000000000000'
  run: dash0 --experimental apply -f dashboards/ --since "${{ github.event.before }}" --force
```

`fetch-depth: 0` (or a depth covering `github.event.before`) is required on the preceding `actions/checkout` step — a shallow clone makes `<ref>` unresolvable, which `--since` treats as a plain error, not a fallback.

### `diff` (experimental)

Preview what `apply` would do to a file, directory, or stdin, without creating, updating, or deleting anything.
Requires `--experimental`/`-X`.

```bash
dash0 --experimental diff -f <file|directory> [--since <ref>]
```

| Flag | Short | Description |
|------|-------|-------------|
| `--file` | `-f` | Path to a YAML/JSON file, a directory, or `-` for stdin |
| `--since` | | Also preview deletions: assets removed from `-f`'s contents since this git ref |

Unlike `apply --dry-run`, `diff` fetches each document's current state from Dash0 first, at the key `apply` writes it at, so it can tell a create from an update accurately — `--dry-run=client` is local-only and cannot make that distinction.
For an update, `diff` prints a unified diff between the fetched state and the local definition, identical in format to `dashboards update`'s own diff output.
A document without `dash0.com/id` or `dash0.com/origin` is read at its [inferred origin](#routing-rule), so an asset that `apply` already wrote there shows as an update, or as no change.
A document that matches no existing asset is reported as a create.
An asset that exists but is soft-deleted is also reported as a create, since `apply` restores it.

A document in a dataset that a `Dash0Dataset` document in the same run creates is reported as a create too, because `apply` applies datasets first.
The API denies the read of such a document, so `diff` shows it as a create without its stored state, and prints a warning for it on stderr.
With a token that can only see some datasets, `diff` cannot tell a dataset that does not exist from one the token cannot see, so it can report both the dataset and its assets as creates.

The comparison is semantic, not a raw text diff.
Key order, duration formatting (`2m` and `2m0s` are the same value), int-vs-float differences between YAML and JSON, and API-populated defaults absent from the local document never count as a change.
Slice order is ignored only for fields that are sets, such as `spec.permissions`, notification channels, and synthetic check locations; reordering any other list, such as `spec.filter`, is a change.
For check rules, `dash0-enabled: "true"` is treated as absent, because the Prometheus YAML conversion omits that default.
A threshold of `0` is a value, not a default, because the expression reads it through `$__threshold`, so a stored `0` that the local document leaves out, or sets on the other tier, is a change.
For datasets, a `spec` field left out of the file keeps its stored value, so it does not show as removed.
For teams, stored member ids are compared as email addresses, so a file that lists emails matches.
For SLOs, the read-only annotations `dash0.com/built-in-alert-enabled` and `dash0.com/window-start` never count as a change.
Fields the API adds on write, such as the `dash0.com/source` label, the `dash0.com/enabled: "true"` annotation, and a check rule's default `enabled` and `interval`, do not count as a change when the local document leaves them out.
A real change next to an ignored reorder may still show that reorder in the printed diff, but the comparison never reports a false "no differences".

A notification channel's `spec.frequency`, a time series aggregation's `spec.priority` and `spec.gaugeAggregation`, and a gauge signal-to-metrics rule's `spec.output.gaugeAggregation` go back to their defaults, `10m0s`, `2`, `last`, and `last`, when the local document leaves them out.
`diff` therefore shows a stored value that differs from the default as a change to the default, and a stored default as no change.
A grant in an Agent0 skill's `spec.permissions` that leaves out `defaultEnabled` keeps its stored value, so that is not a change either.

All documents are fetched before anything is printed.
If any single fetch fails for a reason other than the asset simply not existing yet — an auth failure, a 5xx, a network error — the entire preview is aborted and nothing is printed, so a partial, misleading report is never shown.

`--since <ref>` previews deletions the same way `apply --since` computes them (see [`apply --since`](#apply---since-experimental) for the full identity/ref-resolution semantics) — by identifier, using local git history — but never deletes anything, regardless of confirmation.
A non-ancestor `--since` ref prints the same warning `apply` does, then still computes and shows the plan: `diff` never mutates, so there is nothing to confirm before proceeding.
A removed document without `dash0.com/id` or `dash0.com/origin` is listed as a deletion at its inferred origin, as `apply --since` deletes it.
`diff` reads the inferred origin first, as `apply --since` does, so when nothing is there it prints the same warning and does not list the deletion.
When a document elsewhere in the repository still writes that inferred origin, `diff --since` leaves it out and prints the same warning as `apply --since`.
A removed dataset without a slug, or AWS metric scrape config or log-group policy without `dash0.com/id`, still fails the whole command before any plan is reported, matching `apply --since`'s posture.
A check rule that `-f`'s current contents still declare is not listed as a deletion, because `apply --since` skips it.
When every asset definition under `-f`'s target was deleted, whether the directory is now empty or was removed, `diff --since` lists every deletion, the same as `apply --since`.

**Exit code** is a deliberate three-way exception to this CLI's uniform 0/1 convention, modeled on `kubectl diff`:

| Exit code | Meaning |
|-----------|---------|
| `0` | No differences — the live state already matches `-f`'s contents |
| `1` | Differences are pending (creates, updates, or deletions) |
| `2` | A genuine error (bad `--since` ref, unreachable API, and so on) |

A naive CI step that only checks for a non-zero exit code fails on the routine "changes pending" case — branch explicitly on the exit code, or treat `1` as a signal rather than a failure.

Preview a directory with a pending create and update:

```bash
$ dash0 --experimental diff -f dashboards/
existing.yaml
--- Dashboard (before)
+++ Dashboard (after)
@@ -2,7 +2,7 @@
 spec:
   display:
-    name: Old Name
+    name: New Name
new.yaml
  Create Dashboard "New Dashboard"
$ echo $?
1
```

Each file header is the path relative to `-f`'s target, as in `apply`, and files are listed in sorted order.

Preview with no pending differences.
Each unchanged asset gets a `no changes` line, then the summary line:

```bash
$ dash0 --experimental diff -f dashboard.yaml
Dashboard "Production Overview": no changes
No differences
$ echo $?
0
```

Preview deletions alongside creates and updates:

```bash
$ dash0 --experimental diff -f dashboards/ --since HEAD~1
keep.yaml
  Create Dashboard "Production Overview"
removed.yaml
  Delete Dashboard "Old Dashboard" (b2c3d4e5-...)
$ echo $?
1
```

A genuine error aborts before any plan is printed:

```bash
$ dash0 --experimental diff -f dashboards/ --since totally-bogus-ref
Error: --since 'totally-bogus-ref' could not be resolved
Hint: check the ref for a typo; if this is a shallow clone (actions/checkout defaults to fetch-depth: 1), re-run the checkout with fetch-depth: 0 so the ref's history is available
$ echo $?
2
```

In agent mode, `diff` reports the same information as JSON: an array of `{path, changes: [{op, kind, name, originOrId, since}]}`, `op` being `"create"`, `"update"`, or `"delete"` — the same shape `apply --dry-run --agent-mode` uses, except `diff` distinguishes `"create"` from `"update"` since that is the entire point of a pre-flight preview.
`since` is set only on `"delete"` changes and names the `--since` ref the deletion was derived from.
An unchanged asset is left out of the JSON output, while the human-readable output lists it with a `no changes` line.
A file whose assets are all unchanged is left out too, so a run with no differences prints `[]`.

`diff` needs a real `git` binary on `PATH` for `--since`, same as `apply --since`.
It is unavailable from the `ghcr.io/dash0hq/cli` Docker image, which is built `FROM scratch` and has no shell or other tools installed.

### Asset YAML formats

Dashboard:

```yaml
apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: production-overview
  labels:
    dash0.com/origin: dash0-cli_production-overview
spec:
  display:
    name: Production Overview
```

For models that define `apiVersion`, pinning it on user-authored files is a defense against silent migrations: today the server infers the default version when the field is omitted, but the same document with an explicit `apiVersion` will keep the same shape when a future default changes.
`Dash0TelemetryTransformationRule` has no `apiVersion` field in the current model.

The user-defined identifier lives in `metadata.labels["dash0.com/origin"]`; files that set `metadata.dash0Extensions.id` instead keep working (see [asset identifiers](#asset-identifiers-and-idempotent-upsert)).
`metadata.name` is the CRD-style metadata name and is independent of `spec.display.name`, which is the title shown in the UI.
A document with no identifier is written at an origin the CLI infers from its kind, `metadata.name`, and dataset (see [routing rule](#routing-rule)), so renaming `metadata.name` moves it to a new dashboard; set `dash0.com/origin` to keep it across a rename.

PersesDashboard (Perses CRD, converted to a Dashboard on import):

```yaml
apiVersion: perses.dev/v1alpha1
kind: PersesDashboard
metadata:
  name: my-perses-dashboard
  labels:
    dash0.com/id: a1b2c3d4-5678-90ab-cdef-1234567890ab
spec:
  display:
    name: My Perses Dashboard
  duration: 5m
  panels: {}
```

For PersesDashboards the user-defined identifier is the `dash0.com/id` metadata label (see [asset identifiers](#asset-identifiers-and-idempotent-upsert)).

EphemeralDashboard (a Dashboard that Dash0 deletes once `spec.ttl` has passed since its latest write):

```yaml
kind: EphemeralDashboard
metadata:
  name: production-overview-preview
  dash0Extensions:
    id: production-overview-preview
spec:
  ttl: 1d
  display:
    name: Production Overview
```

`spec.ttl` is required, and `apply` rejects an EphemeralDashboard without it before any write.
See [Ephemeral dashboards](#ephemeral-dashboards-experimental).

Check rule:

```yaml
apiVersion: dash0.com/v1alpha1
kind: CheckRule
id: b2c3d4e5-6789-01bc-def0-234567890abc
name: High Error Rate
expression: sum(rate(http_requests_total{status=~"5.."}[5m])) > 0.1
```

View:

```yaml
apiVersion: dash0.com/v1alpha1
kind: View
metadata:
  name: Error Logs
  labels:
    dash0.com/id: c3d4e5f6-7890-12cd-ef01-34567890abcd
spec:
  query: "severity >= ERROR"
```

Synthetic check:

```yaml
apiVersion: dash0.com/v1alpha1
kind: SyntheticCheck
metadata:
  name: API Health Check
  labels:
    dash0.com/id: d4e5f6a7-8901-23de-f012-4567890abcde
spec:
  url: https://api.example.com/health
  interval: 60s
```

SLO (Dash0's OpenSLO v1 dialect — see the "SLO documents and OpenSLO v1 compatibility" section below for how it differs from upstream OpenSLO v1).
SLO IDs are server-assigned, so `dash0.com/origin` is the label to pin in version control:

```yaml
apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-api-availability
  labels:
    dash0.com/origin: dash0-cli_checkout-api-availability
  annotations:
    dash0.com/display-name: Checkout API availability
spec:
  description: 99 percent of synthetic checks against the checkout API succeed over a rolling 28-day window.
  service: checkout-api
  budgetingMethod: Occurrences
  timeWindow:
    - duration: 28d
      isRolling: true
  indicator:
    metadata:
      name: checkout-api-synthetic-success-ratio
    spec:
      # dash0.synthetic_check.runs counts every synthetic check execution, so the
      # good-over-total ratio over its dash0.synthetic_check.outcome dimension is a
      # ready-made availability SLI. It is a counter (a Sum), hence counter: true.
      #
      # Each query is a bare PromQL vector selector: label matchers only, no
      # functions and no aggregations, or the API rejects it with a 400. Dash0
      # applies the counter and windowing math itself, so there is no rate() or
      # sum() here. The good query is a strict subset of the total query.
      ratioMetric:
        counter: true
        good:
          metricSource:
            type: Prometheus
            spec:
              query: '{otel_metric_name="dash0.synthetic_check.runs",dash0_check_type="synthetic.http",dash0_check_name="checkout-api-uptime",dash0_synthetic_check_outcome="Healthy"}'
        total:
          metricSource:
            type: Prometheus
            spec:
              query: '{otel_metric_name="dash0.synthetic_check.runs",dash0_check_type="synthetic.http",dash0_check_name="checkout-api-uptime"}'
  objectives:
    - displayName: 99% availability
      target: 0.99
```

SLO with a threshold SLI and time slices, which judges each minute instead of each event (see the "SLO documents and OpenSLO v1 compatibility" section for the rules).
The query returns the p99 latency of the `checkout` service for each minute, and the minute is good when that value is at most 500.
The histogram records seconds, so `* 1000` turns the value into milliseconds, the unit of `value`:

```yaml
apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-p99-latency
  labels:
    dash0.com/origin: dash0-cli_checkout-p99-latency
  annotations:
    dash0.com/display-name: Checkout p99 latency
spec:
  description: The p99 latency of the checkout service stays at or under 500 ms in 99 percent of minutes over a rolling 28-day window.
  service: checkout
  budgetingMethod: Timeslices
  timeWindow:
    - duration: 28d
      isRolling: true
  indicator:
    metadata:
      name: checkout-p99-latency-ms
    spec:
      thresholdMetric:
        metricSource:
          type: Prometheus
          spec:
            query: 'histogram_quantile(0.99, sum(rate({otel_metric_name="http.server.request.duration",service_name="checkout"}[1m]))) * 1000'
  objectives:
    - displayName: p99 at most 500 ms
      target: 0.99
      op: lte
      value: 500
```

Recording rule (PrometheusRule CRD format):

```yaml
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: My Recording Rules
  labels:
    dash0.com/id: e5f6a7b8-9012-34ef-0123-567890abcdef
spec:
  groups:
    - name: cpu-averages
      interval: 1m
      rules:
        - record: instance:cpu_usage:avg5m
          expr: avg without(cpu) (rate(node_cpu_seconds_total{mode!="idle"}[5m]))
```

Spam filter (v1alpha1 — `spec.contexts` is an array of signal types):

```yaml
apiVersion: v1alpha1
kind: Dash0SpamFilter
metadata:
  name: Drop noisy health checks
  labels:
    dash0.com/id: a6b7c8d9-0123-45a6-7890-cdef01234567
spec:
  contexts:
    - log
    - span
  filter:
    - key: http.target
      operator: ends_with
      value: /healthz
```

Spam filter (v1alpha2 — `spec.context` is a single signal type):

```yaml
apiVersion: v1alpha2
kind: Dash0SpamFilter
metadata:
  name: Drop debug logs
  labels:
    dash0.com/id: b7c8d9e0-1234-56b7-8901-def012345678
spec:
  context: log
  filter:
    - key: otel.log.severity.range
      operator: is
      value: DEBUG
```

The CLI detects the apiVersion from the document and routes to the corresponding endpoint.
`list` and `get` return each filter in the apiVersion it is stored in.
The `delete` endpoint is version-agnostic.

Notification channel (organization-level, no `--dataset`):

```yaml
apiVersion: dash0.com/v1alpha1
kind: Dash0NotificationChannel
metadata:
  name: Slack Alerts
  labels:
    dash0.com/origin: dash0-cli_slack-alerts
spec:
  type: slack
  config:
    url: https://hooks.slack.com/services/T00/B00/XXX
  # Optional routing conditions. Each top-level list item is an OR group; conditions within a
  # group are combined with AND.
  routing:
    filters:
      - - key: deployment.environment.name
          operator: is
          value: production
    # spec.routing.assets is API-managed and must not be set here: the API derives it from the
    # check rules and synthetic checks bound to this channel, and ignores it on write. Bind a
    # check rule via its dash0.com/notification-channel-ids annotation, or a synthetic check via
    # its spec.notifications.channels.
```

Dataset (organization-level, no `--dataset`, requires `--experimental`):

```yaml
apiVersion: dash0.com/v1alpha1
kind: Dash0Dataset
metadata:
  name: Staging
  labels:
    dash0.com/id: staging
spec:
  retention:
    traces: 30d
    logs: 60d
  privacy:
    ipAddresses:
      endUser:
        storage: anonymize
    geoLocation:
      endUser:
        storage: up_to_country
  processing:
    spanEventsToLogs: false
  permissions:
    - role: basic_member
      actions:
        - dataset:read
    - teamId: <team-id>
      actions:
        - dataset:read
        - dataset:write
    - userId: <user-id>
      actions:
        - dataset:read
        - dataset:write
        - dataset:delete
```

`apiVersion` is required, and `dash0.com/v1alpha1` is the only supported value.
The dataset slug is `spec.slug` or, when that is absent, `metadata.labels["dash0.com/id"]`; `spec.slug` wins when a document carries both.
It is required and cannot change after creation.
`metadata.name` is the display name.
Every `spec` field is optional: a field left out on create takes the server default, and a field left out on update keeps its stored value.
`spec.retention` sets how long each signal is kept (`traces`, `logs`, `metrics`, `profiles`, `webEvents`, `sessionReplays`).
A retention class is the total number of days: `30d`, `60d`, `90d`, `120d`, `210d`, or `390d`.
`spec.privacy` sets IP address storage, geolocation storage, and redaction.
`spec.processing` sets span-event conversion, semantic convention upgrades, and AI SDLC opt-ins.
A dataset document has no telemetry filters; spam filters own them.

`spec.permissions` grants access to a role, a team (`teamId`), or a user (`userId`).
Each grant's `actions` can name one of the three permission levels of the Dash0 UI:

| Level | `actions` |
|-------|-----------|
| View | `[dataset:read]` |
| Edit | `[dataset:read, dataset:write]` |
| Maintain | `[dataset:read, dataset:write, dataset:delete]` |

Dash0 stores a level as the full list of actions it grants, and `get -o yaml` shows that list.
`apply`, `diff`, and `datasets update` compare a level with the list it stands for, so applying the same document again reports no changes.
Any other list of granular actions still works, and is stored and compared as written.

Agent0 skill (organization-level, no `--dataset`, requires `--experimental` for the `agent0 skills` commands):

```yaml
kind: Dash0Skill
metadata:
  labels:
    dash0.com/origin: dash0-cli_incident-triage
spec:
  files:
    - relativePath: SKILL.md
      content: |
        ---
        name: incident-triage
        description: Triage a production incident from its failed checks.
        ---

        Start from the failed check, then follow the trace to the failing service.
    - relativePath: references/runbook.md
      content: |
        # Runbook

        Check the deploy log first.
  permissions:
    - role: basic_member
      actions:
        - custom_skill:read
      defaultEnabled: false
```

The skill's name is the `name` in the `SKILL.md` frontmatter, and is unique per organization.
`metadata.labels["dash0.com/origin"]` is the origin the skill is created with; an origin is set on create and cannot change.
The server rejects a `custom_skill:write` grant on a skill whose origin marks it as managed by Terraform, the Dash0 operator, or the Dash0 platform; `dash0-cli_` origins accept it.
`dash0.com/enabled` is per user, so it is never sent; set `defaultEnabled: false` on a grant to ship the skill turned off for the users that grant matches.
Only admins may set `defaultEnabled` on any grant; members only on their own user grant or on a grant to a team they belong to.

Eval (generative AI evaluation; dataset-scoped, requires `--experimental` for the `evals` commands):

```yaml
kind: Dash0GenerativeAiEvaluation
metadata:
  name: answer-relevance
  labels:
    dash0.com/origin: dash0-cli_answer-relevance
  annotations:
    dash0.com/folder-path: /checkout
spec:
  display:
    name: Answer relevance
    description: Judges whether the answer addresses the question.
  enabled: true
  judge:
    model: light
    output:
      kind: boolean
    systemPrompt: You judge whether an answer is relevant to the question.
    userPrompt: "Question: {{ gen_ai.input.messages }}\nAnswer: {{ gen_ai.output.messages }}"
  match:
    filters:
      - key: gen_ai.operation.name
        operator: is_set
  sample:
    rate: 0.25
```

See [Eval documents](#eval-documents-experimental) for the fields that cannot change after create.

Team (organization-level, no `--dataset`, requires `--experimental`):

```yaml
apiVersion: dash0.com/v1alpha1
kind: Dash0Team
metadata:
  name: backend-team
  labels:
    dash0.com/origin: dash0-cli_backend-team
spec:
  display:
    name: Backend Team
    color:
      from: "#FF6B6B"
      to: "#4ECDC4"
  members:
    - alice@example.com
    - bob@example.com
```

`spec.members` entries can be email addresses (recommended for GitOps) or internal member ids; the server resolves emails during reconciliation.

Time series aggregation (dataset-scoped, requires the organization admin role):

```yaml
kind: Dash0TimeSeriesAggregation
metadata:
  name: http-server-request-duration
  labels:
    dash0.com/origin: dash0-cli_http-server-request-duration
spec:
  enabled: true
  display:
    name: HTTP server request duration
  match:
    metricNameMatcher:
      operator: is
      value: http.server.request.duration
  sample:
    interval: 5m
```

`dash0.com/origin` is optional: without it, the CLI infers one (see [Routing rule](#routing-rule)).
The three names are independent: setting `metadata.name`, `spec.display.name`, or the origin does not change either of the others.

The document has no `apiVersion`, because the time series aggregation schema does not define one.
The CLI ignores an `apiVersion` in the file, so a file that sets one still applies.

Optional `spec` fields: `priority`, `sample.delay`, `sample.staleAfter`, `match.otherFilters`, and `attributeModifications`.
`priority` is an integer from 0 to 4, and is 2 when the document leaves it out.
When more than one aggregation matches a metric, only the one with the lowest `priority` applies; of two with the same `priority`, the one created first applies.
The API rejects a `priority` outside that range with a 400.

`spec.gaugeAggregation` sets how the copies of a gauge that several collectors report merge into one time series: `avg`, `sum`, `min`, `max`, or `last`.
It applies to every gauge the aggregation matches, other metric types ignore it, and it is `last` when the document leaves it out.

`spec.attributeModifications` is an ordered list of changes to the attributes of the aggregated series:

- `keep_attributes` and `drop_attributes` keep or remove the attributes whose keys `spec.keyMatcher` matches.
  `spec.context` limits them to `resource`, `scope`, or `datapoint` attributes; without it, they apply to all three.
- `keep_entity` and `drop_entity` keep or remove the resource attributes of the OpenTelemetry entity types in `spec.entities`, such as `k8s.pod` or `k8s.deployment`.
  They cover every attribute of an entity, including templated ones such as `k8s.deployment.label.<key>`, and set neither `spec.context` nor `spec.keyMatcher`.

Aggregate the memory of all pods to one series per deployment:

```yaml
kind: Dash0TimeSeriesAggregation
metadata:
  name: pod-memory-by-deployment
  labels:
    dash0.com/origin: dash0-cli_pod-memory-by-deployment
spec:
  enabled: true
  display:
    name: Pod memory by deployment
  match:
    metricNameMatcher:
      operator: is
      value: k8s.pod.memory.working_set
  sample:
    interval: 5m
  gaugeAggregation: sum
  attributeModifications:
    - kind: keep_entity
      spec:
        entities:
          - k8s.deployment
          - k8s.namespace
          - k8s.cluster
```

Signal-to-metrics rule (dataset-scoped):

```yaml
kind: Dash0SignalToMetrics
metadata:
  name: checkout-errors
  labels:
    dash0.com/origin: dash0-cli_checkout-errors
spec:
  display:
    name: Checkout error logs
  enabled: true
  match:
    signal: logs
    filters:
      - key: service.name
        operator: is
        value: checkout
      - key: otel.log.severity.range
        operator: is
        value: ERROR
  output:
    name: checkout.error_logs
    description: Error log records emitted by the checkout service
    interval: 1m
    keepResourceAttributes:
      - operator: is
        value: service.name
```

`spec.match.signal` is `logs` or `spans`, and `spec.match.filters` uses the same criteria as `--filter` (see [filter syntax](#filter-syntax)).
Without `spec.output.type`, the rule counts matching log records, or records span durations as an exponential histogram.
Set `spec.output.type` to `sum`, `gauge`, or `exponential-histogram` together with `spec.output.value`, an OTTL expression that computes the number to record.
For a `gauge`, `spec.output.gaugeAggregation` sets how the copies that several collectors report merge into one time series: `avg`, `sum`, `min`, `max`, or `last`, the default.
With `avg`, `sum`, `min`, or `max`, a collector that stops reporting, for example after a restart, keeps contributing its latest value for up to 10 minutes.
`spec.output.keepResourceAttributes` and `spec.output.keepSignalAttributes` select the attributes that the metric keeps.
`spec.targetDatasetMode` writes the metric to the rule's own dataset (`original`, the default), to `spec.alternativeDatasetId` (`alternative`), or to both (`both`).

Sampling rule (dataset-scoped, requires the organization admin role):

```yaml
kind: Dash0Sampling
metadata:
  name: checkout-errors
  labels:
    dash0.com/origin: dash0-cli_checkout-errors
spec:
  display:
    name: Keep checkout errors
  enabled: true
  conditions:
    kind: and
    spec:
      conditions:
        - kind: ottl
          spec:
            ottl: resource.attributes["service.name"] == "checkout"
        - kind: error
          spec: {}
  rateLimit:
    rate: 100
```

`spec.enabled` is required.
`spec.conditions` is a tree of `probabilistic` (`spec.rate` between 0 and 1), `error`, `ottl` (`spec.ottl`, a boolean OTTL expression over `span.` fields and `resource.attributes[...]`), and `and` (`spec.conditions`) conditions.
`spec.rateLimit.rate` caps the traces per minute that the rule keeps; a rule with only `probabilistic` conditions cannot set one.
See [Sampling rules](#sampling-rules) before you enable the first rule of a dataset.

Telemetry transformation rule (dataset-scoped, disabled synthetic logs example):

```yaml
kind: Dash0TelemetryTransformationRule
metadata:
  name: synthetic-log-normalization
  labels:
    dash0.com/origin: dash0-cli_synthetic-log-normalization
spec:
  enabled: false
  display:
    name: Synthetic log normalization
  priority: 200
  signal: logs
  context: log
  conditions:
    - 'resource.attributes["service.name"] == "synthetic-transform-demo"'
  transformations:
    - name: Normalize body
      statements:
        - 'set(body, "Synthetic log normalized")'
    - name: Normalize severity
      statements:
        - 'set(severity_text, "INFO")'
        - 'set(severity_number, 9)'
  examples:
    - name: Nested synthetic log
      otlp:
        resourceLogs:
          - resource:
              attributes:
                - key: service.name
                  value:
                    stringValue: synthetic-transform-demo
            scopeLogs:
              - scope:
                  name: synthetic-example
                logRecords:
                  - severityNumber: 9
                    body:
                      kvlistValue:
                        values:
                          - key: message
                            value:
                              stringValue: Synthetic log
                          - key: details
                            value:
                              kvlistValue:
                                values:
                                  - key: attempt
                                    value:
                                      intValue: "1"
                                  - key: flags
                                    value:
                                      arrayValue:
                                        values:
                                          - boolValue: true
```

This rule stays disabled until `spec.enabled` is explicitly set to `true`.
The fixed origin makes `create` and `apply` update the same rule on every run.
Export with `get` to keep the nested example; a replacement without `spec.examples` deletes it.
See [Telemetry transformation rules](#telemetry-transformation-rules) for signal/context combinations, priorities, conditions, and concurrency tokens.

AWS metric scrape config (organization-level, no `--dataset`, requires `--experimental` for the `aws-metric-scrape-configs` commands):

```yaml
apiVersion: dash0.com/v1alpha1
kind: Dash0AwsMetricScrapeConfig
metadata:
  labels:
    dash0.com/id: 27755ed0-0009-422d-8c11-19c6dd72df98
spec:
  namespaces:
    - namespace: AWS/Lambda
      metrics:
        - Errors
        - Invocations
    - namespace: AWS/SQS
      metrics:
        - ApproximateAgeOfOldestMessage
        - NumberOfMessagesSent
```

`dash0.com/id` is the id of the AWS integration and is required.
`spec.namespaces` is the complete list of CloudWatch namespaces to scrape: a namespace that is not listed is not scraped, and `namespaces: []` stops all scraping.
Each namespace takes an optional `filter`, and `spec` takes an optional `integrationFilter`; both are lists of filter criteria (`key`, `operator`, `value`).
`metadata.name` is the integration's name: `get` exports it, and the API ignores it on write.
The API returns namespaces and metrics sorted, and the diff ignores their order.

AWS log-group policy (organization-level, no `--dataset`, requires `--experimental` for the `aws-log-group-policies` commands):

```yaml
apiVersion: dash0.com/v1alpha1
kind: Dash0AwsLogGroupInstrumentationPolicy
metadata:
  labels:
    dash0.com/id: 27755ed0-0009-422d-8c11-19c6dd72df98
spec:
  onNoLongerMatching: keep
  rules:
    - conditions:
        - key: dash0.cloud.tags.team
          operator: is_one_of
          values: [checkout, payments]
        - key: dash0.cloud.tags.env
          operator: is
          value: production
    - conditions:
        - key: dash0.cloud.tags.dash0-forward
          operator: is_set
```

`dash0.com/id` is the id of the AWS integration and is required.
The policy forwards every CloudWatch log group whose own tags match one of `spec.rules`: rules are ORed, and the conditions within a rule are ANDed.
A condition's `key` is a log-group tag written as `dash0.cloud.tags.<tag name>`.
`operator` is one of `is`, `is_one_of`, `is_set`, `starts_with`, `ends_with`, and `contains`; matching is case-sensitive.
`is_one_of` takes `values`, `is_set` takes no operand, and the others take `value`.
`spec.onNoLongerMatching` decides what happens to a log group that stops matching: `keep` (the default) keeps forwarding it, and `remove` removes its subscription filter.
Log groups selected by hand keep forwarding regardless of the policy.

Mixed PrometheusRule (one alerting rule and one recording rule in the same CRD):

```yaml
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: Mixed Rules
  labels:
    dash0.com/id: c8d9e0f1-2345-67c8-9012-ef0123456789
spec:
  groups:
    - name: errors-and-cpu
      interval: 1m
      rules:
        - alert: HighErrorRate
          expr: sum(rate(errors[5m])) > 0.1
          for: 5m
          labels:
            severity: critical
        - record: instance:cpu_usage:avg5m
          expr: avg without(cpu) (rate(node_cpu_seconds_total{mode!="idle"}[5m]))
```

The alerting rule is created as a check rule under `/api/alerting/check-rules`, and a recording-rule CRD with only the recording rule is created under `/api/recording-rules`.

Multi-document file (separated by `---`):

```yaml
apiVersion: dash0.com/v1alpha1
kind: Dashboard
metadata:
  name: e1f2a3b4-5678-90e5-6789-abcdef012345
spec:
  display:
    name: First Dashboard
---
apiVersion: dash0.com/v1alpha1
kind: CheckRule
id: f2a3b4c5-6789-01f6-7890-bcdef0123456
name: Second Document Rule
expression: up == 0
```

### SLO documents and OpenSLO v1 compatibility

Dash0 SLO documents follow the [OpenSLO](https://openslo.com) v1 document shape, but they are not interchangeable with upstream OpenSLO v1: the `apiVersion` differs, and only a subset of the specification is supported.
Read this before authoring or generating a document, because everything listed below as unsupported is rejected with a 400 (with a single exception, `spec.alertPolicies`).

**`apiVersion` is `openslo.com/v1`, not upstream's bare `openslo/v1`.**
The API accepts both spellings on write and canonicalizes to `openslo.com/v1` on read, so `slos list -o yaml` and `slos get -o yaml` always emit the domain-qualified form.
The domain-qualified form is a deliberate Dash0 drift from upstream: a Kubernetes CustomResourceDefinition API group must contain a dot, so the same document can also be installed as a custom resource.

**Only a subset of the specification is supported.**
A document must declare exactly one objective, an inline indicator, and a single rolling `4w`/`28d` time window.
The indicator is a `ratioMetric` or a `thresholdMetric`, and each works with both budgeting methods:

- A `ratioMetric` with `budgetingMethod: Occurrences` counts good events against all events.
- A `ratioMetric` with `budgetingMethod: Timeslices` judges each minute by its share of good events, as described below.
- A `thresholdMetric` with `budgetingMethod: Timeslices` judges each minute against a limit, as described below.
- A `thresholdMetric` with `budgetingMethod: Occurrences` is evaluated in the same way, and counts each minute as one check.

When `timeWindow` is omitted a rolling 28d window is used, and the evaluation window is currently fixed at 28d regardless of the value provided.
That default is not materialized on read: an SLO created without `timeWindow` returns `timeWindow: null` rather than an explicit 28d window, so a stored document cannot be used to tell "defaulted to 28d" apart from "unset".

These fields are rejected with a 400:

| Rejected | Use instead |
|----------|-------------|
| `RatioTimeslices` budgeting | `budgetingMethod: Occurrences` or `budgetingMethod: Timeslices` |
| `spec.indicatorRef` | an inline `spec.indicator` |
| `metricSource.metricSourceRef` | an inline `metricSource.spec.query` |
| more than one objective, or composite objectives (`compositeWeight`, per-objective `indicator`/`indicatorRef`) | one objective that uses the SLO's top-level indicator |
| `op` or `value` with a `ratioMetric` | `target` or `targetPercent`, and `timeSliceTarget` with `Timeslices` budgeting |
| `timeSliceTarget` or `timeSliceWindow` on an `Occurrences` SLO | leave both out |
| a `thresholdMetric` without `op` or `value`, with an `op` other than `lt`, `lte`, `gt`, or `gte`, or with a `value` that is not a finite number | `op` set to `lt`, `lte`, `gt`, or `gte`, and a finite `value` |
| a `ratioMetric` with `Timeslices` budgeting and no `timeSliceTarget`, or one that is not greater than 0 and at most 1 | a `timeSliceTarget` such as `0.95` |
| a `thresholdMetric` with a `timeSliceTarget` other than `1` | leave it out, because `1` is the default |
| a `timeSliceWindow` other than `1m` | leave it out, because `1m` is the default |
| calendar-aligned windows (`timeWindow[].calendar`, `isRolling: false`, or a duration other than `4w`/`28d`) | `duration: 28d` with `isRolling: true` |

**`spec.alertPolicies` is the one exception.**
It is accepted for OpenSLO compatibility but silently ignored: alert policies are not stored, not evaluated, and not returned on read.
Do not rely on it, and use check rules for alerting instead.

**Queries are PromQL, and the rules depend on the indicator.**
Only `metricSource.type: Prometheus` is supported; other types are rejected with a 400.
For a `ratioMetric` with `counter: true`, the default, each `metricSource.spec.query` must be a plain vector selector with label matchers only.
It has no function calls and no aggregations, so no `rate()` and no `sum()`, because Dash0 applies the counter and windowing math itself.
With `counter: false`, each query can be any PromQL expression that returns an instant vector, and Dash0 only sums the series it returns.
With `Occurrences` budgeting, that expression returns the event count of a 5-minute window, such as `histogram_count(increase(...[5m]))`.
With `Timeslices` budgeting, it can read ranges of at most `1m`, such as `histogram_count(increase(...[1m]))`.
A `thresholdMetric` query is a full PromQL expression that returns one value per minute, with the rules below.

**A `ratioMetric` takes `good` and `total`, `bad` and `total`, or a single `raw` query.**
Use `raw` when one query already returns a ratio between `0` and `1`.
The query can be any PromQL expression that returns an instant vector.
Make sure it returns exactly one series, because the API does not check this, and the sum of several ratios can exceed `1`.
`rawType` says what the ratio means, which is `success` for the share of good events or `failure` for the share of bad events.
Without `rawType`, Dash0 reads the value as a success ratio.
The `counter` field has no effect on `raw`.
With `Timeslices` budgeting, the query can read ranges of at most `1m`, so this example with `[5m]` is valid only with `Occurrences`:

```yaml
ratioMetric:
  rawType: success
  raw:
    metricSource:
      type: Prometheus
      spec:
        query: 'sum(increase({otel_metric_name="dash0.spans",service_name="checkout",otel_span_kind="SERVER",otel_span_status_code!="ERROR"}[5m])) / sum(increase({otel_metric_name="dash0.spans",service_name="checkout",otel_span_kind="SERVER"}[5m]))'
```

**A `thresholdMetric` judges each minute against a limit.**
Its query returns a value for each minute, such as the p99 latency or the percentage of failed requests.
Each minute, Dash0 compares that value with the objective's `op` and `value`, and the minute is good when the comparison holds.
The SLI is the share of good minutes in the window, and `target` or `targetPercent` sets the share the SLO promises.
When the query returns several series, the worst one decides, which is the highest value for `lt` and `lte` and the lowest value for `gt` and `gte`.
A minute in which the query returns no value, or only NaN, is neither good nor bad, and is not counted.

The objective sets the limit with these fields:

- `op` is `lt`, `lte`, `gt`, or `gte`, and is required.
- `value` is the limit, in the unit the query returns, and is required.
  For a latency in seconds, `0.5` means 500 ms.
- `timeSliceWindow` and `timeSliceTarget` are optional with `Timeslices` budgeting, and must be `1m` and `1` when set.
  Each time slice is one minute, and the value of the whole minute must be within the limit.
  Leave both out with `Occurrences` budgeting.

Dash0 evaluates the query once a minute, so the query must:

- return an instant vector;
- read ranges of at most `1m`, such as `rate(...[1m])`, where a range inside a subquery adds to the range of the subquery around it;
- leave out the `@` modifier, the `smoothed` modifier, a negative `offset`, and the `step()` and `range()` functions.

In a subquery, functions such as `rate` and `increase` need at least two samples, so use a step of at most half the range, such as `[1m:30s]`.
A query that breaks one of these rules is rejected with a 400 that names the rule.
See the [SLO YAML example](#asset-yaml-formats) with a threshold SLI for a complete document.

**A `ratioMetric` with `Timeslices` budgeting judges each minute by its share of good events.**
A minute is good when its share of good events is at least the objective's `timeSliceTarget`, and `target` or `targetPercent` sets the share of good minutes the SLO promises.
`timeSliceTarget` is required, and must be greater than 0 and at most 1.
`timeSliceWindow` is optional, and must be `1m` when set.
A minute without events is neither good nor bad, and is not counted.

```yaml
objectives:
  - displayName: 99% good minutes
    timeSliceTarget: 0.95 # a minute is good when at least 95% of its events are good
    target: 0.99          # 99% of the minutes must be good
```

With `counter: true`, the queries are plain vector selectors, as with `Occurrences`.
With `counter: false`, and always with `raw`, each query follows the rules of a `thresholdMetric` query, so it reads ranges of at most `1m`.

**`spec.service` packs the service namespace and name into one string.**
The API splits on the first `/`, so `payments/eu` links the SLO to the service named `eu` in the namespace `payments`, and a value with no slash is just a service name.
If a service name itself contains a `/`, prefix the value with a leading `/` to treat the remainder as a literal name with no namespace: `/payments/eu` resolves to the name `payments/eu`.
A value matching no service is not an error — the SLO is simply not linked to a service.

**Dash0 extensions live in `metadata`.**
`metadata.labels` and `metadata.annotations` carry Dash0-specific keys under the `dash0.com/` prefix that upstream OpenSLO does not define, including `dash0.com/origin`, `dash0.com/id`, `dash0.com/dataset`, `dash0.com/display-name`, `dash0.com/enabled`, `dash0.com/folder-path`, and `dash0.com/enable-default-check-rules`.
SLO evaluation also applies a fixed 5-minute settling delay: at any moment the SLI reflects telemetry that arrived at least 5 minutes ago, so late-arriving signals are counted, at the cost of a small, fixed lag between live behavior and SLO state.

**The `dash0.com/enable-default-check-rules` annotation turns the built-in check rule of an SLO on or off.**
Dash0 gives a new SLO a built-in burn-rate check rule, which reports the SLO as degraded on a slow burn and as critical on a fast burn.
Set the annotation to `"false"` to turn the check rule off, or to `"true"` to turn it on.
The value is a string, so quote it in YAML; an empty value counts as absent, and any other value is rejected with a 400.
Without the annotation, a new SLO gets the check rule, and an update keeps the current state.

```yaml
apiVersion: openslo.com/v1
kind: SLO
metadata:
  name: checkout-api-availability
  labels:
    dash0.com/origin: dash0-cli_checkout-api-availability
  annotations:
    dash0.com/display-name: Checkout API availability
    dash0.com/enable-default-check-rules: "false"
```

An SLO that existed before built-in check rules were available in the organization keeps the check rule off until the annotation is set to `"true"`.
On read, the read-only annotation `dash0.com/built-in-alert-enabled` holds the current state, and `dash0.com/window-start` can hold the start of the current error budget window.
`apply` does not send these two annotations, and `diff` does not count them as a change, so a `slos get -o yaml` export applies as is.
Where built-in check rules are not available in the organization yet, Dash0 ignores `dash0.com/enable-default-check-rules`.

**The same document body is what the Dash0 operator's SLO custom resource accepts.**
The [Dash0 operator](https://github.com/dash0hq/dash0-operator) defines an `openslo.com/v1` `SLO` CRD (group `openslo.com`, kind `SLO`, version `v1`) whose spec is the supported subset described above.
Its spec has `description`, `service`, `budgetingMethod`, `timeWindow`, an inline `indicator` with a `ratioMetric` or a `thresholdMetric`, and `objectives`, and it deliberately omits `alertPolicies` and `indicatorRef`.
So one document body can be applied through the CLI, the Terraform provider, or `kubectl apply`.

The CRD can support less than the API, depending on the operator version.
See the [operator documentation](https://github.com/dash0hq/dash0-operator/blob/main/helm-chart/dash0-operator/docs/managing-dash0-resources.md) for what it accepts.

### Eval documents (experimental)

An eval (generative AI evaluation) uses a judge model to score a sample of the generative AI spans in a dataset.
The `standard` judge model is deprecated; use `light` for new evals.
`dash0 --experimental evals` manages evals with the five standard subcommands, and `apply` accepts `kind: Dash0GenerativeAiEvaluation` (see the [YAML example](#asset-yaml-formats)).
The command is also available under the alias `generative-ai-evaluations`.

List the evals of the dataset:

```bash
dash0 --experimental evals list -o wide
```

Export an eval to a file:

```bash
dash0 --experimental evals get dash0-cli_answer-relevance -o yaml > eval.yaml
```

Create an eval from a file:

```bash
dash0 --experimental evals create -f eval.yaml
```

Preview an update without applying it:

```bash
dash0 --experimental evals update -f eval.yaml --dry-run
```

Delete an eval without a confirmation prompt:

```bash
dash0 --experimental evals delete dash0-cli_answer-relevance --force
```

`get`, `update`, and `delete` take an ID or a `dash0.com/origin`.
`update` addresses the eval by the argument, else the file's `dash0.com/id`, then its `dash0.com/origin` when the id is not found, as `apply` does, and fails with "not found" for an eval that does not exist, instead of creating one.
`list -o wide` and `-o csv` add the `DATASET` and `ORIGIN` columns; there is no `URL` column.

> [!IMPORTANT]
> Eval origins are unique per organization, while each eval belongs to exactly one dataset.
> You therefore cannot apply one document to two datasets.
> The second apply fails with `404 ... does not exist or is inaccessible to you`, and the CLI adds a hint naming the organization-wide origin namespace.
> Use a distinct origin per dataset, for example `dash0-cli_answer-relevance-staging`.

An eval that an earlier CLI version created by POST has a server-assigned origin, so applying the same document again fails with `metadata.name ... already uses`, and the CLI adds a hint.
Find that eval's origin with `dash0 -X evals list -o wide`, set it as `dash0.com/origin` in the document, and apply again to update it.

**`metadata.name` and `spec.judge.output.kind` cannot change after create.**
`metadata.name` identifies the eval and its results within the dataset and must be unique there; rename the eval in Dash0 with `spec.display.name` instead.
Results are stored per output kind (`boolean`, `numeric`, or `categorical`), so a different output kind needs a new eval with a new `metadata.name` and origin.
A write that changes either field fails with an error that names the field and the fix.

**A `numeric` eval can declare score levels, which the judge uses as its rubric.**
`spec.judge.output.spec.levels` lists 2 to 9 levels in ascending order, each with a `value` and a non-empty `label`.
The values go from 0 to 1 in equal steps, and each value may be up to 0.001 off its step, so values rounded to three decimals are valid.
An empty list counts as no levels.
The server checks these rules.

```yaml
spec:
  judge:
    output:
      kind: numeric
      spec:
        threshold: 0.5
        levels:
          - value: 0
            label: Off topic
          - value: 0.5
            label: Answers part of the question
          - value: 1
            label: Answers the question
```

**The CLI never sends `dash0.com/version`.**
Without it the server overwrites the stored eval unconditionally, so a document exported earlier still applies after somebody changed the eval in the UI.
The CLI also removes `dash0.com/id`, `dash0.com/source`, `dash0.com/dataset`, and the created, updated, and deleted timestamps before it writes; it keeps `dash0.com/origin`, `dash0.com/folder-path`, `dash0.com/sharing`, and the whole `spec`.

**`spec.match.filters` must contain a `gen_ai.operation.name` filter with operator `is_set` and no value.**
The server rejects a create or update without it.
`evals create`, `evals update`, and `apply` check this filter before any API call, also with `--dry-run`.
They also check that `metadata.name`, `spec.judge.model`, `spec.judge.output.kind`, and `spec.judge.userPrompt` are set, and that `spec.sample.rate` is between 0 and 1.
`spec.enabled` and `spec.sample.rate` must be present, because a document without them would create an eval that never samples a trace.
If one document of an `apply` fails this check, `apply` writes no document.

Version history and eval templates are not available from the CLI.

### Signal-to-metrics rules

Signal-to-metrics rules are part of Signal Control.
Each rule matches logs or spans with a filter and turns the matching signals into a metric, so you can keep the metric and drop the raw signals.
`signal-to-metrics-rules` (alias `s2m`) has the five standard subcommands plus `test`, and `apply` accepts the `Dash0SignalToMetrics` kind.
Rules are dataset-scoped, and `get`, `update`, and `delete` accept either the rule's `dash0.com/origin` label or its ID.
An origin is unique across the organization, so `get` finds a rule whatever `--dataset` says, and its `Dataset:` line shows the dataset it belongs to.
`update` (also with `--dry-run`) and `delete` with another dataset fail with a hint that names the cause.

#### Filtering `list`

`list` passes these filters to the API, which applies them before the limit:

| Flag | Description |
|------|-------------|
| `--signal` | Only list rules for `logs` or `spans` |
| `--enabled` | Only list enabled rules (`--enabled`) or disabled rules (`--enabled=false`); omit to list both |
| `--name` | Only list rules whose display name or metric name contains this text, or whose ID equals it |
| `--origin-prefix` | Only list rules whose origin starts with this prefix |

`--label` filters by [rule label](#rule-labels), in the CLI instead of the API, also before the limit.

Write the value of `--enabled` with `=`, as in `--enabled=false`.
`--enabled false` fails with an error, because a boolean flag does not take the next argument as its value.

The `table` format shows `NAME`, `ID`, `SIGNAL`, `METRIC`, and `ENABLED`.
The `wide` and `csv` formats add `DATASET`, `ORIGIN`, and [`LABELS`](#rule-labels).

List the disabled rules for spans:

```bash
$ dash0 s2m list --signal spans --enabled=false
NAME                                      ID                                            SIGNAL  METRIC                                    ENABLED
Frontend request duration                 signal_to_metrics_01kq3mb7w5x3y1z9a7b5c3d1e9  spans   frontend.request.duration                 false
```

#### `signal-to-metrics-rules test`

`test` sends a rule definition to Dash0, which validates it and counts the logs or spans its match filter selects over a time window.
Nothing is created or changed, so use it to check a new rule before `create` or `apply`.
A definition that fails validation returns an error with every problem the API found.

```bash
dash0 s2m test -f <file> [--from <time>] [--to <time>] [-o table|json]
```

`--from` defaults to `now-15m` and `--to` to `now`.
Both accept relative expressions like `now-1h` or absolute ISO 8601 timestamps.
`-o json` prints the API response, which is the default in agent mode.

Count the signals a rule matches over the last hour:

```bash
$ dash0 s2m test -f checkout-errors.yaml --from now-1h
Signal-to-metrics rule "Checkout error logs" matched 1284 logs
From: 2026-10-21T07:15:00Z
To: 2026-10-21T08:15:00Z
```

Test the definition of an existing rule (the `get | test` pipeline is a single command):

```bash
dash0 s2m get <origin-or-id> -o yaml | dash0 s2m test -f -
```

### Spam filters

A spam filter drops the telemetry that matches its filter, so Dash0 does not store it.
`spam-filters` has the five standard subcommands, and `apply` accepts the `Dash0SpamFilter` kind.
Spam filters are dataset-scoped, and `get`, `update`, and `delete` accept either the filter's `dash0.com/origin` label or its ID.
The `apiVersion` of a document selects the schema: `v1alpha1` has a list of signal types in `spec.contexts`, and `v1alpha2` has one signal type in `spec.context`.

`list` and `get` return each filter in the apiVersion it is stored in, so a `v1alpha2` filter keeps its `spec.context`.
The `table` format shows `NAME`, `ID`, `CONTEXT`, and `ENABLED`.
The `wide` and `csv` formats add `APIVERSION`, `FILTERS`, `DATASET`, `ORIGIN`, and [`LABELS`](#rule-labels).

```bash
$ dash0 spam-filters list
NAME                                      ID                                    CONTEXT           ENABLED
Drop noisy health checks                  a6b7c8d9-0123-45a6-7890-cdef01234567  log, span         true
Drop debug logs                           b7c8d9e0-1234-56b7-8901-def012345678  log               false
```

#### Turn a spam filter off

The `dash0.com/enabled` annotation turns a filter on or off without deleting it.
Set it to `"false"` to keep the filter but stop it from dropping telemetry:

```yaml
apiVersion: v1alpha2
kind: Dash0SpamFilter
metadata:
  name: Drop debug logs
  labels:
    dash0.com/origin: dash0-cli_drop-debug-logs
  annotations:
    dash0.com/enabled: "false"
spec:
  context: log
  filter:
    - key: otel.log.severity.range
      operator: is
      value: DEBUG
```

`create`, `update`, and `apply` send the annotation as written, and `get -o yaml` exports it, so a disabled filter stays disabled when you reapply its export.
Dash0 reads a filter without the annotation as enabled.
A document that leaves the annotation out therefore turns the filter on again when you apply it, even if the filter was off before.

`get` shows the state on its `Enabled:` line:

```bash
$ dash0 spam-filters get dash0-cli_drop-debug-logs
Kind: Dash0SpamFilter
API Version: v1alpha2
Name: Drop debug logs
Dataset: default
Origin: dash0-cli_drop-debug-logs
Context: log
Enabled: false
Filters: otel.log.severity.range is DEBUG
```

### Sampling rules

Sampling rules are part of Signal Control.
Each rule decides which traces Dash0 keeps for a dataset: a share of all traces, traces with an error, traces that match an OTTL condition, or a combination of these, with an optional rate limit.
`sampling-rules` has the five standard subcommands, and `apply` accepts the `Dash0Sampling` kind (see the [YAML example](#asset-yaml-formats)).
Rules are dataset-scoped, `get`, `update`, and `delete` accept either the rule's `dash0.com/origin` label or its ID, and every write and delete requires the organization admin role.
See [Sample traces](https://www.dash0.com/docs/dash0/telemetry/signal-control/sample-traces) in the Dash0 documentation for how Dash0 evaluates the rules.

> [!WARNING]
> Sampling is off for a dataset until it has an enabled rule, and Dash0 keeps every trace.
> The first enabled rule turns sampling on for the whole dataset: from then on, Dash0 drops every trace that no enabled rule keeps, and dropped traces cannot be recovered.
> `create`, `update`, `apply`, and `diff` print a warning on stderr when a write would enable the first rule of a dataset.

Create the first enabled rule of a dataset:

```bash
$ dash0 sampling-rules create -f checkout-errors.yaml --dataset staging
warning: sampling rule "Keep checkout errors" is the first enabled sampling rule in dataset "staging", so it turns sampling on: Dash0 then drops every trace that no enabled sampling rule keeps, and dropped traces cannot be recovered
Sampling rule "Keep checkout errors" created (id: 4b7e2d91-3c5a-4f08-9e61-2a8d7c4f1b35)
```

To try a rule without turning sampling on, create it with `enabled: false`.

`list` summarizes each rule's conditions in the `CONDITIONS` column and shows OTTL expressions as `ottl`; use `-o yaml` for the full definitions.
The `wide` and `csv` formats add `RATE LIMIT`, `DATASET`, `ORIGIN`, and [`LABELS`](#rule-labels):

```bash
$ dash0 sampling-rules list -o wide
NAME                                      ID                                    ENABLED   CONDITIONS                                RATE LIMIT  DATASET          LABELS                          ORIGIN
Keep checkout errors                      4b7e2d91-3c5a-4f08-9e61-2a8d7c4f1b35  true      and(ottl, error)                          100         default          cluster:prod-1, shared          dash0-cli_checkout-errors
Baseline                                  9a3c5e7f-1b2d-4c6e-8f0a-3b5d7f9e1c24  false     probabilistic 0.05                                    default                                          api-9a3c5e7f-1b2d-4c6e-8f0a-3b5d7f9e1c24
```

The CLI checks each rule before any API call, also with `--dry-run`:

- `spec.enabled` must be present, so that a rule is never created disabled by accident.
- `spec.conditions` must be present, because the API rejects a rule without it.
- The condition tree may hold at most 32 `ottl` and `error` conditions, and `probabilistic` conditions do not count.
  The API accepts a rule above the limit, but Dash0 does not load it, so the rule would never keep a trace.
- A rule whose conditions are all `probabilistic` cannot set `spec.rateLimit`, because the API rejects it.

Origins and IDs are unique per organization, while each rule belongs to one dataset.
`get`, `update`, and `delete` through another dataset fail with an error that names the cause; `delete --force` does not count that as already deleted, because the rule still exists.

A delete is permanent: applying the same document again creates a new rule with a new ID.
Deleting a rule drops the traces that only that rule kept.
Deleting the last enabled rule of a dataset turns sampling off, and Dash0 keeps every trace again.
In agent mode (`--agent-mode` or `DASH0_AGENT_MODE=1`), `sampling-rules delete` therefore requires an explicit `--force` and otherwise refuses with an error, as `datasets delete` does.

### Rule labels

A spam filter, sampling rule, signal-to-metrics rule, time series aggregation, or telemetry transformation rule can carry labels in `spec.labels`:

```yaml
spec:
  labels:
    - cluster:prod-1
    - shared
```

A label is a plain string, and `key:value` is only a convention.
A rule has at most 32 labels, and each label may appear only once.
A label has 1 to 128 letters, digits, or the characters `.`, `_`, `:`, `/`, `=`, and `-`, and it starts and ends with a letter or digit.
Labels are case-sensitive.

An edge collector with a rule selection runs only the spam filters, signal-to-metrics rules, and telemetry transformation rules whose labels match the selection, plus the rules without labels unless the selection excludes them.
On sampling rules and time series aggregations, labels only help you organize the rules.

The `wide` and `csv` formats of `list` show the labels in the `LABELS` column.
`csv` always shows every label, while `wide` cuts a long list of labels to the width of the column.
`--label` lists only the rules that carry a label; repeat it to require several labels.
The CLI applies this filter before `--limit`:

```bash
dash0 sampling-rules list --label cluster:prod-1 --label shared
```

A create, update, or apply replaces the whole rule, so a document without `spec.labels` removes the labels from the rule.

### Ephemeral dashboards (experimental)

An ephemeral dashboard is a dashboard with a `spec.ttl`, such as `12h` or `7d`.
Dash0 deletes it once the ttl has passed since its latest write, so every write starts the ttl again.
It follows the [Perses ephemeral dashboard](https://perses.dev/perses/docs/api/ephemeral-dashboard/) model.

`apply`, `diff`, `dashboards create`, and `dashboards update` accept `kind: EphemeralDashboard` (see [Asset YAML formats](#asset-yaml-formats)).
An ephemeral dashboard shares its identifiers with permanent dashboards, and the API does not change the kind of an existing dashboard.
So an EphemeralDashboard with the id of a permanent dashboard fails before the write, and so does the reverse.
`diff` reports the same error instead of an update.
For `apply --since`, a file that changes between `Dashboard`, `PersesDashboard`, and `EphemeralDashboard` under the same identifier is not a deletion.

#### `dashboards preview`

`preview` creates or updates an EphemeralDashboard for each `Dashboard` and `PersesDashboard` in a file or directory, and prints the URL of each preview.
It is the Dash0 counterpart of `percli dac preview`, for example to review dashboard changes from a pull request.
Documents of other kinds are skipped.

```bash
dash0 --experimental dashboards preview -f <file|directory> [--ttl <duration>] [--prefix <prefix>] [-o table|wide|json|yaml|csv]
```

| Flag | Description |
|------|-------------|
| `-f`, `--file` | A YAML file, a directory of YAML files (read recursively, like `apply`), or `-` for stdin |
| `--ttl` | How long each preview lives after its latest write. Default `1d`. The API checks the format and its limits |
| `--prefix` | Puts `<prefix>-` in front of each preview's display name, and the prefix in lowercase with spaces as hyphens in front of its `metadata.name`, like `percli dac preview --prefix` |

Each preview gets its own identifier, a UUIDv5 derived from the dashboard's identifier.
So a preview never replaces the dashboard it comes from, and `apply` of that dashboard still works while the preview exists.
A second run updates the same previews and starts their ttl again.
A dashboard without an identifier gets a preview at an origin inferred from its name, so a second run updates that preview too.
Two dashboards without an identifier and with the same `metadata.name` fail before any write, because their previews would share that origin.
If a write fails, `preview` still prints the previews it wrote before the error, then fails.
With `--prefix`, the prefix is part of the derived identifier, so previews with different prefixes, such as one per pull request, do not replace each other.

```bash
$ dash0 -X dashboards preview -f dashboards/ --ttl 12h
NAME                                      ID                                    ACTION    URL
Orders                                    dd67c185-957d-5d5b-afa5-f1be006171e3  created   https://app.dash0.com/goto/dashboards?dashboard_id=dd67c185-957d-5d5b-afa5-f1be006171e3
```

Preview the dashboards of a pull request apart from the previews of other pull requests:

```bash
dash0 -X dashboards preview -f dashboards/ --prefix pr-376
```

When the dashboard a preview comes from exists in Dash0, `-o wide` and `-o csv` add a `CURRENT` column with a link to it.
`-o json` prints a list of objects with `name`, `id`, `action`, `url`, and, when the dashboard exists, `current`, which is the default in agent mode.
Both links use the identifier Dash0 assigned, because a link with an identifier that is not a UUID does not open.
If the CLI cannot list the dashboards to find those identifiers, it prints a warning, keeps the links from the write responses, and leaves out `current`.

## Query commands

Query commands search and retrieve telemetry signals and alerting issues from Dash0.
They share a common set of characteristics:
- Time range flags: `--from` and `--to` (relative expressions like `now-1h` or absolute ISO 8601 timestamps).
- Filter flag: `--filter` with the standard `key [operator] value` syntax (see [filter syntax](#filter-syntax)).
- Column flag: `--column` for customizing table/CSV output (see [custom columns](#custom-columns)).
- Pagination: `--limit`.
- Output formats: `table`, `json`, `csv` (no `wide` or `yaml`).
- Sampling flag: `--precision` to disable [adaptive sampling](#precision-mode-adaptive-sampling) on `logs query` and `spans query` (`traces get` always disables it; `metrics instant`, `metrics range`, and `failed-checks query` do not honor it).
- A deep link that reopens the same query in the Dash0 web app: on stderr in `table` and `csv` output, and as a `dash0ExplorerUrl` field in `json` output (see [explorer deep links](#explorer-deep-links)).

### `logs query`

Query log records from Dash0.
Requires `api-url` and `auth-token`.
By default the results may leave out matching records; pass `--precision disabled` to look up a specific record or to count matches (see [Precision mode](#precision-mode-adaptive-sampling)).

```bash
dash0 logs query [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--from` | `now-15m` | Start of time range |
| `--to` | `now` | End of time range |
| `--limit` | 50 | Maximum number of records |
| `--filter` | | Filter expression (repeatable); accepts text (`key [operator] value`) or JSON from the Dash0 UI |
| `-o` | `table` | Output format: `table`, `json` (OTLP/JSON), or `csv` |
| `--skip-header` | `false` | Omit the header row from `table` and `csv` output |
| `--column` | | Column to display (repeatable; `table` and `csv` only); see [custom columns](#custom-columns) |
| `--precision` | | Sampling mode for the query: `adaptive` (server default) or `disabled` (return every match). See [Precision Mode](#precision-mode-adaptive-sampling) |

Both `--from` and `--to` accept relative expressions like `now-1h` or absolute ISO 8601 timestamps.
Absolute timestamps are normalized to millisecond precision, so `2024-01-25T10:00:00Z` and `2024-01-25` are both accepted.

A link that reopens the same query in the Dash0 logs explorer is emitted alongside the results — see [explorer deep links](#explorer-deep-links).

When no log records match, the command prints a hint on stderr that names the dataset the query ran against, and points at `--dataset` and at `dash0 -X datasets list`.
Without a dataset from a flag, an environment variable, or the profile, the query runs against `default`.
The hint is on stderr in every output format, so JSON on stdout stays valid.
The CLI does not check whether the dataset exists.

```bash
$ dash0 logs query
No log records found.
Hint: this query ran against dataset "default". Pass --dataset <dataset> to query another one, and run `dash0 -X datasets list` to list the datasets.
```

Query recent logs (last 15 minutes, up to 50 records):

```bash
$ dash0 logs query
TIMESTAMP                     SEVERITY    BODY
2026-02-16T09:12:03.456Z      INFO        Application started successfully
2026-02-16T09:12:04.789Z      ERROR       Connection timeout
...
```

Query with a time range:

```bash
dash0 logs query --from now-1h --to now --limit 100
```

Filter by service:

```bash
dash0 logs query --filter "service.name is my-service"
```

Filter by severity (errors and above):

```bash
dash0 logs query --filter "otel.log.severity.number gte 17"
```

Multiple filters (AND logic):

```bash
dash0 logs query \
    --filter "service.name is my-service" \
    --filter "otel.log.severity.range is_one_of ERROR WARN"
```

Use JSON filter criteria copied from the Dash0 UI:

```bash
dash0 logs query \
    --filter '[{"key":"service.name","operator":"is","value":"api"}]'
```

Output as JSON (full OTLP payload):

```bash
dash0 logs query -o json
```

Output as CSV (pipe-friendly):

```bash
$ dash0 logs query -o csv
otel.log.time,otel.log.severity.range,otel.log.body
2026-02-16T09:12:03.456Z,INFO,Application started successfully
...
```

CSV without header:

```bash
dash0 logs query -o csv --skip-header
```

Disable adaptive sampling so a narrow filter always returns every match:

```bash
$ dash0 logs query --precision disabled --filter "test.id is <id>"
```

### `spans query`

Query spans from Dash0.
Requires `api-url` and `auth-token`.
By default the results may leave out matching spans; pass `--precision disabled` to look up a specific span or to count matches (see [Precision mode](#precision-mode-adaptive-sampling)).

```bash
dash0 spans query [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--from` | `now-15m` | Start of time range |
| `--to` | `now` | End of time range |
| `--limit` | 50 | Maximum number of spans |
| `--filter` | | Filter expression (repeatable); accepts text (`key [operator] value`) or JSON from the Dash0 UI |
| `-o` | `table` | Output format: `table`, `json` (OTLP/JSON), or `csv` |
| `--skip-header` | `false` | Omit the header row from `table` and `csv` output |
| `--column` | | Column to display (repeatable; `table` and `csv` only); see [custom columns](#custom-columns) |
| `--precision` | | Sampling mode for the request: `adaptive` (server default) or `disabled` (return every matching span). See [Precision Mode](#precision-mode-adaptive-sampling) |

Both `--from` and `--to` accept relative expressions like `now-1h` or absolute ISO 8601 timestamps.

A link that reopens the same query in the Dash0 traces explorer is emitted alongside the results — see [explorer deep links](#explorer-deep-links).

When no spans match, the command prints the same dataset hint on stderr as [`logs query`](#logs-query).

Query recent spans (last 15 minutes, up to 50 spans):

```bash
$ dash0 spans query
TIMESTAMP                     DURATION    SPAN NAME                                 STATUS    SERVICE NAME                    PARENT ID         TRACE ID                          SPAN LINKS
2026-02-16T09:12:03.456Z      150ms       GET /api/users                            OK        my-service                                        0af76519...
2026-02-16T09:12:04.789Z      500ms       POST /api/orders                          ERROR     api-gateway                     b7ad6b7169203331  3d3d3d3d...
...
```

Query with a time range:

```bash
dash0 spans query --from now-1h --to now --limit 100
```

Filter by service:

```bash
dash0 spans query --filter "service.name is my-service"
```

Filter by span status:

```bash
dash0 spans query --filter "otel.span.status.code is ERROR"
```

Use JSON filter criteria copied from the Dash0 UI:

```bash
dash0 spans query \
    --filter '[{"key":"service.name","operator":"is","value":"api"}]'
```

Output as CSV:

```bash
$ dash0 spans query -o csv
otel.span.start_time,otel.span.duration,otel.span.name,otel.span.status.code,service.name,otel.parent.id,otel.trace.id,otel.span.links
2026-02-16T09:12:03.456Z,150ms,GET /api/users,OK,my-service,,0af76519...,
...
```

Output as OTLP JSON:

```bash
dash0 spans query -o json --limit 10
```

The `--filter` flag uses the same [filter syntax](#filter-syntax) as `logs query`.
Common span attribute keys: `service.name`, `otel.span.status.code`, `otel.trace.id`, `otel.span.name`.

### `traces get`

Retrieve all spans belonging to a trace from Dash0.
Requires `api-url` and `auth-token`.

`traces get` always disables [adaptive sampling](#precision-mode-adaptive-sampling) so every span in the trace is returned.
The command does not accept the `--precision` flag.

```bash
dash0 traces get <trace-id> [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--from` | `now-1h` | Start of time range |
| `--to` | `now` | End of time range |
| `-o` | `table` | Output format: `table`, `json` (OTLP/JSON), or `csv` |
| `--skip-header` | `false` | Omit the header row from `table` and `csv` output |
| `--follow-span-links` | | Follow span links to related traces; optional value sets the lookback period (default: `1h`) |
| `--column` | | Column to display (repeatable; `table` and `csv` only); see [custom columns](#custom-columns) |

The `<trace-id>` argument must be 32 hex characters.

In table format, spans are displayed as a hierarchical tree with child spans indented under their parents.
A link that opens the same trace in the Dash0 traces explorer is emitted alongside the results — see [explorer deep links](#explorer-deep-links).

Get all spans in a trace:

```bash
$ dash0 traces get <trace-id>
TIMESTAMP                     DURATION    TRACE ID                          SPAN ID           PARENT ID         SPAN NAME                                   STATUS    SERVICE NAME                    SPAN LINKS
2026-02-16T09:12:03.456Z      200ms       0af7651916cd43dd8448eb211c80319c  b7ad6b7169203331                    GET /api/users                              OK        frontend
2026-02-16T09:12:03.486Z      150ms       0af7651916cd43dd8448eb211c80319c  00f067aa0ba902b7  b7ad6b7169203331  SELECT * FROM users                         UNSET     frontend
2026-02-16T09:12:03.641Z      10ms        0af7651916cd43dd8448eb211c80319c  123456789abcdef0  b7ad6b7169203331  serialize response                          UNSET     frontend
```

Get a trace with a specific time range:

```bash
dash0 traces get <trace-id> --from now-2h
```

Follow span links to related traces:

```bash
dash0 traces get <trace-id> --follow-span-links
```

Follow span links with a custom lookback period:

```bash
dash0 traces get <trace-id> --follow-span-links 2h
```

Output as OTLP JSON:

```bash
dash0 traces get <trace-id> -o json
```

Output as CSV:

```bash
$ dash0 traces get <trace-id> -o csv
otel.trace.id,otel.span.start_time,otel.span.duration,otel.span.id,otel.parent.id,otel.span.name,otel.span.status.code,service.name,otel.span.links
0af7651916cd43dd8448eb211c80319c,2026-02-16T09:12:03.456Z,200ms,b7ad6b7169203331,,GET /api/users,OK,frontend,
...
```

When `--follow-span-links` is used, linked traces are displayed after the primary trace, separated by a header line showing the linked trace ID.
The command follows links recursively up to a maximum of 20 traces.

### `metrics instant`

Run an instant PromQL query against the Dash0 API, returning a single datapoint per time series.

With a raw PromQL expression:

```bash
dash0 metrics instant --promql <promql> [--from <timestamp>] [--dataset <dataset>] [-o <format>]
```

With one or more `--filter` expressions (translated to PromQL label matchers):

```bash
dash0 metrics instant --filter <filter> [--from <timestamp>] [--dataset <dataset>] [-o <format>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--promql` | | PromQL query expression; mutually exclusive with `--filter` |
| `--filter` | | Filter as `key [operator] value`, translated to PromQL label matchers (repeatable); mutually exclusive with `--promql` |
| `--from` | `now` | Evaluation timestamp; supports relative expressions like `now-1h` or absolute ISO 8601 timestamps |
| `--dataset` | | Dataset to query |
| `-o` | `table` | Output format: `table`, `json`, or `csv` (default: `json` in agent mode) |
| `--skip-header` | `false` | Omit the header row from `table` and `csv` output |
| `--column` | | Column to display (repeatable; `table` and `csv` only); see below |

At least one of `--promql` or `--filter` must be specified.

The `--query` flag (alias for `--promql`) and `--time` flag (alias for `--from`) are deprecated but still accepted for backwards compatibility.

A link that opens the same PromQL in the Dash0 query builder is emitted alongside the results; see [explorer deep links](#explorer-deep-links).

#### Output formats

The default `table` output uses a verbose label-per-line format showing all labels for each metric result.
Use `--column` to switch to a columnar table format with specific columns.

The `csv` output defaults to columns: `timestamp`, `__name__`, `value`.
Use `--column` to override the default columns.

When no `--column` is specified, a hint listing the available label keys is printed to stderr.

The `--column` flag accepts any Prometheus label key from the result (e.g., `__name__`, `service_name`, `job`, `instance`).
Built-in columns `timestamp` and `value` are always available.
The `--column` flag is not supported with `-o json`.

> [!NOTE]
> The column `otel_metric_name` is not available in Prometheus query results.
> Use `__name__` for the Prometheus-normalized metric name.

#### Filter syntax

The `--filter` flag uses the same [filter syntax](#filter-syntax) as `logs query`.
Filters are translated to PromQL label matchers.
For example, `--filter "service.name is my-service"` becomes `{service_name="my-service"}`.

OTel attribute keys are normalized to Prometheus label names (dots replaced with underscores).

#### Examples

Query the current request rate per service:

```bash
dash0 metrics instant --promql 'sum by (service_name) (rate(http_server_request_duration_seconds_count[5m]))'
```

Query against a specific dataset:

```bash
dash0 metrics instant --promql 'sum(rate(http_server_request_duration_seconds_count[5m]))' --dataset production
```

Query at a specific evaluation time:

```bash
dash0 metrics instant --promql 'sum by (service_name) (rate(http_server_request_duration_seconds_count[5m]))' --from 2024-01-25T10:00:00Z
```

Query with filters instead of PromQL:

```bash
dash0 metrics instant --filter 'service.name is my-service'
```

Output as CSV:

```bash
dash0 metrics instant --promql 'sum by (service_name) (rate(http_server_request_duration_seconds_count[5m]))' -o csv
```

Output as CSV without header:

```bash
dash0 metrics instant --promql 'sum by (service_name) (rate(http_server_request_duration_seconds_count[5m]))' -o csv --skip-header
```

Select specific columns:

```bash
dash0 metrics instant --promql 'sum by (service_name) (rate(http_server_request_duration_seconds_count[5m]))' --column value --column service_name
```

Output as JSON:

```bash
dash0 metrics instant --promql 'sum by (service_name) (rate(http_server_request_duration_seconds_count[5m]))' -o json
```

### `metrics range`

Run a PromQL range query against the Dash0 API, returning a datapoint per step for each time series.
Requires `api-url` and `auth-token`.
One call returns the whole series, so hourly counts over a day take one request instead of 24 `metrics instant` calls.

With a raw PromQL expression:

```bash
dash0 metrics range --promql <promql> [--from <time>] [--to <time>] [--step <duration>] [--dataset <dataset>] [-o <format>]
```

With one or more `--filter` expressions (translated to PromQL label matchers):

```bash
dash0 metrics range --filter <filter> [--from <time>] [--to <time>] [--step <duration>] [--dataset <dataset>] [-o <format>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--promql` | | PromQL query expression; mutually exclusive with `--filter` |
| `--filter` | | Filter as `key [operator] value`, translated to PromQL label matchers (repeatable); mutually exclusive with `--promql` |
| `--from` | `now-1h` | Start of the range |
| `--to` | `now` | End of the range |
| `--step` | the range divided by 60 | Time between datapoints, such as `30s`, `5m`, or `1h`, or a number of seconds |
| `--dataset` | | Dataset to query |
| `-o` | `table` | Output format: `table`, `json`, or `csv` (default: `json` in agent mode) |
| `--skip-header` | `false` | Omit the header row from `table` and `csv` output |
| `--column` | | Label column to display (repeatable; `table` and `csv` only) |

`--from` and `--to` accept `now`, `now-<duration>` with a unit of `h`, `m`, or `s` (such as `now-24h`), or an ISO 8601 timestamp.
Without `--step`, the CLI divides the range into 60 steps, rounded up to whole seconds, so the default 1-hour range has a 1-minute step and a 24-hour range a 24-minute step.
The CLI checks `--from`, `--to`, and `--step` before it calls the API, and fails when `--from` is not before `--to`.

#### Output formats

`table` and `csv` print one row per series and timestamp: the timestamp, the label columns, and the value.
Without `--column`, every label in the result is a column, so the rows of different series stay apart.
`--column` selects the label columns instead; `timestamp` and `value` are always included.
Rows are sorted by series labels, then by time, so the same result prints the same way on every run.

`json` prints the Prometheus response, with the query builder link in a `dash0ExplorerUrl` field.
The `--column` flag is not supported with `-o json`.

A link that opens the same PromQL and range in the Dash0 query builder is emitted alongside the results; see [explorer deep links](#explorer-deep-links).

#### Examples

Count error logs per service for each hour of the last day:

```bash
dash0 metrics range --promql 'sum by (service_name) (increase({otel_metric_name="dash0.logs", otel_log_severity_range="ERROR"}[1h]))' --from now-24h --step 1h
```

```
TIMESTAMP                 service_name  VALUE
2026-12-21T13:00:00.000Z  checkout      12
2026-12-21T14:00:00.000Z  checkout      9
...
```

Query the request rate over the last hour with the default step:

```bash
dash0 metrics range --promql 'sum(rate(http_server_request_duration_seconds_count[5m]))'
```

Query an absolute range in a specific dataset:

```bash
dash0 metrics range --promql 'sum(rate(http_server_request_duration_seconds_count[5m]))' --from 2024-01-25T10:00:00Z --to 2024-01-25T12:00:00Z --dataset production
```

Query with filters instead of PromQL:

```bash
dash0 metrics range --filter 'service.name is my-service' --step 5m
```

Output as CSV with one label column:

```bash
dash0 metrics range --promql 'sum by (service_name) (rate(http_server_request_duration_seconds_count[5m]))' -o csv --column service_name
```

Output as JSON:

```bash
dash0 metrics range --promql 'sum by (service_name) (rate(http_server_request_duration_seconds_count[5m]))' -o json
```

### `failed-checks query`

Query failed check instances (active or recently resolved issues raised by check rules) from Dash0 alerting.
Requires `api-url` and `auth-token`.

```bash
dash0 failed-checks query [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--from` | `now-15m` | Start of time range |
| `--to` | `now` | End of time range |
| `--limit` | 50 | Maximum number of failed checks |
| `--filter` | | Filter expression (repeatable); accepts text (`key [operator] value`) or JSON from the Dash0 UI |
| `--status` | | Filter by instance status: comma-separated list of `critical`, `degraded`, `healthy`, `inactive`, `pending` |
| `--active` | `false` | Only show currently active (unresolved) issues |
| `-o` | `table` | Output format: `table`, `json`, or `csv` |
| `--skip-header` | `false` | Omit the header row from `table` and `csv` output |
| `--column` | | Column to display (repeatable; `table` and `csv` only); see [custom columns](#custom-columns) |

The `--status` and `--active` flags are convenience shortcuts that translate into the equivalent `--filter` expressions on the well-known issue attributes the alerting API exposes (`dash0.issue.status` and `dash0.issue.end_time`).
Custom labels — for example a team-defined `priority` or `owner` label — must be filtered through `--filter`.

A link that reopens the same query in the Dash0 failed checks view is emitted alongside the results — see [explorer deep links](#explorer-deep-links).

Aliases: `list`, `ls`.

List currently active (unresolved) issues:

```bash
$ dash0 failed-checks query --active
CHECK RULE                                     STATUS      STARTED              SUMMARY
BLOCK DEPLOYMENTS - please update reason ...   critical    2026-06-19 13:10:54  BLOCK DEPLOYMENTS due to XYZ
...
```

Filter by instance status:

```bash
dash0 failed-checks query --status critical,degraded
```

Filter by an arbitrary issue label (`priority`, `owner`, or any other label set on the originating check rule):

```bash
dash0 failed-checks query --filter "priority is_one_of p1 p2" --active
```

Issues from the last hour (active and resolved):

```bash
dash0 failed-checks query --filter "priority is p1" --from now-1h
```

Use JSON filter criteria copied from the Dash0 UI:

```bash
dash0 failed-checks query \
    --filter '[{"key":"priority","operator":"is","value":"p1"}]'
```

Output as JSON:

```bash
dash0 failed-checks query --active -o json
```

Output as CSV:

```bash
$ dash0 failed-checks query --status critical --active -o csv
dash0.issue.check_rule_name,dash0.issue.status,dash0.issue.start_time,dash0.issue.summary
BLOCK DEPLOYMENTS - please update reason ...,critical,2026-06-19 13:10:54,BLOCK DEPLOYMENTS due to XYZ
...
```

Show only specific columns:

```bash
dash0 failed-checks query \
    --column "check rule" --column status --column summary
```

Any issue label key (for example `priority` or `owner`) can be used directly as a column name.
Add a `PRIORITY` column derived from the `priority` issue label:

```bash
$ dash0 failed-checks query --active --column "check rule" --column priority --column status --column summary
CHECK RULE                                     priority  STATUS      SUMMARY
BLOCK DEPLOYMENTS - please update reason ...   p1        critical    BLOCK DEPLOYMENTS due to XYZ
...
```

The header for a label-based column defaults to the label key as-is.
To override it, combine `--column` with `--skip-header` and render the header separately, or use the JSON output and post-process.

Column aliases (case-insensitive): `check rule`/`rule` → `dash0.issue.check_rule_name`, `status` → `dash0.issue.status`, `started`/`start` → `dash0.issue.start_time`, `ended`/`end` → `dash0.issue.end_time`, `summary` → `dash0.issue.summary`, `description` → `dash0.issue.description`, `id` → `dash0.issue.id`, `identifier` → `dash0.issue.identifier`, `check rule id`/`rule id` → `dash0.issue.check_rule_id`.

### Filter syntax

The `--filter` flag accepts expressions in the form `key [operator] value`.
When the operator is omitted, `is` (exact match) is assumed.

The flag also accepts JSON filter criteria as produced by the Dash0 UI "copy filter criteria" feature.
A JSON array of filter objects is expanded into multiple filters; a single JSON object is treated as one filter.
For example:

```bash
# Paste a JSON array copied from the Dash0 UI
$ dash0 logs query --filter '[
  {"key": "service.name", "operator": "is", "value": "api"},
  {"key": "otel.log.severity.range", "operator": "is_one_of", "values": ["ERROR", "WARN"]}
]'
```

JSON filters and text filters can be mixed freely across multiple `--filter` flags.

| Operator | Alias | Description |
|----------|-------|-------------|
| `is` | `=` | Exact match (default when operator is omitted) |
| `is_not` | `!=` | Not equal |
| `contains` | | Value contains substring |
| `does_not_contain` | | Value does not contain substring |
| `starts_with` | | Value starts with prefix |
| `does_not_start_with` | | Value does not start with prefix |
| `ends_with` | | Value ends with suffix |
| `does_not_end_with` | | Value does not end with suffix |
| `matches` | `~` | Regular expression match |
| `does_not_match` | `!~` | Negated regular expression match |
| `gt` | `>` | Greater than |
| `gte` | `>=` | Greater than or equal |
| `lt` | `<` | Less than |
| `lte` | `<=` | Less than or equal |
| `is_set` | | Attribute is present |
| `is_not_set` | | Attribute is absent |
| `is_one_of` | | Matches any of the given values (space-separated) |
| `is_not_one_of` | | Matches none of the given values (space-separated) |
| `is_any` | | Matches any value |

Keys containing spaces can be single-quoted: `'my key' is value`.
Values containing spaces can be single-quoted: `deployment.environment.name is_one_of 'us east' 'eu west' staging`.

Common log attribute keys: `service.name`, `otel.log.severity.number`, `otel.log.severity.range`, `otel.log.severity.text`, `otel.log.body`.
Valid values for `otel.log.severity.range`: `TRACE`, `DEBUG`, `INFO`, `WARN`, `ERROR`, `FATAL`, `UNKNOWN`.

### Precision mode (adaptive sampling)

By default the Dash0 API applies [adaptive sampling](https://dash0.com/docs/dash0/miscellaneous/glossary/adaptive-sampling) to log and span queries.
The sampler intelligently samples telemetry data during query execution to keep queries fast on large datasets, while returning statistically representative results.
All telemetry data is stored and available; adaptive sampling only affects how queries are executed, not what data is kept.

The representative-but-incomplete trade-off is fine for exploration, but not when the answer depends on every match.
A lookup by trace ID, request ID, or any other near-unique attribute can miss the one matching log or span, a count of matches can come out too low, and an empty result does not prove that nothing matched.

Pass `--precision disabled` to `logs query` or `spans query` to switch the request to **Precision mode**, the API equivalent of the [Precision toggle](https://dash0.com/docs/dash0/miscellaneous/glossary/adaptive-sampling) in the Dash0 UI.
Precision mode keeps queries deterministic at the cost of higher latency on large windows.

The flag accepts either value of the API's sampling mode:

- `--precision disabled` — disable adaptive sampling and return every match.
- `--precision adaptive` — explicit form of the default; useful when overriding a profile or environment-set default in scripts.

When the flag is omitted, the request leaves the sampling field unset and the server applies its default (currently `adaptive`).

Neither the output nor the API response says whether a result was sampled, so treat results without `--precision disabled` as possibly incomplete.
Pass `--precision disabled` when the answer depends on every match:

- Looking up a specific record or span, such as by trace ID, request ID, or user ID.
- Counting matches, such as the number of errors in a time range.
- Concluding that something did not happen because the query returned nothing.

```bash
# Narrow lookup: always return every matching log
dash0 logs query --precision disabled --filter "test.id is <id>"
```

```bash
# Narrow lookup: always return every matching span
dash0 spans query --precision disabled --filter "test.id is <id>"
```

`traces get` does not accept `--precision` — it always disables adaptive sampling so the complete trace, including any spans that would otherwise be sampled out, is returned.

The flag is not available on `metrics instant` and `metrics range`: the Prometheus-compatible API these commands use does not honor the sampling field.

### Custom columns

The `--column` flag lets you choose which columns appear in `table` and `csv` output.
It is repeatable: pass one `--column` per column.
When used, the flag replaces the default column set entirely.

Show only timestamp and body:

```bash
dash0 logs query --column time --column body
```

Include an arbitrary attribute column:

```bash
dash0 spans query \
    --column timestamp --column duration \
    --column "span name" --column http.request.method
```

Include an arbitrary attribute column by key:

```bash
dash0 logs query --column time --column service.name --column body
```

Each command has predefined columns with short aliases.
Aliases are matched case-insensitively.
Any OTLP attribute key (resource, scope, or record/span level) can also be used as a column; its header defaults to the attribute key as-is.

**Log query aliases:**

| Alias | Attribute key |
|-------|---------------|
| `time`, `timestamp` | `otel.log.time` |
| `severity` | `otel.log.severity.range` |
| `body` | `otel.log.body` |

**Span query aliases:**

| Alias | Attribute key |
|-------|---------------|
| `timestamp`, `start time`, `time` | `otel.span.start_time` |
| `duration` | `otel.span.duration` |
| `span name`, `name` | `otel.span.name` |
| `status`, `status code` | `otel.span.status.code` |
| `service name`, `service` | `service.name` |
| `parent id` | `otel.parent.id` |
| `trace id` | `otel.trace.id` |
| `span id` | `otel.span.id` |
| `span links`, `links` | `otel.span.links` |

**Trace get aliases** share the span query aliases.

**Failed-checks query aliases:**

| Alias | Attribute key |
|-------|---------------|
| `check rule`, `rule` | `dash0.issue.check_rule_name` |
| `status` | `dash0.issue.status` |
| `started`, `start`, `start time` | `dash0.issue.start_time` |
| `ended`, `end`, `end time` | `dash0.issue.end_time` |
| `summary` | `dash0.issue.summary` |
| `description` | `dash0.issue.description` |
| `id` | `dash0.issue.id` |
| `identifier` | `dash0.issue.identifier` |
| `check rule id`, `rule id` | `dash0.issue.check_rule_id` |

Any issue label key (e.g. `priority`, `owner`, or any custom label set on the originating check rule) can be used directly as a column name.
For example, `--column priority` renders a column whose values come from the `priority` issue label.

Aliases that contain spaces must be quoted: `--column "start time"`.

The `--column` flag is not supported with JSON output.
Using `--column` with `-o json` returns an error.

### Explorer deep links

`logs query`, `spans query`, `failed-checks query`, `traces get`, `metrics instant`, and `metrics range` print a link that reopens the same query in the Dash0 web app.
The link carries the filters, the time range, and the dataset, so following it lands on the same result set in the web app, ready to narrow further or share with a colleague.

Where the link appears depends on the output format:

- In `table` and `csv` output it is written to **stderr**, after the results, separated by a blank line.
  Keeping it off stdout means piping or redirecting the results never picks up a stray line — a CSV stream stays parseable.
- In `json` output it is carried **in the document itself**, as a top-level `dash0ExplorerUrl` field.
  This is what makes the link reachable in agent mode, where JSON is the default and stdout is usually all that is consumed.

In `table` output:

```bash
$ dash0 logs query --filter "otel.log.severity.range is ERROR"
TIMESTAMP                 SEVERITY  BODY
2026-02-16T09:12:04.789Z  ERROR     Connection timeout
...

Open this query in Dash0:
    https://app.dash0.com/goto/logs?filter=%5B%7B%22key%22%3A%22otel.log.severity.range%22...&from=now-15m&to=now
```

`traces get` prints `Open this trace in Dash0:` instead, with a link carrying the trace ID.

In `json` output:

```bash
$ dash0 logs query --filter "otel.log.severity.range is ERROR" -o json
{
  "dash0ExplorerUrl": "https://app.dash0.com/goto/logs?filter=...&from=now-15m&to=now",
  "resourceLogs": [
    ...
  ]
}
```

The field sits next to the payload rather than wrapping it, so a consumer reading `.resourceLogs` (or `.issues`, for `failed-checks query`, or `.data`, for `metrics instant` and `metrics range`) is unaffected.
It is omitted entirely when no link could be built.

> [!NOTE]
> `logs query`, `spans query`, and `traces get` emit OTLP/JSON, and `dash0ExplorerUrl` is a Dash0 extension to that document.
> A strict OpenTelemetry protobuf-JSON parser rejects unknown fields by default, so a consumer feeding this output directly into one must either enable its discard-unknown-fields option or strip the field first, for example with `jq 'del(.dash0ExplorerUrl)'`.

Which explorer each command opens:

| Command | Explorer page | Carried in the link |
|---------|---------------|---------------------|
| `logs query` | `/goto/logs` | `--filter`, `--from`, `--to`, dataset |
| `spans query` | `/goto/traces/explorer` | `--filter`, `--from`, `--to`, dataset |
| `failed-checks query` | `/goto/alerting/failed-checks` | `--filter`, `--status`, `--active`, `--from`, `--to`, dataset |
| `traces get` | `/goto/traces/explorer` | trace ID, dataset |
| `metrics instant` | `/goto/metrics/query-builder` | PromQL from `--promql` or `--filter`, `--from`, dataset |
| `metrics range` | `/goto/metrics/query-builder` | PromQL from `--promql` or `--filter`, `--from`, `--to`, dataset |

On `failed-checks query`, `--status` and `--active` are expanded into their equivalent `dash0.issue.status` and `dash0.issue.end_time` filters before the link is built, so they are carried like any other filter.
On `metrics instant` and `metrics range`, the link carries the PromQL, so `--filter` reaches the query builder as the PromQL it translates to.
The query builder draws a chart over a time range, so a link for a `--from` in the past opens the hour that ends at the evaluation time.
Without `--from`, the link carries no time range, and the query builder opens on its default range, which ends now.
A relative `--from` with a unit other than `h`, `m`, or `s`, such as `now-1d`, also carries no time range.

Absolute `--from` and `--to` values are written into the link with milliseconds, such as `2026-11-15T09:00:00.000Z`, because the web app rejects a link without them.

Two more details are worth knowing before scripting against this:

- **Emitted even when nothing matched.**
  A query with no results prints `No log records found.` and still offers the link, so the empty result can be inspected in the UI.
- **Omitted when the web app host cannot be derived.**
  The link is built from the API URL by replacing the host with `app.` plus the last two labels of the host, so `https://api.eu-west-1.aws.dash0.com` yields `https://app.dash0.com`.
  If the host has a single label, such as `localhost`, or is an IP address, such as `http://127.0.0.1:8080`, the link is skipped.
  A trailing dot in the host, such as `https://api.dash0.com.`, is ignored.

The `dataset` parameter is omitted when the resolved dataset is `default`, since the web app opens that dataset anyway.
`--skip-header` affects only the header row of `table` and `csv` output, not the link.

## Send commands

Send commands transmit data to Dash0.
They all require `otlp-url` and `auth-token` (not `api-url`).
`logs send` and `spans send` send telemetry via OTLP and share these flags:
- Repeatable attribute flags: `--resource-attribute`, `--scope-attribute`, and a signal-specific attribute flag.
- OTLP scope flags: `--scope-name` (default: `dash0-cli`), `--scope-version` (default: CLI version).

`debuginfo upload` uploads to the Dash0 debuginfo gRPC service, on the host of the OTLP URL, and has none of these flags.

> [!IMPORTANT]
> The Dash0 OTLP ingress does not accept OAuth access tokens — it only honors static `dash0_sk_*` and `auth_*` tokens.
> It keeps data sent with a public `dash0_pk_*` token only when the data comes from the Dash0 Web SDK, and the debuginfo service rejects public tokens, so send commands fail upfront on a public token.
> Send commands running against an OAuth-typed profile, logged in or not, fail upfront with a clear error instead of producing a generic 401 from the server.
> Workarounds, in order of least-invasive:
> 1. Pass `--auth-token auth_<...>` for the single invocation.
> 2. Set `DASH0_AUTH_TOKEN=auth_<...>` in the environment (shadows the profile for any one command).
> 3. Convert the profile to a static token with `dash0 config profiles update <name> --oauth=false --auth-token auth_<...> --force`.
>
> In agent mode, the error asks the user to set `DASH0_AUTH_TOKEN` in the environment the agent runs in, so the token stays out of the conversation and the command line.

### `logs send`

Send a log record to Dash0 via OTLP.
Requires `otlp-url` and `auth-token`.

```bash
dash0 logs send <body> [flags]
```

Key flags:

| Flag | Description |
|------|-------------|
| `--severity-number <1-24>` | OpenTelemetry severity number; determines the severity range in Dash0 |
| `--severity-text <text>` | Severity text (e.g., `INFO`, `WARN`, `ERROR`); separate from severity-number |
| `--event-name <name>` | Event name (e.g., `dash0.deployment`) |
| `--resource-attribute <key=value>` | Resource attribute (repeatable) |
| `--log-attribute <key=value>` | Log record attribute (repeatable) |
| `--scope-attribute <key=value>` | Instrumentation scope attribute (repeatable) |
| `--scope-name <name>` | Instrumentation scope name (default: `dash0-cli`) |
| `--scope-version <version>` | Instrumentation scope version (default: CLI version) |
| `--time <RFC3339>` | Log record timestamp (default: now) |
| `--observed-time <RFC3339>` | Observed timestamp (default: now) |
| `--trace-id <32 hex chars>` | Trace ID to correlate with |
| `--span-id <16 hex chars>` | Span ID to correlate with |
| `--flags <uint32>` | Log record flags |
| `--resource-dropped-attributes-count <n>` | Number of dropped resource attributes |
| `--log-dropped-attributes-count <n>` | Number of dropped log record attributes |
| `--scope-dropped-attributes-count <n>` | Number of dropped scope attributes |

Simple log message:

```bash
$ dash0 logs send "Application started"
Log record sent
```

Log with severity and attributes:

```bash
$ dash0 logs send "Application started" \
    --resource-attribute service.name=my-service \
    --log-attribute user.id=12345 \
    --severity-text INFO --severity-number 9
Log record sent
```

Deployment event with event name:

```bash
$ dash0 logs send "Deployment completed" \
    --event-name dash0.deployment \
    --severity-number 9 \
    --resource-attribute service.name=my-service \
    --resource-attribute deployment.environment.name=production \
    --log-attribute deployment.status=succeeded
Log record sent
```

Using environment variables for connection (env-var prefix counts as part of a single command per the [code block rules](documentation.md#code-blocks)):

```bash
$ DASH0_OTLP_URL=https://ingress.us-west-2.aws.dash0.com \
  DASH0_AUTH_TOKEN=auth_xxx \
  dash0 logs send "Health check passed" \
    --severity-number 9 --severity-text INFO
Log record sent
```

### `spans send`

Send a span to Dash0 via OTLP.
Requires `otlp-url` and `auth-token`.

```bash
dash0 spans send --name <name> [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--name` | | Span name (required) |
| `--kind` | `INTERNAL` | Span kind: `INTERNAL`, `SERVER`, `CLIENT`, `PRODUCER`, `CONSUMER` |
| `--status-code` | `UNSET` | Status code: `UNSET`, `OK`, `ERROR` |
| `--status-message` | | Status message (typically for ERROR status) |
| `--start-time` | now | Start timestamp in RFC3339 format |
| `--end-time` | | End timestamp in RFC3339 format; mutually exclusive with `--duration` |
| `--duration` | | Span duration (e.g., `100ms`, `1.5s`); mutually exclusive with `--end-time` |
| `--trace-id` | auto | Trace ID (32 hex characters); auto-generated if omitted |
| `--span-id` | auto | Span ID (16 hex characters); auto-generated if omitted |
| `--parent-span-id` | | Parent span ID (16 hex characters) |
| `--resource-attribute` | | Resource attribute as `key=value` (repeatable) |
| `--span-attribute` | | Span attribute as `key=value` (repeatable) |
| `--span-link` | | Span link as `trace-id:span-id[,key=value,...]` (repeatable) |
| `--scope-name` | `dash0-cli` | Instrumentation scope name |
| `--scope-version` | CLI version | Instrumentation scope version |
| `--scope-attribute` | | Instrumentation scope attribute as `key=value` (repeatable) |

Send a simple span:

```bash
$ dash0 spans send --name "my-operation"
Span sent (trace-id: 0af7651916cd43dd8448eb211c80319c, span-id: b7ad6b7169203331)
```

Send a server span with duration:

```bash
$ dash0 spans send --name "GET /api/users" \
    --kind SERVER --status-code OK --duration 100ms \
    --resource-attribute service.name=my-service
Span sent (trace-id: ..., span-id: ...)
```

Send a span with a link to another trace:

```bash
dash0 spans send --name "process-message" \
    --kind CONSUMER \
    --span-link 0af7651916cd43dd8448eb211c80319c:b7ad6b7169203331
```

Send a child span with explicit parent:

```bash
dash0 spans send --name "db-query" \
    --kind CLIENT \
    --trace-id 0af7651916cd43dd8448eb211c80319c \
    --parent-span-id b7ad6b7169203331
```

### `debuginfo upload` (experimental)

Upload debug information to Dash0, so that Dash0 can resolve the frames of profiles and browser errors to function names, files, and lines when you read them.
Requires the `-X` (or `--experimental`) flag, plus `otlp-url` and `auth-token`.
The auth token must grant the `ingest:debuginfo` permission; an ingest token works.

```bash
dash0 -X debuginfo upload --type <type> <path> [flags]
```

`--type` selects what to upload: `debuginfo`, `executable`, `sources`, or `source-map`.
Only `source-map` is supported yet; the other types fail with a "not supported yet" error.

| Flag | Default | Description |
|------|---------|-------------|
| `--type` | | Type of debug information (required) |
| `--base-url` | | Public URL that `<path>` is served from; keys source maps by script URL, for browser profiles and browser errors |
| `--script-url` | | Public URL of the script, when `<path>` is a single script |
| `--source-map` | the file the `sourceMappingURL` comment names, or `<path>.map` | Source map of the script, when `<path>` is a single script |
| `--endpoint` | the host of the OTLP URL on port 4317 | URL of the Dash0 debuginfo gRPC service |
| `--otlp-url` | | OTLP endpoint URL (overrides active profile) |
| `--auth-token` | | Auth token (overrides active profile) |
| `--output` | `table` (`json` in agent mode) | Output format: `table` or `json` |
| `--dry-run` | `false` | List what would be uploaded without changing files or uploading |
| `--force` | `false` | Upload even when Dash0 already has the debug information |
| `--concurrency` | `8` | Maximum number of uploads in flight at the same time |

Dash0 finds the source map of a frame by one of two keys:

- A debug ID, a UUID read from the `//# debugId=<uuid>` comment at the end of the script.
  This is the default, used when you pass neither `--base-url` nor `--script-url`.
  Node.js profiles and browser errors use it.
  For browser errors, Dash0 downloads the script from the URL in the stack trace to read the comment, so Dash0 must be able to download the script.
- The URL the script is served from.
  Pass `--base-url` or `--script-url` to key source maps this way.
  Browser profiles and browser errors use it.
  When a directory has an `index.html` and you pass neither, the command warns on stderr, because browser profiles cannot find a source map uploaded by debug ID.

For Node.js, collect profiles with the Parca Agent v0.47.0 or later, or another profiler that reads the debug ID.
A script and its source map that already carry the same debug ID are uploaded as they are, so debug IDs that a bundler or another upload tool already wrote are kept.
Otherwise the command writes the debug ID into the files: the `debugId` field into the source map, and the comment as the last line of the script.
The debug ID is computed from the source map, so the same build always gets the same one, and it matches the debug ID that `@polarsignals/sourcemap-cli` writes.
Run the command after the build step and before you package or deploy the build output, because the deployed scripts must carry the comment.
The command checks that every file and its directory are writable, and that the credentials resolve, before it changes any file; `--dry-run` checks that the files are writable too.
Like the profiler, the command reads only the first debug ID comment in the last 1024 bytes of a script.
It fails when a script and its source map carry different debug IDs, or when the last 1024 bytes of a script hold a debug ID comment the profiler cannot read, such as an indented one.
It also fails when two scripts share one source map but would get different debug IDs, and names the line to add or the build to redo.

For browser profiles, the key is the host plus the path of the script URL, without the scheme, query, or fragment, so `https://app.example.com/assets/app.js?v=3` becomes `app.example.com/assets/app.js`.
A URL whose path contains a character Dash0 cannot look up, such as `%`, `~`, or `*`, fails before any upload.
No file is changed.

When `<path>` is a directory, every `.js`, `.mjs`, and `.cjs` file with a source map is uploaded, except files in `node_modules`.
For browser profiles, the URL of each script is `--base-url` plus its path relative to `<path>`.
The source map is the file named by the last `//# sourceMappingURL=` comment of the script, relative to the script, so builds that name the map differently from the script, such as Turbopack, work.
A script without that comment uses `<file>.map`.
Scripts whose comment holds an inline `data:` map or an absolute URL, or names a file that does not exist, are skipped and listed on stderr with the reason.
For Node.js, a source map outside `<path>` is skipped too, because the command would write the debug ID into it.
When `<path>` is a symbolic link to a directory, the command follows it.
A symbolic link to a directory inside `<path>` is not followed, and is listed on stderr.
When `<path>` is a single script of a browser build, pass `--script-url` with its full URL, or `--base-url` with the URL of its directory.
Pass `--source-map` to name the map of a single script yourself.

Every script must be non-empty and every source map must be valid JSON; the command checks all of them before it uploads anything, and `--dry-run` runs the same checks.

Source maps that Dash0 already has are skipped, and so are copies of a script that share one debug ID.
The command uploads up to `--concurrency` source maps at the same time and prints the results in file order.
After an upload fails, no new upload starts, and the uploads in flight finish and are printed before the command fails.
Each upload in flight holds its script and source map in memory, so lower `--concurrency` when memory is tight.
A step that fails with a temporary error, such as an unavailable service, a call that gets no answer, or an HTTP 503 from the upload URL, is retried with backoff up to `--max-retries` times, and each retry is printed on stderr.
When the answer to the request that starts an upload is lost, the service can treat the upload as in progress, and the retry fails with a hint to run the command again with `--force`.
When the debuginfo service sends the upload to several destinations, the command uploads to each one and checks again until every destination has the file; a file that is still not delivered after `--max-retries` checks fails.
With `--force`, the command does not check again, because forcing again can replace an upload in progress, and the file fails instead.
A script served from a URL that stays the same between releases keeps its first source map, so pass `--force` to replace it.

Add debug IDs to a Node.js build and upload its source maps:

```bash
$ dash0 -X debuginfo upload --type source-map dist
Injected debug IDs into 2 scripts
Source map "10427d43-f372-51e7-a4b0-5d39b07f9c24" uploaded
Source map "6b3ca909-8819-5a53-a52f-3f0decdb8b90" uploaded
```

Preview a Node.js build without changing it:

```bash
$ dash0 -X debuginfo upload --type source-map dist --dry-run
Dry run: 1 source map found
  10427d43-f372-51e7-a4b0-5d39b07f9c24 <- dist/server.js, dist/server.js.map (debug ID would be injected)
```

Preview the source maps of a Vite build served from the site root:

```bash
$ dash0 -X debuginfo upload --type source-map dist --base-url https://app.example.com/ --dry-run
Dry run: 2 source maps found
  app.example.com/assets/index-B2xk9.js <- dist/assets/index-B2xk9.js, dist/assets/index-B2xk9.js.map
  app.example.com/assets/vendor-C81fa.js <- dist/assets/vendor-C81fa.js, dist/assets/vendor-C81fa.js.map
```

Upload the source maps of a Next.js build:

```bash
$ dash0 -X debuginfo upload --type source-map .next/static --base-url https://app.example.com/_next/static/
Source map "app.example.com/_next/static/chunks/main-4f2a.js" uploaded
Source map "app.example.com/_next/static/chunks/pages/_app-91c3.js" skipped: Debuginfo already exists and is not marked as invalid, therefore no new upload is needed.
```

Upload one script and its source map:

```bash
dash0 -X debuginfo upload --type source-map dist/assets/app.js --script-url https://app.example.com/assets/app.js
```

With `-o json`, the default in agent mode, the command prints a JSON array with one object per source map: `buildId`, `scriptUrl` (browser keys only), `script`, `sourceMap`, `injected` (present when the command wrote, or in a dry run would write, the debug ID), and `status` (`pending` for a dry run, `uploaded`, or `skipped` with a `reason`).

## Daemon commands

Daemon commands run as long-lived foreground processes and exit on `SIGINT` or `SIGTERM` rather than after a single operation.
They write a startup banner to stderr, accept traffic until signaled, then drain in-flight work within a bounded deadline before exiting.

### `otlp proxy` (experimental)

Run a local OTLP forwarder that accepts OTLP/HTTP and OTLP/gRPC traffic on `127.0.0.1` and forwards every batch to Dash0 using the active profile's credentials.
Requires the `-X` (or `--experimental`) flag.

The proxy is a local-dev shortcut for the common "I want telemetry in Dash0 right now while iterating on my code" loop.
An OpenTelemetry SDK at default endpoint configuration (`OTEL_EXPORTER_OTLP_ENDPOINT` unset or pointing at `127.0.0.1:4318` / `4317`) connects with no extra setup.

> [!NOTE]
> The proxy is not a replacement for the OpenTelemetry Collector.
> It does not buffer outbound on Dash0 outages.
> Backpressure surfaces to SDKs as HTTP 503 or gRPC `UNAVAILABLE` with `Retry-After` honored by the SDK.

```bash
dash0 -X otlp proxy [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--http-port` | 4318 | TCP port for the OTLP/HTTP listener |
| `--grpc-port` | 4317 | TCP port for the OTLP/gRPC listener |
| `--tail` | false | Print every forwarded record on stdout in collector-debug-exporter style (incompatible with `--agent-mode`) |
| `--resource-attribute` | | Resource attribute as `key=value` to upsert into every forwarded batch (repeatable) |
| `--scope-attribute` | | Instrumentation-scope attribute as `key=value` to upsert into every forwarded batch (repeatable) |
| `--scope-name` | | Instrumentation-scope name to set on every forwarded batch (default: preserve the SDK's value) |
| `--scope-version` | | Instrumentation-scope version to set on every forwarded batch (default: preserve the SDK's value) |
| `--log-attribute` | | Attribute as `key=value` to upsert on every forwarded log record (repeatable) |
| `--span-attribute` | | Attribute as `key=value` to upsert on every forwarded span (repeatable) |
| `--metric-attribute` | | Attribute as `key=value` to upsert on every forwarded metric data point (repeatable) |

#### Outbound decoration

The decoration flags upsert values onto every forwarded pdata batch at three levels:

- **Resource level** (`--resource-attribute`) — applied to each `ResourceLogs`, `ResourceSpans`, or `ResourceMetrics` resource. This is the level Dash0 indexes for filtering.
- **Scope level** (`--scope-attribute`, `--scope-name`, `--scope-version`) — applied to each instrumentation scope.
- **Record level** (`--log-attribute`, `--span-attribute`, `--metric-attribute`) — applied to every individual log record, span, or metric data point of the corresponding signal type. Per-signal flags don't cross signal boundaries: a `--log-attribute` never lands on a span.

The flag shape mirrors `dash0 logs send` and `dash0 spans send` so the user experience is consistent across signal-authoring and signal-forwarding workflows.

When a key collides with one the inbound SDK already set (e.g., `--resource-attribute service.name=foo` against an SDK-set `service.name`), the flag value wins.
Unlike the send commands, `--scope-name` and `--scope-version` default to empty — the proxy preserves the SDK's instrumentation-library identity unless the user explicitly overrides it.

The default ports follow the OTLP specification.
If either port is already in use, the proxy exits non-zero with an actionable error that names the holding process (resolved via `lsof` on Unix) and points at the `--http-port` / `--grpc-port` override:

```
HTTP port 4318 is already in use by "otelcol-contrib" (PID 12345)
  Stop that process, or pass --http-port <N> to use another port (cause: …)
```

A silent fallback to an OS-assigned port was considered but discarded — when an SDK is still pointed at the original default, the proxy starting on a different port produces an invisible "no telemetry" failure that's painful to debug.

#### Environment variables

| Variable | Description |
|----------|-------------|
| `DASH0_OTLP_PROXY_HTTP_PORT` | Override for `--http-port` |
| `DASH0_OTLP_PROXY_GRPC_PORT` | Override for `--grpc-port` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Parsed; routed to HTTP or gRPC by `OTEL_EXPORTER_OTLP_PROTOCOL` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc`, `http/protobuf`, or `http/json`; disambiguates the endpoint |

Precedence per port flag (high to low):

1. Explicit `--http-port` or `--grpc-port` on the command line
2. `DASH0_OTLP_PROXY_*`
3. `OTEL_EXPORTER_OTLP_ENDPOINT` (parsed; routed by `OTEL_EXPORTER_OTLP_PROTOCOL`)
4. Built-in default (4318 HTTP, 4317 gRPC)

#### Start banner

On startup the proxy writes a single banner line to stderr listing both endpoints, the active profile name, and the resolved dataset.

```
dash0 otlp proxy listening — http://127.0.0.1:4318 (OTLP/HTTP), 127.0.0.1:4317 (OTLP/gRPC) — profile: dev (dataset: default)
```

In TTY mode the banner is followed by a live per-signal stats block on stderr that updates once per second:

```
   logs:    42/s ▁▂▄▆▇ 1234 total
  spans:    18/s ▁▂▃▄▅  540 total
metrics:     0/s ▁▁▁▁▁    0 total
```

Each signal occupies its own line; labels, rates, sparklines, and totals all right-align so the eye can scan vertically.
The sparkline width adapts to the terminal: wider terminals show more of the 30-sample rolling history.
The block redraws in place via ANSI cursor controls.
When stderr is not a TTY (piped to a file or another process), the block is suppressed but lifecycle messages still print as plain lines.

#### Failure modes

The proxy implements **async-forward** semantics per the OTLP specification: an HTTP 200 / gRPC `OK` to the SDK means "accepted at this node" — the actual upstream forward happens asynchronously on the worker pool.

When the per-signal queue saturates (128 deep), the receiver returns HTTP 503 (or gRPC `UNAVAILABLE`) and the SDK retries with exponential backoff.
On upstream errors, the worker pool classifies the outcome:

| Classification | Triggers |
|----------------|----------|
| `upstream_unreachable` | Network errors, DNS failures, no response |
| `upstream_5xx` | Dash0 returns 500-599 |
| `upstream_4xx_auth` | Dash0 returns 401 or 403; surfaces a throttled stderr warning |
| `upstream_4xx_other` | Dash0 returns 400, 404, 422, etc. |
| `internal_panic` | A worker panicked (caught and emitted; the worker restarts) |

The first 401 or 403 from upstream writes a one-shot stderr warning ("authentication to Dash0 failed; check your profile").
Subsequent auth failures within 30 seconds are suppressed to avoid filling the terminal.

#### Agent mode

When `--agent-mode` is active, the proxy emits NDJSON OTLP/JSON event records on stdout instead of human-readable output.
Each record is one log record with a `dash0.cli.otlp_proxy.*` event name.
Stats redraw on stderr is suppressed and `--tail` is rejected with an error (agents already see batches through the structured event stream).

Event names and key attributes:

| `event_name` | Attributes |
|--------------|-----------|
| `dash0.cli.otlp_proxy.started` | `endpoint.http`, `endpoint.grpc`, `dataset`, `profile.name` |
| `dash0.cli.otlp_proxy.forwarded` | `signal` (`logs`, `spans`, `metrics`), `count`, `bytes` |
| `dash0.cli.otlp_proxy.stats` | `logs.rate`, `logs.total`, `logs.failed`, `spans.rate`, `spans.total`, `spans.failed`, `metrics.rate`, `metrics.total`, `metrics.failed` |
| `dash0.cli.otlp_proxy.error` | `error.kind` (per the failure-modes table), `reason`, `code` (HTTP status when available) |
| `dash0.cli.otlp_proxy.shutdown` | `reason` (`signal` or `deadline`), `final_total.logs`, `final_total.spans`, `final_total.metrics` |

Every event record carries the resource attributes `service.name="dash0-cli"` and `service.instance.id=<uuid>` so multiple proxy instances are distinguishable in the event stream.

#### Shutdown

The proxy listens for `SIGINT` (Ctrl-C) and `SIGTERM`.
On signal, it stops accepting new traffic, drains in-flight RPCs and worker queues within a 5-second deadline, emits the `shutdown` event with final cumulative totals, and exits zero.
A drain that hits the deadline still exits zero — the `reason` attribute on the `shutdown` event distinguishes the two cases.

Startup failures (missing profile, both listener ports unavailable) exit non-zero before the banner.

#### Examples

##### Just run it

SDK defaults already point at `127.0.0.1:4318` (HTTP) and `127.0.0.1:4317` (gRPC) so no environment variable change is required on the SDK side.

```bash
$ dash0 -X otlp proxy
dash0 otlp proxy listening — http://127.0.0.1:4318 (OTLP/HTTP), 127.0.0.1:4317 (OTLP/gRPC) — profile: dev (dataset: default)
   logs:    42/s ▁▂▄▆▇ 1234 total
  spans:    18/s ▁▂▃▄▅  540 total
metrics:     0/s ▁▁▁▁▁    0 total
```

##### Override the listener ports

```bash
# Move the HTTP listener; keep the gRPC default.
$ dash0 -X otlp proxy --http-port 8318

# Move both, e.g. when another local Collector is on 4317/4318.
$ dash0 -X otlp proxy --http-port 8318 --grpc-port 8317
```

If a port is already in use, the proxy fails with an actionable error that names the holder (resolved via `lsof` on Unix):

```
HTTP port 4318 is already in use by "otelcol-contrib" (PID 12345)
  Stop that process, or pass --http-port <N> to use another port (cause: …)
```

##### Watch the forwarded data

The `--tail` flag prints every forwarded record on stdout in the same style as the OpenTelemetry Collector's `debug` exporter — useful for verifying SDK output before going to the Dash0 UI.

```bash
$ dash0 -X otlp proxy --tail
dash0 otlp proxy listening — http://127.0.0.1:4318 (OTLP/HTTP), 127.0.0.1:4317 (OTLP/gRPC) — profile: dev (dataset: default)
ResourceLogs #0
Resource attributes:
  service.name: Str("frontend")
ScopeLogs #0
ScopeLogs SchemaURL:
InstrumentationScope dash0-cli v1
LogRecord #0
ObservedTimestamp: 2026-06-12T10:08:42.123Z
Timestamp: 2026-06-12T10:08:42.123Z
SeverityText: INFO
SeverityNumber: 9 (INFO)
Body: Str("Application started successfully")
...
```

##### Tag forwarded data for filtering

The decoration flags upsert attributes onto every forwarded batch at three levels: resource (filterable in Dash0), scope, and per-record.

```bash
# Add a developer-specific tag at the resource level so each developer's
# data is filterable in the Dash0 UI even on a shared backend.
$ dash0 -X otlp proxy \
    --resource-attribute developer=alice \
    --resource-attribute deployment.environment.name=local

# Tag the environment at the resource level (filterable) and mark every
# individual span and log as having flowed through your proxy.
$ dash0 -X otlp proxy \
    --resource-attribute deployment.environment.name=local \
    --span-attribute proxy.tagged=true \
    --log-attribute proxy.tagged=true \
    --metric-attribute proxy.tagged=true

# Override the instrumentation-scope identity on every forwarded batch.
# By default the proxy preserves the SDK's scope name and version; these
# flags explicitly overwrite them.
$ dash0 -X otlp proxy \
    --scope-name dash0-cli-otlp-proxy \
    --scope-version v1
```

Resource attribute keys collide with values the SDK already set; the flag's value wins:

```bash
# The SDK has set service.name=frontend; this overrides it to "frontend-staging".
$ dash0 -X otlp proxy --resource-attribute service.name=frontend-staging
```

##### Agent mode

When `--agent-mode` is active, the proxy emits one NDJSON OTLP/JSON event record per line on stdout. The stats redraw on stderr is suppressed; `--tail` is incompatible (agents already see batches through the structured event stream).

```bash
$ dash0 --agent-mode -X otlp proxy
{"resourceLogs":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"dash0-cli"}},...]},"scopeLogs":[{"scope":{"name":"dash0.cli.otlp_proxy"},"logRecords":[{"timeUnixNano":"...","attributes":[{"key":"endpoint.http","value":{"stringValue":"127.0.0.1:4318"}},...],"eventName":"dash0.cli.otlp_proxy.started"}]}]}]}
{"resourceLogs":[{...,"eventName":"dash0.cli.otlp_proxy.forwarded","attributes":[{"key":"signal","value":{"stringValue":"logs"}},{"key":"count","value":{"intValue":"3"}},...]}]}
...
```

##### Use with `telemetrygen` for a quick smoke test

[`telemetrygen`](https://github.com/open-telemetry/opentelemetry-collector-contrib/tree/main/cmd/telemetrygen) generates synthetic OTLP data, which is convenient for verifying the proxy without running a real SDK.

```bash
# In one terminal: start the proxy.
$ dash0 -X otlp proxy

# In another: send 10 traces over gRPC, 20 logs over HTTP, and 5 metrics over gRPC.
$ telemetrygen traces  --otlp-insecure                  --otlp-endpoint 127.0.0.1:4317 --traces 10
$ telemetrygen logs    --otlp-insecure --otlp-http      --otlp-endpoint 127.0.0.1:4318 --logs 20
$ telemetrygen metrics --otlp-insecure                  --otlp-endpoint 127.0.0.1:4317 --metrics 5
```

The proxy's stats block updates in place as the data flows through, then the records appear in the Dash0 UI under the active profile's dataset.

## Interactive commands

Interactive commands draw a full-screen page on the alternate screen, refresh it on a timer, and exit on `q`, `Esc`, or `Ctrl-C`.
When stdin is not a terminal, or with `--once`, they draw one frame to stdout and exit.

### `k8s pods watch` (experimental)

Watch a Kubernetes pod, or all the pods of a deployment, statefulset, daemonset, replicaset, job, or cronjob, in a full-screen terminal page.
The page shows CPU and memory against their requests and limits, plus requests, errors, duration, and log counts when the pods have spans and logs.
Requires `-X` (or `--experimental`) and authentication, through the active profile, including one you logged in to with `dash0 login`, or through `--api-url` and `--auth-token`.
The cluster must be monitored by the [Dash0 operator](https://github.com/dash0hq/dash0-operator), which collects the pod metrics.

Watch a pod:

```bash
dash0 -X k8s pods watch <pod> -n <namespace>
```

Watch all the pods of a deployment:

```bash
dash0 -X k8s deployments watch <deployment> -n <namespace>
```

Watch the busiest pod's usage at each step instead of the total:

```bash
dash0 -X k8s deployments watch <deployment> -n <namespace> --aggregate max
```

Compare a statefulset's pods, with a line per pod:

```bash
dash0 -X k8s statefulsets watch <statefulset> -n <namespace> --per-pod
```

Match the pod in one cluster only, with a named profile:

```bash
dash0 -X --profile <profile> k8s pods watch <pod> -n <namespace> --cluster <cluster>
```

In the page, `1` to `4` pick 15m, 1h, 6h, or 24h, `r` refreshes, `o`, `t`, and `l` open the pods' metrics, traces, and logs in Dash0 over the same range, and `q` or `Esc` quits.
On a workload's page, `a` cycles through the aggregations and `p` turns the line per pod on and off.
`↑` `↓` (or `k` `j`), `PgUp` `PgDn` (or `b` `space`), and `Home` `End` (or `g` `G`) scroll a page taller than the terminal.
The page refreshes every 30 seconds, and resolves the credentials again each time, so an OAuth access token is renewed while it stays open.
The requests and logs sections show only when the pods have spans or logs in the range.

```bash
dash0 -X k8s pods watch <pod> -n <namespace> [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--namespace`, `-n` | | The pod's namespace (required) |
| `--cluster` | `DASH0_CLUSTER` | Dash0's `k8s.cluster.name`; empty matches the pod in any cluster |
| `--context` | | The kube context, shown in the header |
| `--range` | `1h` | The range the page opens on: `15m`, `1h`, `6h`, or `24h` |
| `--light` | `DITT0_THEME=light` | Draw in Dash0's light colours |
| `--once` | `false` | Draw one frame to stdout and exit, at `COLUMNS` × `LINES` when stdout is not a terminal; `--color none` leaves out the colours |
| `--pause-on-error` | `false` | Wait for a key before exiting on an error, so k9s does not clear it |
| `-o` | `page` | `page` or `json` (default: `json` in agent mode) |
| `--dataset` | | Dataset to query |

#### Workloads

Watch all the pods of a Kubernetes workload together, or compare its pods to find resource pressure and uneven load.

Watch a deployment:

```bash
dash0 -X k8s deployments watch <deployment> -n <namespace>
```

Each workload kind has its own command, which also takes kubectl's singular and short names:

| Workload | Command | Aliases |
|----------|---------|---------|
| Deployment | `k8s deployments watch` | `deployment`, `deploy` |
| StatefulSet | `k8s statefulsets watch` | `statefulset`, `sts` |
| DaemonSet | `k8s daemonsets watch` | `daemonset`, `ds` |
| ReplicaSet | `k8s replicasets watch` | `replicaset`, `rs` |
| Job | `k8s jobs watch` | `job` |
| CronJob | `k8s cronjobs watch` | `cronjob`, `cj` |

They take the flags of `k8s pods watch`, plus `--aggregate` and `--per-pod`.

##### Choose how to view the pods

| View | Flag | Shows at each step |
|------|------|--------------------|
| Total | `--aggregate total` (default) | The pods' values added up |
| Average | `--aggregate avg` | The mean across the pods |
| Minimum | `--aggregate min` | The lowest value across the pods |
| Maximum | `--aggregate max` | The highest value across the pods |
| Per pod | `--per-pod` | A line for each of the 8 busiest pods |

In the page, `a` cycles through total, average, minimum, and maximum, and `p` turns the line per pod on and off.
Switching the aggregation queries Dash0 again.

Show the highest CPU and memory usage across a deployment's pods:

```bash
dash0 -X k8s deployments watch <deployment> -n <namespace> --aggregate max
```

Compare the pods of a statefulset:

```bash
dash0 -X k8s statefulsets watch <statefulset> -n <namespace> --per-pod
```

Match the deployment in one cluster only:

```bash
dash0 -X k8s deployments watch <deployment> -n <namespace> --cluster <cluster>
```

##### Read the page

The header shows how many of the workload's pods are in Kubernetes' Running phase.

The CPU and memory charts show usage against the pods' requests and limits.
Under `avg`, `min`, and `max`, usage, requests, and limits are each aggregated on their own, so the highest CPU usage and the highest CPU limit can belong to different pods.
For the same reason, the share of the request shows only under `total`.

The share of the limit is each pod's usage over its own limit, never one aggregate over another, and the page shows the highest share any pod reaches:

- Above 80 percent of its limit, it turns yellow.
- Above 90 percent of its limit, it turns red.
- When only some pods have a limit, the workload has no limit line, and the page says so, but the pods with a limit still count toward the share.

A pod has a limit only when every container has one above zero, as in Dash0's Kubernetes pages, because a container without a limit can use the whole node.

The per-pod view shows up to 8 pods:

- For CPU and memory, the pods with the highest share of their limits come first, then the pods without a limit, by usage.
- For requests and duration, the pods with the highest mean come first.

When the pods are in more than one cluster and `--cluster` is not set, each pod's name starts with its cluster, as in `<cluster>/<pod>`.

The request rate follows the aggregation.
The errors line shows only under `total` and `max`: a pod that served no failed request has no error series, so an average or minimum would leave it out and read too high.
The error rate, the percentage of all the workload's requests that failed, and the duration percentiles always cover the whole workload.
The Errors chart shows that error rate over the range, between Requests and Duration as in Dash0's service catalog, or says that no request failed.
On a terminal at least 102 columns wide the three charts sit side by side at the same height, and on a narrower one they stack.

#### JSON output

Print the series and Dash0 links as JSON (the default in agent mode):

```bash
$ dash0 -X k8s pods watch <pod> -n <namespace> -o json --range 15m
{
  "namespace": "<namespace>",
  "kind": "pod",
  "name": "<pod>",
  "pod": "<pod>",
  "step": "1m0s",
  "timestamps": ["2026-11-12T19:00:00Z", ...],
  "series": {"cpu": [0.12, ...], "cpuUtil": [0.31, ...], "mem": [...], "requests": [...], "errorRate": [...], "logs:ERROR": [...], ...},
  "links": {"metrics": "https://app.dash0.com/goto/metrics/query-builder?...", "traces": "...", "logs": "..."}
}
```

`cpuUtil` and `memUtil` are the share of the limit, from 0 to 1, and `errorRate` is the percentage of requests that failed.
A workload's JSON has no `pod` field, and adds `aggregate`, the aggregation its series use, and a `pods` series with the number of running pods.
With `--per-pod`, it also has a `<key>Pods:<pod>` series for each pod, such as `cpuPods:<pod>`, or `cpuPods:<cluster>/<pod>` without `--cluster`.
`failed` lists the panels whose query failed, such as `["p99"]`, and is left out when every panel loaded.
The command exits 0 when at least one panel loaded, and non-zero when none did.

#### Metric semantics

The page queries `POST /api/prometheus/api/v1/query_range`, matching the pod on `k8s_namespace_name` and `k8s_pod_name`, or a workload's pods on `k8s_<kind>_name`, such as `k8s_deployment_name` (and on `k8s_cluster_name` with `--cluster`):

| Section | Metrics |
|---------|---------|
| CPU | `k8s.pod.cpu.usage`, `k8s.container.cpu_request`, `k8s.container.cpu_limit` |
| Memory | `k8s.pod.memory.working_set`, `k8s.container.memory_request`, `k8s.container.memory_limit` |
| Requests | Rate, errors, and duration p50, p95, and p99 of the pods' `SERVER` spans, from `dash0.spans` and `dash0.spans.duration` |
| Logs | Log records per step by `otel_log_severity_range`, from `dash0.logs` |
| Pods | A workload's running pods, from `k8s.pod.phase` |

Dash0 aggregates the pods in the query, so switching the aggregation sends the queries again.
Each usage gauge is taken once per pod, and each request and limit once per container, before they are added up, so a pod whose resource attributes changed is not counted twice.
Without `--cluster`, a workload or pod of the same name in different clusters is added together; pass `--cluster` to match one cluster.
The completeness of a pod's limit is checked against its containers in `k8s.container.restarts`.

The charts draw thin braille lines, Ditt0's Dots line type, with a 2 × 4 grid of dots in each cell.

#### k9s plugin

Add the page to k9s' `plugins.yaml` (`k9s info` prints where it is) to open it on the selected pod, container, or workload with `Shift-D`:

```yaml
plugins:
  dash0-pod-metrics:
    shortCut: Shift-D
    description: Dash0 metrics
    scopes:
      - pods
    command: dash0
    background: false
    confirm: false
    args: [-X, k8s, pods, watch, -o, page, --pause-on-error, --context, $CONTEXT, --cluster, $CONTEXT, -n, $NAMESPACE, $NAME]
  dash0-container-metrics:
    shortCut: Shift-D
    description: Dash0 metrics
    scopes:
      - containers
    command: dash0
    background: false
    confirm: false
    args: [-X, k8s, pods, watch, -o, page, --pause-on-error, --context, $CONTEXT, --cluster, $CONTEXT, -n, $NAMESPACE, $POD]
  dash0-workload-metrics:
    shortCut: Shift-D
    description: Dash0 metrics
    scopes:
      - deployments
      - statefulsets
      - daemonsets
      - replicasets
      - jobs
      - cronjobs
    command: dash0
    background: false
    confirm: false
    args: [-X, k8s, $RESOURCE_NAME, watch, -o, page, --pause-on-error, --context, $CONTEXT, --cluster, $CONTEXT, -n, $NAMESPACE, $NAME]
```

k9s passes the workload's resource as `$RESOURCE_NAME`, such as `deployments`, which names its command group.

`-o page` keeps the page when k9s runs inside an AI agent's environment, where agent mode would default to JSON.

The example uses `$CONTEXT` as the cluster filter.
Your kubeconfig context name must exactly match the `k8s.cluster.name` value reported to Dash0.

`--context` only sets the context shown in the header; it does not filter metrics.
Without `--cluster`, the page includes matching pods across clusters, which can combine metrics from workloads with the same name and namespace.

Use these commands to compare your kubeconfig context names with the cluster names in Dash0:

```bash
kubectl config get-contexts -o name
```

```bash
dash0 metrics instant --promql 'count by (k8s_cluster_name) ({otel_metric_name="k8s.pod.phase"})' --column k8s_cluster_name
```

##### When context and cluster names differ

If your context name differs from the cluster name in Dash0 (for example, an EKS context named `arn:aws:eks:...`), you can read the cluster name from the Dash0 operator configuration.
Replace the `command` and `args` fields of `dash0-workload-metrics` with:

```yaml
    command: bash
    args:
      - -c
      - exec dash0 -X k8s "$1" watch -o page --pause-on-error --context "$2" -n "$3" "$4" --cluster "$(kubectl --context "$2" get dash0operatorconfigurations -o jsonpath='{.items[0].spec.clusterName}' 2>/dev/null)"
      - dash0
      - $RESOURCE_NAME
      - $CONTEXT
      - $NAMESPACE
      - $NAME
```

For `dash0-pod-metrics`, replace `$RESOURCE_NAME` with `pods`.
For `dash0-container-metrics`, replace `$RESOURCE_NAME` with `pods` and `$NAME` with `$POD`.

This configuration requires `bash`, `kubectl`, and permission to read `dash0operatorconfigurations` in the selected cluster.

> [!WARNING]
> If the lookup fails or returns an empty cluster name, no cluster filter is applied.
> The page may then combine metrics from matching workloads across clusters.

Alternatively, copy the plugin into k9s' per-context `clusters/<cluster>/<context>/plugins.yaml` and replace `$CONTEXT` after `--cluster` with the cluster name reported to Dash0.
To use a specific Dash0 profile for that context, add `--profile <profile>` before `k8s`.

## Organizational commands

Organizational commands manage entities (teams, members, notification channels, datasets, auth tokens, Agent0 skills, AutoMerge settings, AWS metric scrape configs, AWS log-group policies) that are scoped to the organization, not to a dataset.
They share a common set of characteristics:
- No `--dataset` flag.
- All are experimental and require the `-X` flag.
- Use `api-url` and `auth-token`.

Most organizational commands use flag-based input.
Notification channels, datasets, auth tokens, Agent0 skills, AWS metric scrape configs, and AWS log-group policies are exceptions: they use file-based input (`-f`) and support `--dry-run`.

### `notification-channels list` (experimental)

List all notification channels in the organization.

```bash
dash0 -X notification-channels list [-o <format>] [--skip-header] [--column <col>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `-o` | `table` | Output format: `table`, `json`, `yaml`, or `csv` |
| `--skip-header` | `false` | Omit the header row from `table` and `csv` output |
| `--column` | | Column to display (repeatable; `table` and `csv` only) |

Example:

```bash
$ dash0 -X notification-channels list
NAME                  TYPE         ID                  ORIGIN                  URL
Slack Alerts          slack        abc-123-def-456     dash0-cli_slack-alerts  https://app.dash0.com/goto/settings/notifications?channel_id=abc-123-def-456
PagerDuty On-Call     pagerduty    def-456-ghi-789     -                       https://app.dash0.com/goto/settings/notifications?channel_id=def-456-ghi-789
Email Digest          email_v2     ghi-789-jkl-012     -                       https://app.dash0.com/goto/settings/notifications?channel_id=ghi-789-jkl-012
```

Column aliases: `name` / `channel name`, `type` / `channel type`, `id` / `channel id`, `origin`, `url`.

Aliases: `ls`

### `notification-channels get` (experimental)

Get a notification channel definition by ID or origin.

```bash
dash0 -X notification-channels get <id> [-o <format>]
```

The `<id>` argument can be a notification channel ID or origin.

Example:

```bash
$ dash0 -X notification-channels get <id>
Kind:  Dash0NotificationChannel
Name:  Slack Alerts
Type:  slack
ID:    abc-123-def-456
Origin: dash0-cli_slack-alerts
URL:   https://app.dash0.com/goto/settings/notifications?channel_id=abc-123-def-456
```

Use `-o yaml` to get the full CRD definition:

```bash
$ dash0 -X notification-channels get <id> -o yaml
kind: Dash0NotificationChannel
metadata:
  name: Slack Alerts
  labels:
    dash0.com/id: abc-123-def-456
    dash0.com/origin: dash0-cli_slack-alerts
spec:
  type: slack
  config: ...
```

### `notification-channels create` (experimental)

Create a notification channel from a YAML or JSON definition file.
The channel is created or replaced by PUT, following the [routing rule](#routing-rule).
A definition without `dash0.com/origin` gets an inferred origin, so creating it again updates the same channel.
A definition carrying a non-empty `spec.routing.assets` triggers a warning: the field is API-managed (a server-derived back-reference) and ignored on write, and existing bindings are unaffected.
Bind check rules via their `dash0.com/notification-channel-ids` annotation, and synthetic checks via their `spec.notifications.channels`.
Exported definitions never carry the field — `get` and `list` omit `spec.routing.assets` from `-o yaml` and `-o json` output — so get → edit → apply/update roundtrips stay warning-free.
The same warning applies to `notification-channels update` and `apply`.

```bash
dash0 -X notification-channels create -f <file> [--dry-run]
```

| Flag | Description |
|------|-------------|
| `-f` | Path to YAML or JSON definition file (use `-` for stdin) |
| `--dry-run` | Validate without creating |

Create from a YAML file:

```bash
$ dash0 -X notification-channels create -f channel.yaml
Notification channel "Slack Alerts" created (id: abc-123).
```

Create from stdin (the `cat | dash0 …` pipeline is a single command):

```bash
cat channel.yaml | dash0 -X notification-channels create -f -
```

Validate without creating:

```bash
$ dash0 -X notification-channels create -f channel.yaml --dry-run
Dry run: notification channel definition is valid
```

Aliases: `add`

### `notification-channels update` (experimental)

Update an existing notification channel from a YAML or JSON definition file.
If the ID argument is omitted, `update` reads the file's `dash0.com/id` label first, then its `dash0.com/origin` label when the id is not found, as `apply` does; a file with neither fails.

```bash
dash0 -X notification-channels update [id] -f <file> [--dry-run]
```

Update a notification channel from a file:

```bash
dash0 -X notification-channels update <id> -f channel.yaml
```

Update using the origin from the file:

```bash
dash0 -X notification-channels update -f channel.yaml
```

### `notification-channels delete` (experimental)

Delete a notification channel by ID or origin.
Prompts for confirmation unless `--force` is passed.

```bash
dash0 -X notification-channels delete <id> [--force]
```

Example:

```bash
$ dash0 -X notification-channels delete <id> --force
Notification channel deleted (id: <id>).
```

Aliases: `remove`

### `datasets list` (experimental)

List all datasets in the organization.

```bash
dash0 -X datasets list [-o <format>] [--skip-header] [--column <col>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `-o` | `table` | Output format: `table`, `wide`, `json`, `yaml`, or `csv` |
| `--skip-header` | `false` | Omit the header row from `table`, `wide`, and `csv` output |
| `--column` | | Column to display (repeatable; `table`, `wide`, and `csv` only) |

The `wide` and `csv` formats add an `ORIGIN` column.

Example:

```bash
$ dash0 -X datasets list
NAME        ID
Default     default
Staging     staging
```

Aliases: `ls`

### `datasets get` (experimental)

Get a dataset definition by slug or origin.

```bash
dash0 -X datasets get <id> [-o <format>]
```

Example:

```bash
$ dash0 -X datasets get <id>
Kind:   Dash0Dataset
Name:   Staging
ID:     staging
Origin: dash0-cli_staging
```

Use `-o yaml` to get the full definition, suitable for editing and re-applying.

### `datasets create` (experimental)

Create a dataset from a YAML or JSON definition file.
The slug, in `spec.slug` or `metadata.labels["dash0.com/id"]`, is required and cannot change after creation.
If a dataset with that slug already exists, the command updates it.
Otherwise it creates the dataset by its `dash0.com/origin`, or by the origin it infers from the slug, as `apply` does.
If the slug belongs to a dataset deleted in the last 30 days, the command restores that dataset: a view created in it before the delete is back after the create.
Only the creation time and the version reset, and the settings come from the request.
`apiVersion: dash0.com/v1alpha1` is required.
A dataset document has no telemetry filters, and creating or updating a dataset never changes them.

```bash
dash0 -X datasets create -f <file> [--dry-run]
```

| Flag | Description |
|------|-------------|
| `-f` | Path to YAML or JSON definition file (use `-` for stdin) |
| `--dry-run` | Validate without creating |

Create from a YAML file:

```bash
$ dash0 -X datasets create -f dataset.yaml
Dataset "Staging" created (id: staging)
```

Validate without creating:

```bash
$ dash0 -X datasets create -f dataset.yaml --dry-run
Dry run: dataset definition is valid
```

Aliases: `add`

### `datasets update` (experimental)

Update an existing dataset from a YAML or JSON definition file.
If the ID argument is omitted, the slug is extracted from the file content; a file without a slug fails, as in `apply`.
The argument can be the slug or the origin; an origin must match the origin in the file when the file has one.
The dataset must already exist: the command fails with a "not found" error instead of creating it.
A `spec` field left out of the file keeps its stored value, so a file with only `spec.retention.logs` changes only that field.
`--dry-run` shows the same result: the file merged onto the stored dataset.
A missing or unknown `apiVersion` fails before any API call.
The output is a unified diff of the before and after states.

```bash
dash0 -X datasets update [id] -f <file> [--dry-run]
```

Update a dataset from a file:

```bash
dash0 -X datasets update -f dataset.yaml
```

### `datasets delete` (experimental)

Delete a dataset by slug or origin.
Prompts for confirmation unless `--force` is passed.
In agent mode (`--agent-mode` or `DASH0_AGENT_MODE=1`, also auto-detected from agent env vars like `CLAUDE_CODE`), `datasets delete` requires an explicit `--force` and otherwise refuses with an error.
A delete starts the 30-day countdown to removing the dataset and its assets, so, like `dash0 logout`, it needs deliberate intent instead of the usual agent-mode auto-confirmation.
The `default` dataset cannot be deleted: the API answers with a 400 error.
The API answers a slug that does not exist with 2xx, so `delete <typo>` prints `deleted` and exits 0.

Deletion is soft.
Dash0 keeps the dataset for 30 days, and creating a dataset with the same slug in that time restores it: a view created in the dataset before the delete is back after the create.
Only the creation time and the version reset, and the settings come from the request.
After 30 days, Dash0 removes the dataset, its permissions, and its assets.
Dashboards, check rules, synthetic checks, and views are kept until then.
Telemetry is removed as its retention expires, not by the delete.

```bash
dash0 -X datasets delete <id> [--force]
```

Example:

```bash
$ dash0 -X datasets delete <id>
Are you sure you want to delete dataset "<id>"? Dashboards, check rules, synthetic checks and views are kept for 30 days; creating the same slug within that time restores them. Telemetry is removed as its retention expires. [y/N]: y
Dataset "<id>" deleted
```

Aliases: `remove`

### `agent0 skills list` (experimental)

List the Agent0 custom skills you can read in the organization.

```bash
dash0 -X agent0 skills list [-o <format>] [--skip-header] [--column <col>] [--origin-prefix <prefix>] [--enabled[=false]]
```

| Flag | Default | Description |
|------|---------|-------------|
| `-o` | `table` | Output format: `table`, `wide`, `json`, `yaml`, or `csv` |
| `--skip-header` | `false` | Omit the header row from `table`, `wide`, and `csv` output |
| `--column` | | Column to display (repeatable; `table`, `wide`, and `csv` only) |
| `--origin-prefix` | | Only list skills whose origin starts with this prefix |
| `--enabled` | | Only list skills that are on (`--enabled`) or off (`--enabled=false`) for you; omit to list both |

The `wide` and `csv` formats add `ORIGIN` and `ENABLED` columns.
A skill is on or off per user; for an API token without a user, every readable skill counts as enabled.

Example:

```bash
$ dash0 -X agent0 skills list
NAME              ID
incident-triage   cskl_01jb8k3m4n5p6q7r8s9t0v1w2x
release-notes     cskl_01jb8k3m4n5p6q7r8s9t0v1w2y
```

Aliases: `ls`

### `agent0 skills get` (experimental)

Get an Agent0 custom skill, including its files and permissions, by ID or origin.

```bash
dash0 -X agent0 skills get <id> [-o <format>]
```

Example:

```bash
$ dash0 -X agent0 skills get dash0-cli_incident-triage
Kind:    Dash0Skill
Name:    incident-triage
ID:      cskl_01jb8k3m4n5p6q7r8s9t0v1w2x
Origin:  dash0-cli_incident-triage
Enabled: true
Files:
  SKILL.md
  references/runbook.md
```

Use `-o yaml` to get the full definition, suitable for editing and re-applying.
`spec.permissions`, `defaultEnabled` included, round-trips through the export.

### `agent0 skills create` (experimental)

Create an Agent0 custom skill from a YAML or JSON definition file.
The file must carry a `SKILL.md` in `spec.files`; the skill's name is the `name` in its frontmatter.
The command follows the [routing rule](#routing-rule): it reads `dash0.com/id` first and updates the skill at that id when it exists, and otherwise writes by `dash0.com/origin` or by the origin it infers from the skill name.
`spec.source` and `metadata.annotations["dash0.com/enabled"]` are never sent.

```bash
dash0 -X agent0 skills create -f <file> [--dry-run]
```

| Flag | Description |
|------|-------------|
| `-f` | Path to YAML or JSON definition file (use `-` for stdin) |
| `--dry-run` | Validate without creating |

Create from a YAML file:

```bash
$ dash0 -X agent0 skills create -f skill.yaml
Agent0 skill "incident-triage" created (id: dash0-cli_incident-triage)
```

A name another skill already uses fails with a hint:

```bash
$ dash0 -X agent0 skills create -f skill.yaml
Error: another Agent0 skill in this organization is already named "incident-triage":
  dash0 api error: Bad Request: ... Skill names must be unique per organization. (status: 400)
Hint: the name comes from the SKILL.md frontmatter and is unique per organization. Rename the skill, delete the other one, or set the other skill's metadata.labels["dash0.com/origin"] in this document to update it instead
```

Aliases: `add`

### `agent0 skills update` (experimental)

Update an existing Agent0 custom skill from a YAML or JSON definition file.
If the ID argument is omitted, the file's `dash0.com/id` is read first, then its `dash0.com/origin` when the id is not found, as `apply` does.
The skill must already exist: the command fails with a "not found" error instead of creating it.
The files in the definition replace the stored files.
When `spec.permissions` is absent, the stored grants stay unchanged.
A member who sets `defaultEnabled` on a grant they may not change gets an error that says which grants they may change.
The output is a unified diff of the before and after states; `--dry-run` shows it without updating.

```bash
dash0 -X agent0 skills update [id] -f <file> [--dry-run]
```

Update a skill from a file:

```bash
dash0 -X agent0 skills update -f skill.yaml
```

### `agent0 skills delete` (experimental)

Delete an Agent0 custom skill by ID or origin.
Prompts for confirmation unless `--force` is passed.

```bash
dash0 -X agent0 skills delete <id> [--force]
```

Example:

```bash
$ dash0 -X agent0 skills delete dash0-cli_incident-triage --force
Agent0 skill "dash0-cli_incident-triage" deleted
```

Aliases: `remove`

### `auth-tokens list` (experimental)

List all auth tokens in the organization.
The output never contains a secret.

```bash
dash0 -X auth-tokens list [-o <format>] [--skip-header] [--column <col>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `-o` | `table` | Output format: `table`, `wide`, `json`, `yaml`, or `csv` |
| `--skip-header` | `false` | Omit the header row from `table`, `wide`, and `csv` output |
| `--column` | | Column to display (repeatable; `table`, `wide`, and `csv` only) |

The `wide` and `csv` formats add an `ORIGIN` column.

```bash
$ dash0 -X auth-tokens list
NAME            ID                                    ACTIONS
CI ingest       6f1c0d1e-5b7a-4c2e-9a51-2b0c6c4b8a10  ingest:*
Read-only API   0b7e5d2a-1c3f-4e8a-9b6d-2f4a8c1e7d90  *:read
```

Aliases: `ls`

### `auth-tokens get` (experimental)

Get an auth token by ID or origin.
The output never contains the secret: the API returns it only when the token is created.

```bash
dash0 -X auth-tokens get <id> [-o <format>]
```

```bash
$ dash0 -X auth-tokens get <id>
Kind:    Dash0AuthToken
Name:    CI ingest
ID:      6f1c0d1e-5b7a-4c2e-9a51-2b0c6c4b8a10
Origin:  dash0-cli_ci-ingest
Actions: ingest:*
Created: 2026-10-01 10:00:00
```

Use `-o yaml` to get a definition you can edit and pass to `auth-tokens update`.

### `auth-tokens create` (experimental)

Create an auth token from a YAML or JSON definition file.
`apply` does not accept auth tokens yet, so this is the only way to create one from a file.

```bash
dash0 -X auth-tokens create -f <file> [--secret-file <path>] [--allow-all-actions] [--dry-run] [-o <format>]
```

| Flag | Description |
|------|-------------|
| `-f` | Path to YAML or JSON definition file (use `-` for stdin) |
| `--secret-file` | Write the secret to this new file, readable only by you |
| `--allow-all-actions` | Allow the definition to grant the `*` action |
| `--dry-run` | Validate without creating |
| `-o` | Output format: `table`, `json`, or `yaml`; `json` and `yaml` never contain the secret |

Definition:

```yaml
apiVersion: dash0.com/v1alpha1
kind: Dash0AuthToken
metadata:
  name: CI ingest
  labels:
    dash0.com/origin: dash0-cli_ci-ingest
spec:
  actions:
    - ingest:*
  scope:
    datasets:
      restriction: restricted
      slugs:
        - default
```

The API returns a token's secret only in the response that creates it, so `create` delivers the secret before it returns, and decides where to deliver it before it calls the API:

- On an interactive terminal, with agent mode off and the default output format, `create` prints the secret once on stdout and warns on stderr that it is shown only once.
- With `--secret-file <path>`, `create` writes the secret and a newline to a new file with mode `0600`.
  The path must not exist, so a symlink is refused too.
  A path inside a git repository is refused unless git ignores it.
  In CI, write the secret outside the checkout, for example to `$RUNNER_TEMP` on GitHub Actions.
- In a pipe, in CI, in agent mode, or with `-o json` or `-o yaml`, `--secret-file` is required.
  Without it, `create` fails before it creates anything.
  `--dry-run` creates nothing, so it does not need `--secret-file`.

If the secret cannot be written or printed after the token is created, `create` deletes the token again and fails, because nobody would hold its secret.
This cannot cover a `create` that stops before the API response arrives, for example after Ctrl-C or a network drop.
The token can then exist with a secret nobody holds.
Find it with `auth-tokens list` and delete it with `auth-tokens delete`.

`metadata.name` and `spec.actions` are required.
`dash0.com/origin` is optional.
When it is absent, Dash0 assigns an origin, so each `create` makes a new token.
An origin that already exists is refused: use `auth-tokens update` to change that token.
The `*` action gives the token full access to the organization, including its auth tokens, so granting it needs `--allow-all-actions`.
`--force` and agent mode do not grant it.

Create a token on an interactive terminal:

```bash
$ dash0 -X auth-tokens create -f token.yaml
Auth token "CI ingest" created (id: 6f1c0d1e-5b7a-4c2e-9a51-2b0c6c4b8a10, origin: dash0-cli_ci-ingest)
Store this secret now: it is shown only once, and Dash0 cannot show it again.
auth_...
```

Create a token in CI and write the secret to a file:

```bash
$ dash0 -X auth-tokens create -f token.yaml --secret-file "$RUNNER_TEMP/ingest-token"
Auth token "CI ingest" created (id: 6f1c0d1e-5b7a-4c2e-9a51-2b0c6c4b8a10, origin: dash0-cli_ci-ingest)
Secret written to /home/runner/work/_temp/ingest-token
```

Aliases: `add`

### `auth-tokens update` (experimental)

Update an existing auth token from a YAML or JSON definition file.
If the ID argument is omitted, the origin or ID is taken from the file.
The token must exist: `update` fails with "not found" and never creates a token.
The secret does not change and is never shown.
A `spec` field left out of the file keeps its stored value.
Granting the `*` action needs `--allow-all-actions`, as for `create`.
The output is a unified diff of the before and after states.

```bash
dash0 -X auth-tokens update [id] -f <file> [--allow-all-actions] [--dry-run]
```

Rename a token from an exported definition:

```bash
$ dash0 -X auth-tokens update -f token.yaml
--- Auth token (before)
+++ Auth token (after)
@@ -3,7 +3,7 @@
 metadata:
   labels:
     dash0.com/origin: dash0-cli_ci-ingest
-  name: CI ingest
+  name: CI ingest (staging)
 spec:
   actions:
   - ingest:*
```

### `auth-tokens delete` (experimental)

Delete an auth token by ID or origin.
Anything that uses the token loses access at once, and the deletion cannot be undone.
Prompts for confirmation unless `--force` is passed.
In agent mode, `auth-tokens delete` requires an explicit `--force`, as `datasets delete` does.
The last auth token of an organization cannot be deleted: the API answers with a 400 error.
With `--force`, a token that is already gone counts as deleted.

```bash
dash0 -X auth-tokens delete <id> [--force]
```

```bash
$ dash0 -X auth-tokens delete <id> --force
Auth token "<id>" deleted
```

Aliases: `remove`

### `automerge settings get` (experimental)

Show the AutoMerge settings of a repository: the bot mode, the trigger, the scoring criteria and their thresholds, the path rules, and the reviewer.

```bash
dash0 -X automerge settings get <owner/repo | repository-id> [-o <format>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `-o` | `table` | Output format: `table`, `json`, or `yaml` |

The repository is named by its `owner/repo` slug, matched case-insensitively, or by the id in its `dash0.com/id` label.
A repository that was never configured shows the defaults instead of an error.
A slug AutoMerge does not observe fails with `repository "<owner/repo>" not found`.

```bash
$ dash0 -X automerge settings get acme/api
Repository: acme/api
Repository ID: 0b7f1c2e-4a5d-4e8f-9c61-2d3a4b5c6d7e
Version: 2
Bot mode: auto_approve
Trigger: auto
Wait for checks: true
Score threshold: 75
Criteria (defaults):
  Blast radius (weight 0.34, no floor)
  Evidence quality (weight 0.33, no floor)
  Change footprint (weight 0.33, no floor)
Path rules: none
Reviewer: disabled
Updated: 2026-01-12 10:30:00
```

`Score threshold` is `spec.softThreshold`, the overall score a pull request needs. Each criterion's `threshold` is its floor and `multiplier` its weight.
The coloured score bands in the AutoMerge UI are display only and cannot be configured.

Use `-o yaml` to get a definition that `automerge settings update -f` accepts unchanged:

```bash
dash0 -X automerge settings get acme/api -o yaml > automerge.yaml
```

### `automerge settings update` (experimental)

Replace the AutoMerge settings of a repository with the settings in a YAML or JSON file.
The whole spec is replaced, so start from `get -o yaml`: `botMode`, `triggerMode`, `waitForChecks`, `softThreshold`, and `softRiskCriteria` are required, and an unknown field under `spec` is rejected before any API call.
Changing settings needs an organization admin, or an API token whose actions include `*`.

If the repository argument is omitted, it is taken from the document's `dash0.com/id` label, or else from `metadata.name`.
When both an argument and the label are given, they must name the same repository.

The exported `metadata.labels["dash0.com/version"]` makes the write conditional: if someone changed the settings since that version, the update fails and asks you to export them again.
Remove the label to overwrite the settings regardless.

`spec.protectedPaths` is deprecated in favour of `protected` path rules, and is written to mirror the `protected` rules that name no authors.
A pattern in it that no `protected` rule covers is added as a new `protected` rule, with a warning, so a path is never un-protected by accident.
To stop protecting a path, remove it from both the rule and `spec.protectedPaths`.
A file without `spec.pathRules` is rejected when the repository has `protected` rules, since the update would remove them; set `pathRules: []` to remove every path rule on purpose.

The output is a unified diff of the spec before and after.
[`apply`](#apply) accepts the same file, so the settings can live in git next to other assets.

```bash
dash0 -X automerge settings update [owner/repo | repository-id] -f <file> [--dry-run]
```

| Flag | Description |
|------|-------------|
| `-f` | Path to YAML or JSON definition file (use `-` for stdin) |
| `--dry-run` | Show the diff without applying it |

Raise the score a pull request needs from 75 to 80:

```bash
$ dash0 -X automerge settings update -f automerge.yaml
--- AutoMerge settings (before)
+++ AutoMerge settings (after)
@@ -46,6 +46,6 @@
   tools:
   - pr_files
   - git_diff_base
-softThreshold: 75
+softThreshold: 80
 triggerMode: auto
 waitForChecks: true
AutoMerge settings "acme/api" updated (version 3)
```

Preview the change without applying it:

```bash
dash0 -X automerge settings update -f automerge.yaml --dry-run
```

### `aws-metric-scrape-configs get` (experimental)

Show the CloudWatch metric scrape config of an AWS integration.

```bash
dash0 -X aws-metric-scrape-configs get <integration-id> [-o <format>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `-o` | `table` | Output format: `table`, `json`, or `yaml` |

Every AWS integration has a config, so an integration without one shows no namespaces instead of an error.
An unknown integration id fails with `AWS integration "<id>" not found`.

```bash
$ dash0 -X aws-metric-scrape-configs get 27755ed0-0009-422d-8c11-19c6dd72df98
Kind: AWS metric scrape config
Integration: production-account
Integration ID: 27755ed0-0009-422d-8c11-19c6dd72df98
Dataset: default
Origin: api-f5036b48-c11d-4998-a8f2-9dcb6f95dccd
Namespaces:
  AWS/Lambda (2 metrics)
  AWS/SQS (2 metrics)
Created: 2026-10-29 10:52:45
Updated: 2026-10-29 10:52:45
```

Use `-o yaml` to get a definition that `aws-metric-scrape-configs update -f` and `apply -f` accept unchanged:

```bash
dash0 -X aws-metric-scrape-configs get 27755ed0-0009-422d-8c11-19c6dd72df98 -o yaml > scrape-config.yaml
```

### `aws-metric-scrape-configs update` (experimental)

Replace the CloudWatch metric scrape config of an AWS integration with the config in a YAML or JSON file.
There is no `create`: each integration has exactly one config, and `update` replaces it whether or not the integration had one.
If the integration id argument is omitted, it is taken from the document's `dash0.com/id` label; when both are given, they must match.
The document is validated before any API call, as described for [`apply`](#apply).
The output is a unified diff of the before and after states, or `created` when the integration had no config before.

```bash
dash0 -X aws-metric-scrape-configs update [integration-id] -f <file> [--dry-run]
```

| Flag | Description |
|------|-------------|
| `-f` | Path to YAML or JSON definition file (use `-` for stdin) |
| `--dry-run` | Show the diff without applying it |

Stop scraping the `AWS/SQS` namespace by removing it from an exported config:

```bash
$ dash0 -X aws-metric-scrape-configs update -f scrape-config.yaml
--- AWS metric scrape config (before)
+++ AWS metric scrape config (after)
@@ -7,8 +7,4 @@
     - Errors
     - Invocations
     namespace: AWS/Lambda
-  - metrics:
-    - ApproximateAgeOfOldestMessage
-    - NumberOfMessagesSent
-    namespace: AWS/SQS
```

Preview the change without applying it:

```bash
dash0 -X aws-metric-scrape-configs update -f scrape-config.yaml --dry-run
```

### `aws-metric-scrape-configs delete` (experimental)

Clear the CloudWatch metric scrape config of an AWS integration.
Dash0 stops scraping CloudWatch metrics for the integration, and the integration itself is kept.
Prompts for confirmation unless `--force` is passed.
With `--force`, an integration that no longer exists counts as cleared.

```bash
dash0 -X aws-metric-scrape-configs delete <integration-id> [--force]
```

```bash
$ dash0 -X aws-metric-scrape-configs delete 27755ed0-0009-422d-8c11-19c6dd72df98 --force
AWS metric scrape config of integration "27755ed0-0009-422d-8c11-19c6dd72df98" cleared
```

Aliases: `remove`

### `aws-log-group-policies get` (experimental)

Show the log-group instrumentation policy of an AWS integration.

```bash
dash0 -X aws-log-group-policies get <integration-id> [-o <format>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `-o` | `table` | Output format: `table`, `json`, or `yaml` |

An integration that never had a policy fails with a not-found error.
A deleted policy is still shown, with its deletion time and disposition.

```bash
$ dash0 -X aws-log-group-policies get 27755ed0-0009-422d-8c11-19c6dd72df98
Kind: AWS log-group policy
Integration ID: 27755ed0-0009-422d-8c11-19c6dd72df98
Dataset: default
Origin: dash0-cli_4e71485746a455ba40ef4c1ebdf6ac09
Revision: 3
On no longer matching: keep
Rules (any rule matches; all conditions of a rule must hold):
  1. dash0.cloud.tags.team is_one_of [checkout, payments] AND dash0.cloud.tags.env is "production"
  2. dash0.cloud.tags.dash0-forward is_set
Created: 2026-11-17 09:00:00
Updated: 2026-11-18 10:30:00
```

Use `-o yaml` to get a definition that `aws-log-group-policies update -f` and `apply -f` accept unchanged:

```bash
dash0 -X aws-log-group-policies get 27755ed0-0009-422d-8c11-19c6dd72df98 -o yaml > policy.yaml
```

### `aws-log-group-policies update` (experimental)

Create or replace the log-group instrumentation policy of an AWS integration with the policy in a YAML or JSON file, and recreate a deleted one.
There is no `create`: `update` creates the policy when the integration has none.
If the integration id argument is omitted, it is taken from the document's `dash0.com/id` label; when both are given, they must match.
The document is validated before any API call, as described for [`apply`](#apply).
The file replaces the stored policy, including a change made in the UI since the export; a `dash0.com/version` in the file is ignored.
The write expects the revision the CLI read just before it, so a policy that changes in between fails with an error that asks you to re-run the command.
An unknown integration fails with the AWS integration not found; `--dry-run` cannot detect it and shows the policy as created.
The output is a unified diff of the before and after states, or `created` when the integration had no policy or a deleted one.

```bash
dash0 -X aws-log-group-policies update [integration-id] -f <file> [--dry-run]
```

| Flag | Description |
|------|-------------|
| `-f` | Path to YAML or JSON definition file (use `-` for stdin) |
| `--dry-run` | Show the diff without applying it |

### `aws-log-group-policies delete` (experimental)

Delete the log-group instrumentation policy of an AWS integration.
The integration itself is kept.
By default the log groups the policy forwards keep forwarding.
With `--remove-forwarding`, Dash0 removes their subscription filters, and the confirmation prompt says so.
In agent mode, `--remove-forwarding` requires an explicit `--force` and otherwise refuses before any API call; a delete that keeps forwarding is confirmed automatically, as other deletes are.
Log groups selected by hand keep forwarding either way.
Prompts for confirmation unless `--force` is passed.
The CLI reads the policy first and deletes it at that revision, so a policy that changes in between fails with an error that asks you to re-run the command.
A policy that is already deleted counts as deleted. With the same disposition it is deleted again, which restarts a cleanup that failed to start; with the other one it is left alone, so its disposition does not change.
With `--force`, a policy that does not exist counts as deleted.

```bash
dash0 -X aws-log-group-policies delete <integration-id> [--remove-forwarding] [--force]
```

| Flag | Description |
|------|-------------|
| `--remove-forwarding` | Also remove the subscription filters of the log groups the policy forwards |
| `--force` | Skip the confirmation prompt |

```bash
$ dash0 -X aws-log-group-policies delete 27755ed0-0009-422d-8c11-19c6dd72df98 --force
AWS log-group policy of integration "27755ed0-0009-422d-8c11-19c6dd72df98" deleted; its log groups keep forwarding
```

Aliases: `remove`

### `teams list` (experimental)

List all teams in the organization.

```bash
dash0 -X teams list [-o <format>] [--skip-header] [--column <col>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `-o` | `table` | Output format: `table`, `json`, or `csv` |
| `--skip-header` | `false` | Omit the header row from `table` and `csv` output |
| `--column` | | Column to display (repeatable; `table` and `csv` only) |

Example:

```bash
$ dash0 -X teams list
NAME            ID          MEMBERS  ORIGIN                  URL
Backend Team    a1b2c3d4    3        dash0-cli_backend-team  https://app.dash0.com/goto/settings/teams?team_id=a1b2c3d4
Frontend Team   b2c3d4e5    2                                https://app.dash0.com/goto/settings/teams?team_id=b2c3d4e5
```

Column aliases: `name` / `team name`, `id` / `team id`, `members` / `member count`, `origin`, `url`.

Aliases: `ls`

### `teams get` (experimental)

Get detailed information about a team, including members and accessible assets.

```bash
dash0 -X teams get <id> [-o <format>]
```

The `<id>` argument can be a team ID or origin.

Example:

```bash
$ dash0 -X teams get <id>
Kind:    Team
Name:    Backend Team
ID:      a1b2c3d4-5678-90ab-cdef-1234567890ab
Origin:  dash0-cli_backend-team
Color:   #FF6B6B -> #4ECDC4
Members: 2
...
```

### `teams create` (experimental)

Create a team. Two modes are supported.

**Declarative** — read a `TeamDefinitionV1Alpha1` YAML/JSON document.
The team follows the [routing rule](#routing-rule): the CLI reads `dash0.com/id` first and updates the team at the id when it exists.
Otherwise it writes by `dash0.com/origin`, or by the origin it infers when the document has none, so creating the same document again updates the same team.
See the [Asset identifiers and idempotent upsert](#asset-identifiers-and-idempotent-upsert) section for the full rationale.

```bash
dash0 -X teams create -f <file>
```

**Imperative** — build a minimal team envelope from flags.

```bash
dash0 -X teams create <name> [--color-from <hex>] [--color-to <hex>] [--member <id-or-email>]
```

| Flag | Description |
|------|-------------|
| `-f`, `--file` | Path to a YAML or JSON `TeamDefinitionV1Alpha1` document (use `-` for stdin); mutually exclusive with the imperative flags |
| `--color-from` | Gradient start color (e.g. `"#FF0000"`); imperative form only |
| `--color-to` | Gradient end color (e.g. `"#00FF00"`); imperative form only |
| `--member` | Member (id or email) to add to the team, repeatable; imperative form only. Emails are resolved to member ids server-side |

Declarative example — reapply a team YAML downloaded from the Dash0 UI:

```bash
$ dash0 -X teams create -f team.yaml
Team "Backend Team" updated (id: team_01k5vpx97efdnrkqan15b41k84)
```

Declarative from stdin (the `cat | dash0 …` pipeline is a single command):

```bash
cat team.yaml | dash0 -X teams create -f -
```

Imperative example:

```bash
$ dash0 -X teams create "Backend Team" --color-from "#FF6B6B" --color-to "#4ECDC4"
Team "Backend Team" created (id: a1b2c3d4-...)
```

Aliases: `add`

### `teams update` (experimental)

Update a team from a YAML or JSON `TeamDefinitionV1Alpha1` document.

```bash
dash0 -X teams update [<id>] -f <file> [--dry-run]
```

The file must have the same shape `teams create -f` accepts and `teams get -o yaml` produces, so the export → edit → reapply loop round-trips cleanly.
If the positional `<id>` argument is omitted, the CLI derives the target team from the document's `dash0.com/id` label, then its `dash0.com/origin` label, as `apply` does; see the [routing rule](#routing-rule).
When both a positional `<id>` and one of the labels are present, the argument must match the origin or the id in the file; otherwise the command fails before any API call.

Unlike `teams create -f`, `teams update -f` does not create a new team on 404 — the team must already exist.
The output is a unified diff of the before and after states, with `spec.members` rendered as email addresses so membership changes are legible.

Use `-f -` to read from stdin.
The `--dry-run` flag prints the diff without applying the update.

Update a team from a file (id resolved from the file's `dash0.com/origin` or `dash0.com/id`):

```bash
$ dash0 -X teams update -f team.yaml
--- Team (before)
+++ Team (after)
@@ -2,7 +2,7 @@
 spec:
   display:
-    name: Backend Team
+    name: Backend Team (renamed)
```

Update using an explicit id (validated against the file's origin/id):

```bash
dash0 -X teams update <id> -f team.yaml
```

Update from stdin (the `cat … | dash0 …` pipeline counts as one command):

```bash
cat team.yaml | dash0 -X teams update -f -
```

Preview the diff without mutating:

```bash
dash0 -X teams update -f team.yaml --dry-run
```

Export → edit → reapply (idempotent when the YAML is unchanged):

```bash
$ dash0 -X teams get <id> -o yaml > team.yaml
$ # edit team.yaml, then:
$ dash0 -X teams update -f team.yaml
Team "Backend Team": no changes
```

#### Deprecated: imperative flags

The pre-existing imperative flags — `--name`, `--color-from`, `--color-to` — are deprecated in favor of `-f/--file`, but continue to work for backward compatibility.
Each use prints a one-line deprecation warning to stderr.
The imperative form can only mutate the team's display settings; `spec.members` and other fields require `-f`.

```bash
$ dash0 -X teams update <id> --name "New Team Name"
Flag --name has been deprecated, use -f/--file with a TeamDefinitionV1Alpha1 document instead
Team "<id>" updated
```

### `teams delete` (experimental)

Delete a team.
Prompts for confirmation unless `--force` is passed.

```bash
dash0 -X teams delete <id> [--force]
```

Example:

```bash
$ dash0 -X teams delete <id> --force
Team "<id>" deleted
```

Aliases: `remove`

### `teams list-members` (experimental)

List all members of a team.

```bash
dash0 -X teams list-members <team-id> [-o <format>] [--skip-header] [--column <col>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `-o` | `table` | Output format: `table`, `json`, or `csv` |
| `--skip-header` | `false` | Omit the header row from `table` and `csv` output |
| `--column` | | Column to display (repeatable; `table` and `csv` only) |

Example:

```bash
$ dash0 -X teams list-members <team-id>
NAME              EMAIL                  ID
Alice Smith       alice@example.com      m1-0000-0000-0000-000000000001
Bob Jones         bob@example.com        m2-0000-0000-0000-000000000002
```

Column aliases: `name` / `member name`, `email`, `id` / `member id`.

### `teams add-members` (experimental)

Add one or more existing organization members to a team.
Members can be specified by ID or email address.
When an email address is provided, it is resolved to a member ID via the members list API.

```bash
dash0 -X teams add-members <team-id> <member-id-or-email> [<member-id-or-email>...]
```

Add members by ID:

```bash
$ dash0 -X teams add-members <team-id> <member-id-1> <member-id-2>
2 members added to team "<team-id>"
```

Add a member by email address:

```bash
$ dash0 -X teams add-members <team-id> <email-address>
1 member added to team "<team-id>"
```

Mix of IDs and email addresses (a single invocation; each positional arg is one member):

```bash
$ dash0 -X teams add-members <team-id> <member-id> <email-address>
2 members added to team "<team-id>"
```

### `teams remove-members` (experimental)

Remove one or more members from a team.
Members can be specified by ID or email address.
Prompts for confirmation unless `--force` is passed.

```bash
dash0 -X teams remove-members <team-id> <member-id-or-email> [<member-id-or-email>...] [--force]
```

Remove a member by ID:

```bash
$ dash0 -X teams remove-members <team-id> <member-id> --force
1 member removed from team "<team-id>"
```

Remove a member by email address:

```bash
$ dash0 -X teams remove-members <team-id> <email-address> --force
1 member removed from team "<team-id>"
```

### `members list` (experimental)

List all members of the organization, including their organization role.
The role column is blank when the API does not provide a role.

```bash
dash0 -X members list [-o <format>] [--skip-header] [--column <col>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `-o` | `table` | Output format: `table`, `json`, or `csv` |
| `--skip-header` | `false` | Omit the header row from `table` and `csv` output |
| `--column` | | Column to display (repeatable; `table` and `csv` only) |

Example:

```bash
$ dash0 -X members list
NAME         EMAIL              ROLE          ID                              URL
Alice Smith  alice@example.com  admin         m1-0000-0000-0000-000000000001  https://app.dash0.com/goto/settings/members?member_id=m1-0000-0000-0000-000000000001
Bob Jones    bob@example.com    basic_member  m2-0000-0000-0000-000000000002  https://app.dash0.com/goto/settings/members?member_id=m2-0000-0000-0000-000000000002
...
```

Column aliases: `name` / `member name`, `email`, `role`, `id` / `member id`, `url`.

Aliases: `ls`

### `members invite` (experimental)

Invite one or more members to the organization by email address.

```bash
dash0 -X members invite <email> [<email>...] [--role <role>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--role` | `basic_member` | Role to assign: `basic_member` or `admin` |

Invite a single user:

```bash
$ dash0 -X members invite user@example.com
Invitation sent to user@example.com
```

Invite multiple users in one call with an explicit role:

```bash
$ dash0 -X members invite user1@example.com user2@example.com --role admin
Invitations sent to 2 email addresses
```

Aliases: `add`

### `members remove` (experimental)

Remove one or more members from the organization.
Members can be specified by ID or email address.
Prompts for confirmation unless `--force` is passed.

```bash
dash0 -X members remove <member-id-or-email> [<member-id-or-email>...] [--force]
```

Remove a member by ID:

```bash
$ dash0 -X members remove <member-id> --force
Member "<member-id>" removed
```

Remove a member by email address (resolved to an ID server-side):

```bash
$ dash0 -X members remove <email-address> --force
Member "<member-id>" removed
```

Aliases: `delete`

## Raw HTTP command

### `api` (experimental)

Call any Dash0 API endpoint directly, reusing the active profile's API URL, authentication token, and (by default) dataset.
Useful for endpoints that do not yet have a dedicated subcommand.
Requires the `-X` (or `--experimental`) flag.

```bash
dash0 -X api [METHOD] <path> [flags]
```

The command is deliberately flag-driven — no positional grammar for headers, query parameters, or body fields.
Request bodies always come from a file (or stdin) via `-f`.
Headers are set with `-H`.
Query parameters are baked into the path.

#### Path

Relative paths must start with `/api/` and are resolved against the profile's `api-url`:

- `dash0 -X api /api/agentic-workflows` → `<api-url>/api/agentic-workflows`

Absolute URLs (`http://` or `https://`) are passed through verbatim.
Query parameters are part of the path:

- `dash0 -X api "/api/agentic-workflows?folderPath=oncall"`

#### Method

The method is a positional argument before the path.
It is optional, case-insensitive, and defaults to `GET`.

- `dash0 -X api /api/foo` uses `GET`.
- `dash0 -X api POST /api/foo -f body.json` uses `POST`.
- `dash0 -X api delete /api/foo/<id>` uses `DELETE`.

Combining `GET` with `-f` is a usage error — use an explicit body-bearing method (`POST`, `PUT`, `PATCH`) when sending a payload.

#### Flags

| Flag | Short | Description |
|------|-------|-------------|
| `--file` | `-f` | Request body from a file, or `-` for stdin. Mutually exclusive with `GET`. |
| `--header` | `-H` | Request header as `Key: Value` (repeatable). |
| `--verbose` | `-v` | Print request and response details to stderr (with the `Authorization` header redacted). |
| `--dataset` | | Dataset to inject as a query parameter. Pass `""` to skip injection. |

#### Authentication

Authentication is managed by the active profile.
Setting `Authorization` via `-H` is a hard error — remove the header and let the CLI handle it.

#### Dataset injection

The dataset is auto-injected as a `dataset=<value>` query parameter, resolved from the standard precedence chain (flag → environment variable → active profile).
Pass `--dataset ""` to opt out for endpoints that do not accept a dataset, such as organization-level APIs.

If the path already contains a `dataset=` query parameter and `--dataset` resolves to a non-empty value, the command errors out — remove the value from the path or pass `--dataset ""`.

#### Content-Type

The `Content-Type` header defaults to `application/json` when a body is present.
Override it via `-H 'Content-Type: <value>'`.

#### Output and errors

The response body is streamed to stdout unchanged.
Non-2xx responses return a non-zero exit code.
The response body is still printed so the caller can inspect the error payload.

Use `-v` to see the full request line, outbound headers, request body, response status, and response headers on stderr.

#### Examples

GET — dataset auto-injected from the active profile:

```bash
dash0 -X api /api/agentic-workflows
```

GET against an organization-level endpoint that does not take a dataset:

```bash
dash0 -X api /api/organization/settings --dataset ""
```

GET with query parameters baked into the path:

```bash
dash0 -X api "/api/agentic-workflows?folderPath=oncall"
```

POST with a payload from a file:

```bash
dash0 -X api POST /api/agentic-workflows -f agentic-workflow.json
```

POST with a payload from stdin and a custom header (the `cat | dash0 …` pipeline is a single command):

```bash
cat agentic-workflow.json \
  | dash0 -X api POST /api/agentic-workflows -f - -H 'X-Request-Id: abc123'
```

DELETE with an explicit dataset override:

```bash
dash0 -X api delete /api/agentic-workflows/<id> --dataset production
```

Debug a failing request:

```bash
dash0 -X api POST /api/agentic-workflows -f agentic-workflow.json -v
```

## Agent tooling commands

Agent tooling commands distribute the dash0-cli Agent Skill — a `SKILL.md` plus reference docs following the open [Agent Skills specification](https://github.com/anthropics/skills) — so AI coding agents (Claude Code, Cursor, Codex, GitHub Copilot, and others) can discover this CLI's command surface without spending turns on `--help` exploration.

They differ from every other command category:

- No `--api-url`, `--auth-token`, or `--dataset` — they never call the Dash0 API.
- Not gated behind `--experimental` — the whole point is frictionless discovery, so requiring a flag agents don't yet know about would be circular.
- No `-o`/`--output` flag, in either human or agent mode. A skill's content is markdown prose meant to be read directly; JSON-wrapping it would only force an agent to unescape it back into the prose it already reads natively, with no compensating structure gained. Errors from these commands still get the standard `hint`-carrying JSON treatment in agent mode (see [Agent mode](#agent-mode)), since that's a mechanism independent of a command's own `-o` flag.

### `skill install`

Detect which supported AI coding agent (Claude Code, Codex, Cursor, or GitHub Copilot) is driving the current session, and install the dash0-cli Agent Skill into that agent's conventional skills directory in the current project.

```bash
dash0 skill install [--dir <path>]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--dir` | current directory | Directory to install into |

Detection is environment-variable based (the same markers [Agent mode](#agent-mode) auto-detects), and maps to one directory per host, relative to the target directory:

| Host | Directory |
|------|-----------|
| Claude Code | `.claude/skills/dash0-cli` |
| Codex | `.agents/skills/dash0-cli` |
| Cursor | `.cursor/skills/dash0-cli` |
| GitHub Copilot | `.github/skills/dash0-cli` (the project-level convention; `~/.copilot/skills/` is for personal, home-directory-level skills) |

`install` writes only to the one directory matching the detected host — it does not spray files into every known convention.
Re-running it always overwrites, since the bundle is regenerable, CLI-managed content, not user data.

If no supported host can be detected, `install` fails rather than guessing, and points at the standards-based alternative:

```bash
$ dash0 skill install
Error: could not detect a supported agent host in this environment (checked: Claude Code, Codex, Cursor, GitHub Copilot)
Hint: install the dash0-cli skill instead with `npx skills add dash0hq/dash0-cli` or `gh skill install dash0hq/dash0-cli`
```

Install the skill for the detected agent host:

```bash
$ dash0 skill install
Installed dash0-cli skill (24 files) to .claude/skills/dash0-cli (detected: claude-code)
```

Install into a different directory than the current one:

```bash
dash0 skill install --dir ./my-project
```

### `skill show`

Print the dash0-cli Agent Skill bundle to stdout without writing any files — the disk-free path for CI or ephemeral agent sessions, or for environments where the agent host can't be auto-detected.

```bash
dash0 skill show [topic]
```

With no argument, prints `SKILL.md`, the entry point, which includes an index of every available topic.
With a topic argument, prints that topic's reference content raw.
Topics match the actual top-level `dash0 <command>` name (`dashboards`, `logs`, `teams`, and so on), not an internal taxonomy category.

Print the entry-point `SKILL.md`, including the topic index:

```bash
dash0 skill show
```

Print a specific topic's reference content:

```bash
dash0 skill show dashboards
```

An unknown topic fails with an error listing the valid topic names, so an agent can self-correct in one more call:

```bash
$ dash0 skill show bogus-topic
Error: unknown skill topic "bogus-topic"
Hint: valid topics are: agent0, apply, api, auth-tokens, automerge, aws-log-group-policies, aws-metric-scrape-configs, check-rules, config, dashboards, datasets, debuginfo, diff, evals, failed-checks, k8s, login, logs, members, metrics, notification-channels, otlp, recording-rules, sampling-rules, signal-to-metrics-rules, slos, spam-filters, spans, synthetic-checks, teams, telemetry-transformation-rules, time-series-aggregations, traces, views
```

## Common workflows for AI agents

### Set up credentials from environment variables

When environment variables are already set, no profile is needed.
Export the four connection variables once in your shell:

```bash
export DASH0_API_URL=https://api.us-west-2.aws.dash0.com DASH0_OTLP_URL=https://ingress.us-west-2.aws.dash0.com DASH0_AUTH_TOKEN=auth_xxx DASH0_DATASET=default
```

Then any subsequent command picks them up without `--api-url`/`--auth-token` flags, for example:

```bash
dash0 dashboards list
```

```bash
dash0 logs query --from now-1h
```

### Export an asset, modify it, and re-apply

Export the asset to YAML:

```bash
dash0 dashboards get <id> -o yaml > dashboard.yaml
```

Edit the file, then update — the ID is read from the file content so no positional arg is needed:

```bash
dash0 dashboards update -f dashboard.yaml
```

Alternatively, use `apply`, which auto-detects create vs update from the asset's ID:

```bash
dash0 apply -f dashboard.yaml
```

### Bulk export all assets of one type

The YAML output contains full asset definitions as a multi-document stream, ready to be re-applied.
Telemetry transformation rules are an exception: `list` omits stored examples and is not a complete backup.
Use `telemetry-transformation-rules get <origin-or-id> -o yaml` for each rule; reapplying a list export removes its examples.

Export all dashboards to a file:

```bash
dash0 dashboards list -o yaml > all-dashboards.yaml
```

Re-apply them later (the same file can be replayed across environments):

```bash
dash0 apply -f all-dashboards.yaml
```

### Send a deployment event

```bash
dash0 logs send "Deployment v2.3.0 completed" \
    --event-name dash0.deployment \
    --severity-number 9 \
    --resource-attribute service.name=my-service \
    --resource-attribute deployment.environment.name=production \
    --log-attribute deployment.status=succeeded
```

### Query errors in the last hour

```bash
dash0 logs query \
    --from now-1h \
    --filter "otel.log.severity.range is_one_of ERROR WARN" \
    --limit 200
```

### Non-interactive deletion (for automation)

Always pass `--force` to skip the confirmation prompt:

```bash
dash0 dashboards delete a1b2c3d4-... --force
```

With `--force`, an asset that is already gone is treated as success: the command exits 0 and prints an "already deleted" line to stderr.
This is safe to invoke from GitOps or agent-driven pipelines even when another actor may have deleted the asset concurrently.

### Validate assets before applying

Use `--dry-run` to check for errors without making changes:

```bash
dash0 apply -f assets/ --dry-run
```

`--dry-run` is local-only, so it cannot tell a create from an update.
`dash0 diff` (experimental) fetches each asset's current state from Dash0 first, so it can:

```bash
dash0 --experimental diff -f assets/
```

See [`diff`](#diff-experimental) for the full reference, including its three-way exit code (`0` clean, `1` differences pending, `2` error).

### Sync a directory to match its state as of a git ref (experimental)

`apply --since <ref>` deletes assets removed from `-f`'s contents since `<ref>`, in addition to the usual create/update behavior.
Requires `--experimental`/`-X` and `-f`'s target to be inside a git repository:

```bash
dash0 --experimental apply -f assets/ --since HEAD~1 --force
```

Preview the plan (creates, updates, and deletions) first with `dash0 --experimental diff -f assets/ --since HEAD~1`; see [`apply --since`](#apply---since-experimental) for the full reference, including the GitHub Actions invocation pattern and the ref-resolution edge cases.
