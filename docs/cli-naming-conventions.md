# CLI Naming Conventions

In Dash0, dashboards, views, synthetic checks and check rules are called "assets", rather than the more common "resources".
The reason for this is that the word "resource" is overloaded in OpenTelemetry, where it describes "where telemetry comes from".
Use the word "asset" consistently where appropriate.

## Top-level Asset Commands
- Use **plural form**: `dashboards`, `views`, `check-rules`, `synthetic-checks`, `slos`, `evals`, `recording-rules`, `notification-channels`, `spam-filters`, `time-series-aggregations`, `signal-to-metrics-rules`, `sampling-rules`, `telemetry-transformation-rules`, `teams`, `datasets`, `auth-tokens`, `aws-metric-scrape-configs`, `aws-log-group-policies`
- Use **kebab-case** for multi-word names: `check-rules`, `synthetic-checks`, `recording-rules`, `notification-channels`, `spam-filters`, `time-series-aggregations`, `signal-to-metrics-rules`, `sampling-rules`, `telemetry-transformation-rules`, `auth-tokens`, `aws-metric-scrape-configs`, `aws-log-group-policies`
- Group related functionality: `config profiles` for profile management, `agent0 skills` for the custom skills of Agent0, `k8s pods`, `k8s deployments`, and the other kinds for Kubernetes workloads
- `telemetry-transformation-rules` has no short top-level alias; use the full plural command name.

## Standard CRUD Subcommands for Assets
All asset commands (`dashboards`, `check-rules`, `views`, `synthetic-checks`, `slos`, `evals`, `recording-rules`, `notification-channels`, `spam-filters`, `time-series-aggregations`, `signal-to-metrics-rules`, `sampling-rules`, `telemetry-transformation-rules`), along with the organization-level `teams`, `datasets`, `auth-tokens`, and `agent0 skills` commands, use these subcommands:

| Subcommand | Alias    | Description                          |
|------------|----------|--------------------------------------|
| `list`     | `ls`     | List all assets                      |
| `get`      | -        | Get a single asset by ID             |
| `create`   | `add`    | Create a new asset from a file       |
| `update`   | -        | Update an existing asset from a file |
| `delete`   | `remove` | Delete an asset by ID                |

For telemetry transformation rules, `get` and `delete` accept an origin or ID, and `update [origin-or-id] -f <file>` reads the body's origin, then ID, when the positional argument is absent.
`create` and `apply` follow the routing rule and write by PUT, so a second `create` of the same file updates the rule instead of failing; `update` requires an existing rule and never creates one.
The kind is `Dash0TelemetryTransformationRule`, with no `apiVersion` field in the current model.

### Idempotent `delete --force`
Every `delete` subcommand — including `remove`-shaped variants like `members remove` and `teams remove-members` — must treat a 404 from the server as success when the caller passed `--force`.
The desired end-state ("asset is gone") already holds regardless of who removed it, so returning a non-zero exit code punishes CI/CD and agent-driven pipelines for concurrency they cannot always avoid.
Without `--force`, a 404 must surface as a clean "asset not found" error (via `client.HandleAPIError` with an `ErrorContext`), not a raw HTTP dump.

> [!NOTE]
> In practice the without-`--force` branch is rarely reached, because most Dash0 delete endpoints answer a missing asset with 2xx rather than 404.
> Tested against dash0-development, `dashboards`, `check-rules`, `views`, `spam-filters`, `time-series-aggregations`, and `datasets` all return success for an id or origin that does not exist, so `delete <typo>` exits 0 with or without `--force`.
> No delete path preflights with a GET to close that gap.
> One command that did would then be the only one that errors on a missing asset, which is a worse inconsistency than the one it fixes.
> Wire `client.IsAlreadyDeleted` into every delete path anyway, so the behavior stays right for the endpoints that do return 404, and for any endpoint that starts to.

The shared helper is `client.IsAlreadyDeleted(err, force, ectx)` in `internal/client/client.go`.
Every delete path must call it before falling through to `client.HandleAPIError`; the helper prints an "already deleted" line to stderr and returns `true` when force is set and the error is a 404.
This is a hard rule, not a guideline — adding a new delete command without this wiring is incomplete work and will be flagged in review.

## AWS Metric Scrape Configs Subcommands (experimental)
Each AWS integration has exactly one CloudWatch metric scrape config, addressed by the integration id.
The API has no list endpoint and no create, so `aws-metric-scrape-configs` has only three of the standard subcommands:

| Subcommand | Alias    | Description                                                    |
|------------|----------|----------------------------------------------------------------|
| `get`      | -        | Get the config of an integration                               |
| `update`   | -        | Replace the config of an integration from a file               |
| `delete`   | `remove` | Clear the config of an integration; the integration is kept    |

`update` doubles as create, because a PUT replaces the config whether or not one exists, so there is no `create` alias to keep in sync.
Success messages say `cleared`, not `deleted`, because the integration survives.

## AWS Log-Group Policies Subcommands (experimental)
Each AWS integration has at most one log-group instrumentation policy, addressed by the integration id.
The API has no list endpoint and no create, so `aws-log-group-policies` has the same three subcommands as `aws-metric-scrape-configs`:

| Subcommand | Alias    | Description                                                         |
|------------|----------|---------------------------------------------------------------------|
| `get`      | -        | Get the policy of an integration                                    |
| `update`   | -        | Create or replace the policy of an integration from a file          |
| `delete`   | `remove` | Delete the policy; `--remove-forwarding` also stops its log groups  |

`delete` keeps forwarding the matched log groups by default, and `apply --since` always does: removing subscription filters needs the explicit `--remove-forwarding` flag.

## AutoMerge Settings Subcommands (experimental)
AutoMerge settings sit under `automerge settings`, named after the product, so that later AutoMerge commands have a parent to join.
Each repository AutoMerge observes has exactly one settings document, addressed by its `owner/repo` slug or its id, so there are only two subcommands:

| Subcommand | Alias | Description                                              |
|------------|-------|----------------------------------------------------------|
| `get`      | -     | Get the settings of a repository                         |
| `update`   | -     | Replace the settings of a repository from a file         |

A repository argument with a `/` is a slug; anything else is an id.

## Signal-to-metrics Rules Subcommands
`signal-to-metrics-rules` (alias `s2m`) has the standard CRUD subcommands plus one more:

| Subcommand | Alias | Description                                                          |
|------------|-------|----------------------------------------------------------------------|
| `test`     | -     | Validate a rule from a file and count the signals it matches; changes nothing |

Use `test` as the name for a subcommand that asks the API to evaluate a definition without saving it.
It takes the same `-f <file>` input as `create`, so a definition can be tested and then created unchanged.

## Agent0 Subcommands (experimental)
The `agent0` command groups what configures Agent0, the Dash0 AI agent.
Its only child is `skills`, which manages Agent0 custom skills with the standard CRUD subcommands above.
The nesting keeps `skills` apart from the top-level `skill` command, which installs this CLI's own Agent Skill.

## Config Profiles Subcommands
The `config profiles` command uses:

| Subcommand | Alias      | Description                |
|------------|------------|----------------------------|
| `list`     | `ls`       | List all profiles          |
| `create`   | `add`      | Create a new profile       |
| `update`   | -          | Update an existing profile |
| `delete`   | `remove`   | Delete a profile           |
| `select`   | `activate` | Set the active profile     |

## Teams Subcommands (experimental)
The `teams` command manages organizational teams (not assets — no dataset, no YAML input, no `apply`):

| Subcommand       | Alias    | Description                                     |
|------------------|----------|-------------------------------------------------|
| `list`           | `ls`     | List all teams                                  |
| `get`            | -        | Get team details (members + accessible assets)  |
| `create`         | `add`    | Create a team (flag-based, not file-based)      |
| `update`         | -        | Update team display settings                    |
| `delete`         | `remove` | Delete a team                                   |
| `list-members`   | -        | List members of a team                          |
| `add-members`    | -        | Add members to a team                           |
| `remove-members` | -        | Remove members from a team                      |

## Kubernetes Subcommands (experimental)
The `k8s` command groups what shows Dash0 telemetry for Kubernetes workloads, with one command group per kind, as in `kubectl get <kind>`.
`k8s pods` shows the telemetry of one pod, and `k8s deployments`, `k8s statefulsets`, `k8s daemonsets`, `k8s replicasets`, `k8s jobs`, and `k8s cronjobs` that of all a workload's pods (not assets: no YAML input, no `apply`).
Each group is named by the plural resource name that k9s passes as `$RESOURCE_NAME`, and takes kubectl's singular and short names as aliases: `pod` and `po`, `deployment` and `deploy`, `statefulset` and `sts`, `daemonset` and `ds`, `replicaset` and `rs`, `job`, and `cronjob` and `cj`.
Each group has one subcommand:

| Subcommand | Alias | Description                                                               |
|------------|-------|---------------------------------------------------------------------------|
| `watch`    | -     | Full-screen page of a pod's or a workload's pods' CPU, memory, requests, and logs; refreshes on a timer |

Use `watch` for a subcommand that keeps a page open and refreshes it until the user quits.

## Members Subcommands (experimental)
The `members` command manages organization membership:

| Subcommand | Alias    | Description                          |
|------------|----------|--------------------------------------|
| `list`     | `ls`     | List all organization members        |
| `invite`   | `add`    | Invite members by email              |
| `remove`   | `delete` | Remove members from the organization |

## Skill Subcommands
The `skill` command distributes the dash0-cli Agent Skill to AI coding agents.
Unlike the plural-noun asset commands, `skill` is deliberately singular — there is exactly one skill this CLI ships, and pluralizing it would falsely imply a collection to enumerate.

| Subcommand | Alias | Description                                                             |
|------------|-------|-------------------------------------------------------------------------|
| `install`  | -     | Install the skill into the detected agent host's conventional directory |
| `show`     | -     | Print the skill content (SKILL.md or a topic) to stdout                 |

Neither subcommand has an alias.
The Agent Tooling command category is a deliberate exception to several conventions elsewhere in this document:

- **Not gated behind `--experimental`.** The whole point is frictionless discovery for agents that have not yet learned about `-X`; requiring the flag first would be circular.
- **No `-o` / `--output` flag.** Content is markdown prose meant to be read directly, not structured data to reshape.
- **No `--api-url`, `--auth-token`, `--dataset`.** Neither subcommand talks to the Dash0 API; they read embedded content and, for `install`, write to the local filesystem.

See [docs/adding-commands.md](adding-commands.md#1-determine-the-command-type) for the reference implementation (`internal/skill/`) and [docs/agent-skill-maintenance.md](agent-skill-maintenance.md) for the bundle-generation flow.

## Authentication Commands
`login` and `logout` are top-level (not under `config`) so they read like the equivalent commands in `kubectl`, `gh`, and `terraform`:

| Command  | Alias | Description                                                       |
|----------|-------|-------------------------------------------------------------------|
| `login`  | -     | Open the browser to authenticate via OAuth 2.0 + PKCE             |
| `logout` | -     | Clear (and best-effort revoke) the OAuth tokens of a profile      |

Neither command takes a positional argument; the target profile is the active profile by default and can be overridden with `--profile <name>`.
`logout` keeps the profile shell so subsequent `login` can re-fill it; to leave OAuth behind entirely use `dash0 config profiles update <name> --oauth=false`.

## Aliases
- `activate` → `select`
- `add` → `create` / `invite`
- `delete` → `remove`
- `remove` → `delete`
- `ls` → `list`

## Asset Kind Display Names
In user-facing output (success messages, dry-run listings, error messages), use human-readable names for asset kinds — **not** PascalCase identifiers:

| Kind identifier             | Display name         |
|-----------------------------|----------------------|
| `Dashboard`                 | Dashboard            |
| `CheckRule`                 | Check rule           |
| `SyntheticCheck`            | Synthetic check      |
| `SLO`                       | SLO                  |
| `View`                      | View                 |
| `PrometheusRule`            | PrometheusRule       |
| `PersesDashboard`           | PersesDashboard      |
| `EphemeralDashboard`        | Ephemeral dashboard  |
| `Dash0NotificationChannel`  | Notification channel |
| `Dash0Dataset`              | Dataset              |
| `Dash0AuthToken`            | Auth token           |
| `Dash0Skill`                | Agent0 skill         |
| `Dash0SpamFilter`           | Spam filter          |
| `Dash0TimeSeriesAggregation`| Time series aggregation |
| `Dash0SignalToMetrics`      | Signal-to-metrics rule |
| `Dash0Sampling`             | Sampling rule        |
| `Dash0TelemetryTransformationRule` | Telemetry transformation rule |
| `Dash0AwsMetricScrapeConfig`| AWS metric scrape config |
| `Dash0AwsLogGroupInstrumentationPolicy`| AWS log-group policy |
| `Dash0GenerativeAiEvaluation`| Eval |
| `DarkplaneRepositorySettings`| AutoMerge settings |

For example: `Check rule "High Error Rate" created`, not `CheckRule "High Error Rate" created`.

## Naming Rules
1. **Prefer verbs** for actions: `create`, `delete`, `list`, `get`, `update`, `select`
2. **Use plural** for asset type commands: `dashboards` not `dashboard`
3. **Use kebab-case** for multi-word commands: `check-rules` not `checkRules`
4. **Provide aliases** when renaming commands for backwards compatibility
5. **Be consistent** across all asset types - if `dashboards` has `create`, all assets should have `create`

## Parity Between `apply` and CRUD Commands
The `apply` command and the individual CRUD subcommands (e.g., `check-rules create`, `dashboards create`) must have the same expressiveness.
Any asset format accepted by `apply` must also be accepted by the corresponding `create` command, and vice versa.
For example, `dash0 apply -f prometheusrule.yaml` and `dash0 check-rules create -f prometheusrule.yaml` both accept PrometheusRule CRD files.
Similarly, `dash0 apply -f persesdashboard.yaml` and `dash0 dashboards create -f persesdashboard.yaml` both accept PersesDashboard CRD files.
Shared parsing and import logic lives in `internal/asset/` so that both code paths stay in sync.

**This is a hard rule, not a guideline.**
Adding a new Asset CRUD command without wiring its `kind` into `internal/apply/apply.go` is incomplete work and must be flagged in review.
Adding a new schema version (e.g. `apiVersion: v1alpha2`) to an existing asset without teaching `apply` to detect and route on it is the same kind of incomplete work.
See [docs/adding-commands.md, step 4](adding-commands.md#4-wire-asset-crud-commands-into-apply) for the concrete wiring steps and the [verification step](adding-commands.md#11-verify) that proves the wiring is in place.

`auth-tokens` is the one exception: `apply` rejects `Dash0AuthToken` documents.
The API returns a new token's secret only once, and `apply` has no safe place to deliver it, so a token it created would have a secret nobody holds.
Wire it into `apply` only together with a secret destination, such as a secret store.
