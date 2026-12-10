# Project Structure

- `/cmd/dash0`: Main entrypoint
- `/docs`: Development guidelines referenced from `CLAUDE.md`
- `/internal/agentmode`: Agent mode detection and structured error output for AI coding agents
- `/internal/apply`: The `apply` command — orchestration only, delegates asset-specific logic to `internal/asset`
- `/internal/authtokens`: The `auth-tokens` command group — `auth-tokens list`, `auth-tokens get`, `auth-tokens create`, `auth-tokens update`, `auth-tokens delete` (experimental, org-wide, no dataset). Not wired into `apply`, because `apply` cannot deliver a new token's secret
- `/internal/automerge`: The `automerge settings` command group — `get`, `update` (experimental, org-wide, no dataset). Settings are addressed by repository, as an `account/name` slug or the repository id; no `create` or `delete`, because every observed repository has settings. The shared parse and import helpers live in `internal/asset/darkplanerepositorysettings.go`
- `/internal/awsmetricscrapeconfigs`: The `aws-metric-scrape-configs` command group — `get`, `update`, `delete` (experimental, org-wide, no dataset). One config per AWS integration, addressed by the integration id; no `list` or `create`, because the API has neither. The shared parse and import helpers live in `internal/asset/awsmetricscrapeconfig.go`
- `/internal/awsloggrouppolicies`: The `aws-log-group-policies` command group — `get`, `update`, `delete` (experimental, org-wide, no dataset). One log-group instrumentation policy per AWS integration, addressed by the integration id; `update` creates or replaces it, and `delete --remove-forwarding` is the explicit consent to remove subscription filters. The shared parse, import, and delete helpers live in `internal/asset/awsloggrouppolicy.go`
- `/internal/asset`: Shared asset logic (types, import functions, display helpers) used by both `apply` and the per-asset CRUD commands
- `/internal/checkrules`, `/internal/dashboards`, `/internal/recordingrules`, `/internal/syntheticchecks`, `/internal/views`: Per-asset CRUD commands — delegate asset-specific logic to `internal/asset`
- `/internal/client`: API client factory and error handling
- `/internal/color`: Severity-aware color formatting for terminal output
- `/internal/confirmation`: Confirmation prompt for destructive operations (respects `--force` and agent mode)
- `/internal/config`: Configuration management (profiles, resolution)
- `/internal/experimental`: Gate for commands behind the `--experimental` (`-X`) flag
- `/internal/agent0`: The `agent0` command group. `/internal/agent0/skills` holds `agent0 skills list`, `get`, `create`, `update`, and `delete` for Agent0 custom skills (experimental, org-wide, no dataset). The shared import helper lives in `internal/asset/customskill.go`
- `/internal/diff`: The experimental `diff` command — previews what `apply` would create, update, or delete, through the same `asset.Plan*` reads `apply` runs before each write
- `/internal/evals`: The `evals` command group — `evals list`, `get`, `create`, `update`, and `delete` for generative AI evaluations (experimental, dataset-scoped). The shared import helper lives in `internal/asset/generativeaievaluation.go`
- `/internal/datasets`: The `datasets` command group — `datasets list`, `datasets get`, `datasets create`, `datasets update`, `datasets delete` (experimental, org-wide, no dataset). The shared import helper lives in `internal/asset/dataset.go`
- `/internal/debuginfo`: The `debuginfo upload` command (experimental) — uploads debug information to the Dash0 debuginfo gRPC service with the upstream Parca client. Only source maps are supported yet
- `/internal/failedchecks`: The `failed-checks query` command — queries `/api/alerting/failed-checks` for active and historical alerting issues
- `/internal/help`: JSON help rendering for agent mode
- `/internal/logging`: The `logs` command group (`send` and `query` subcommands)
- `/internal/login`: The `login` and `logout` commands — OAuth 2.0 + PKCE browser-based authentication, refresh-token revocation, callback listener
- `/internal/members`: The `members` command group — `members list`, `members invite`, `members remove` (experimental, org-wide, no dataset)
- `/internal/notificationchannels`: The `notification-channels` command group — `notification-channels list`, `notification-channels get`, `notification-channels create`, `notification-channels update`, `notification-channels delete` (experimental, org-wide, no dataset)
- `/internal/metrics`: Commands and utilities to retrieve metrics from Dash0
- `/internal/oauth`: Shared OAuth helpers — refresh-token revocation (`Revoke`) used by `login`, `logout`, and `config profiles update --oauth=false`; and AS-supplied-text sanitization (`SanitizeASText`) for terminal output. Lives in its own package to avoid a `login` ↔ `config` import cycle.
- `/internal/otlp`: Shared OTLP utilities (key-value pairs, trace/span ID parsing, scope defaults, log severity range constants and number-to-range mapping) used by send and query commands across signal types
- `/internal/output`: Output format parsing and formatting (table, wide, JSON, YAML)
- `/internal/preview`: The change list and agent-mode JSON shared by `apply --dry-run` and `diff`
- `/internal/k8s`: The `k8s` command group. `/internal/k8s/pods` holds the experimental `k8s pods watch` command and its workload siblings (`k8s deployments watch`, `k8s statefulsets watch`, and so on) — a full-screen terminal page of a pod's or a workload's pods' CPU, memory, requests, and logs from Dash0's Prometheus API, drawn with Ditt0's Go package (`github.com/dash0hq/ditt0-cli-design-system/go/ditt0`); also runs as a k9s plugin
- `/internal/query`: Shared query utilities (filter parsing, timestamp normalization, timestamp formatting) used by query commands across signal types (e.g., `logs query`, `spans query`)
- `/internal/rawapi`: The experimental `api` command — a raw HTTP passthrough that reuses the active profile's connection settings to call any Dash0 API endpoint
- `/internal/samplingrules`: The `sampling-rules` command group, holding the five standard CRUD subcommands. Dataset-scoped, admin-role-only for writes, and routed by `dash0.com/id`, then `dash0.com/origin`, like dashboards. The shared import helper, local validation, and the warning for a write that turns sampling on live in `internal/asset/samplingrule.go`
- `/internal/signaltometricsrules`: The `signal-to-metrics-rules` command group (alias `s2m`), holding the five standard CRUD subcommands plus `test`, which counts the signals a rule matches without saving it. Dataset-scoped, and routed by `dash0.com/id`, then `dash0.com/origin`, like dashboards. The shared import helper lives in `internal/asset/signaltometricsrule.go`
- `/internal/skill`: The `skill install`/`skill show` commands — distribute the dash0-cli Agent Skill (embedded via `//go:embed`) to AI coding agents; `internal/skill/gen` regenerates the embedded reference content from `docs/commands.md` (see `docs/agent-skill-maintenance.md`)
- `/internal/teams`: The `teams` command group — `teams list`, `teams get`, `teams create`, `teams update`, `teams delete`, `teams add-members`, `teams remove-members` (experimental, org-wide, no dataset)
- `/internal/telemetrytransformationrules`: The dataset-scoped `telemetry-transformation-rules` command group, with the five standard CRUD subcommands and no short top-level alias.
  It uses shared asset flags and delegates parsing and write preparation to `internal/asset/telemetrytransformationrule.go`.
  The shared import helper implements the routing rule for `create` and `apply`; `update` reads the full rule, then sends a replacement PUT.
  List omits examples; single-rule GET includes them.
- `/internal/testutil`: Test helpers — mock HTTP server, fixture constants
- `/internal/timeseriesaggregations`: The `time-series-aggregations` command group (alias `tsa`), holding the five standard CRUD subcommands. Dataset-scoped, admin-role-only, and routed by `dash0.com/id`, then `dash0.com/origin`, like dashboards. The shared import helper lives in `internal/asset/timeseriesaggregation.go`
- `/internal/tracing`: The `spans` and `traces` command groups — `spans send`, `spans query`, `traces get` — plus shared span helpers (kind/status conversions, duration formatting/parsing)
- `/internal/version`: Build version (set at build time via linker flags)

Logic that is shared between `apply` and CRUD commands (import with existence check, PrometheusRule conversion, kind display names, file I/O) must live in `internal/asset/`, not be duplicated across packages.
Each `asset.Import<Asset>` runs an `asset.Plan<Asset>` step first, which picks the upsert key and reads the stored asset; `diff` calls only that step, so a preview and an apply route the same way.
The per-asset packages and `apply` import from `internal/asset`, never from each other.

Logic that is shared across query commands for different signal types (filter parsing, timestamp normalization) must live in `internal/query/`, not be duplicated across per-signal packages like `internal/logs`.

Logic that is shared across send commands for different signal types (key-value parsing, trace/span ID parsing, scope defaults) must live in `internal/otlp/`, not be duplicated across per-signal packages.

Span and trace commands live together in `internal/tracing/` since they share helpers, types, and the `extractServiceName` utility.

Agent mode behavior is split across four packages:
- `internal/agentmode` — detection (`Init`, `Enabled`) and structured error output (`PrintJSONError`).
- `internal/help` — JSON help rendering (`PrintJSONHelp`), installed by `main()` when agent mode is active.
- `internal/confirmation` — confirmation prompts that auto-skip in agent mode.
- `internal/output` — `ParseFormat("")` defaults to JSON when agent mode is active; used by asset commands.
Non-asset commands with their own format parsers (e.g., `internal/teams`, `internal/members`, `internal/logging`, `internal/tracing`) check `agentmode.Enabled` directly in their local `parse*Format` functions.

Organize code by domain, make interfaces for testability, and follow standard Go package layout.
