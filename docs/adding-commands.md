# Adding a new command

This document is a step-by-step guide for adding a new command to the `dash0` CLI.
It consolidates references to conventions and patterns documented elsewhere.

## 1. Determine the command type

Every command falls into one of five types.
See the [command taxonomy](commands.md#command-taxonomy) in @docs/commands.md for the user-facing specification, and the [reference implementations](code-style.md#reference-implementations) for the package to use as a template.

| Type | When to use | Reference package |
|------|-------------|-------------------|
| Asset CRUD | Manages a dataset-scoped asset (create, read, update, delete) | `internal/dashboards/` |
| Query | Searches or retrieves telemetry data (logs, spans, metrics) | `internal/logging/query.go` |
| Send | Sends telemetry data via OTLP | `internal/logging/send.go` |
| Organizational | Manages organization-level entities (not dataset-scoped) | `internal/teams/` |
| Agent tooling | Local-only tooling with no Dash0 API calls (currently just `skill install`/`skill show`) | `internal/skill/` |

If the command does not fit any type, gate it behind `--experimental` (`-X`) so the interface can evolve, and discuss the pattern with the team before implementing.
When a command is ready for general use, follow the [promoting commands to stable](promoting-commands-to-stable.md) guide to remove the experimental gate.

**Agent tooling is a deliberate exception to the gating default above.**
`skill install`/`skill show` are not gated behind `--experimental`, and have no `-o`/`--output` flag at all (see the [agent-mode output-format exception](code-style.md#output-format-default)) — both would work against the commands' entire purpose of frictionless, zero-prior-knowledge discovery.
Don't extend either exception to a new command without the same rationale applying: no Dash0 API calls, and content that is inherently prose rather than structured data.

## 2. Create the package

Create `internal/<command>/` with a file layout matching the reference package for your command type.

Typical file layout for an asset CRUD command:

```
internal/<command>/
  <command>_cmd.go          # Parent command with New<Command>Cmd() factory
  list.go                   # list subcommand
  get.go                    # get subcommand
  create.go                 # create subcommand
  update.go                 # update subcommand
  delete.go                 # delete subcommand
  integration_test.go       # Integration tests
```

Export a single `New<Command>Cmd()` factory function that returns `*cobra.Command`.
Add subcommands inside this factory.
Individual subcommand factories (`newListCmd`, `newGetCmd`, etc.) should be unexported.

## 3. Register the command

In `cmd/dash0/main.go`:
1. Add the import for the new package.
2. Add `rootCmd.AddCommand(<package>.New<Command>Cmd())` in the `init()` function.

## 4. Wire asset CRUD commands into `apply`

**Mandatory for every Asset CRUD command. Skip only for Query, Send, Organizational, or Raw HTTP commands.**

The `apply` command and the per-asset CRUD commands must have identical expressiveness — see [parity rule](cli-naming-conventions.md#parity-between-apply-and-crud-commands).
Adding a CRUD command without wiring it into `apply` is incomplete work and will be flagged in review.

Concretely:

Adding a kind means adding one entry to `kinds` in `internal/asset/kinds.go`, and its normalized `kind` (and any CRD aliases, e.g. `PersesDashboard` for dashboards, `PrometheusRule` for check rules and recording rules) to `ValidKinds` next to it, in the order messages name the kinds.
`apply`, `apply --dry-run`, `apply --since`, `diff`, and validation read the entry, so `internal/apply`, `internal/diff`, and `internal/git` need no change.

1. Fill in the entry.
   - `displayName`: the name in output (see [asset kind display names](cli-naming-conventions.md#asset-kind-display-names)).
   - `documentKind`: the kind as a document writes it, for the "unsupported kind" error.
   - `applyHelp`: the kind's line in `dash0 apply --help`.
   - `decodeHeader`: the name and identifier that validation and the dry run show.
   - `route`: the parser that builds the kind's `Identity` (`dash0.com/id`, `dash0.com/origin`, and the origin from `asset.InferOrigin`) for `asset.RouteDocument`, so `apply` and `diff` check inferred origin collisions and `--since` reads the identifier `apply` writes at. A kind with its own rule, as datasets, AWS metric scrape configs, and AutoMerge settings, sets `identifier` instead.
   - `orgLevel`: set for an organization-level kind, so its inferred origin uses no dataset.
   - `apply`: parses the raw bytes, calls the `asset.Import<Asset>(...)` helper, and returns the applied assets.
   - `plan`: parses the raw bytes the same way, calls the `asset.Plan<Asset>(...)` step, and returns what `diff` previews. The plan step sets the origin on a create and clears it before an update, and the import never POSTs.
   - `delete`: for `apply --since`, the read before the delete (so a document without an id is deleted at its inferred origin), the delete call, and the note when agent mode must pass `--force`.
   - `idOnlyDelete`: set when `apply --since` must warn before it deletes a document identified by `dash0.com/id` alone.
2. If the asset has multiple schema versions (e.g., `apiVersion: v1alpha1` vs `v1alpha2`), validate the apiVersion during the validation phase using a `Detect<Asset>APIVersion` helper from `internal/asset/`, so a typo fails up front rather than mid-apply.
3. For `update -f`, resolve the key with `asset.RouteUpdate`, check the stored origin, and clear the origin with `asset.ClearUpdateOrigin`, as the other routed kinds do.
4. Add the kind to `routedKinds` and `routedUpdateCommands` in `internal/apply/router_conformance_test.go`.
   A kind whose id is required, as for datasets, sets its own case table in `routedKind.cases`.

These tests fail for a kind that misses a step:

- `TestKinds_EveryValidKindHasEveryBehavior`: an entry without `displayName`, `documentKind`, `decodeHeader`, `apply`, `plan`, or `delete`, or without exactly one of `route` and `identifier`.
- `TestValidKinds_MatchesTheKindsApplyAccepts`: a kind in `kinds` that is not in `ValidKinds`, or the reverse.
- `TestRoutedParsers_CoverEveryValidKind`: a routed kind without `route`.
- `TestRouter_EveryKindFollowsTheSameOrder`: a kind that is not in `routedKinds`.
- `TestParseDocumentHeader_DecodesEveryValidKind`, `TestApplyDocument_AppliesEveryValidKind`, and `TestPlanDocument_PlansEveryKindApplyAccepts`: the entry, end to end.

Some per-kind rules still live outside the entry, because they need state that `internal/asset` does not have:

- `internal/apply` deletes a whole PrometheusRule per alert, and skips a check rule that the current files still declare, with the alerts and ids from the `--since` plan.
- `internal/apply` applies datasets first and deletes them last.
- `internal/git` expands a PrometheusRule into one deletion per alert, and collects the check rule ids the current files declare.

The shared import logic lives in `internal/asset/<asset>.go` (an `Import<Asset>` function) so that `apply` and the dedicated `create` command call the same code path.

If the asset is organization-level (no `--dataset`), the import helper must accept a `nil` dataset and the kind's `apply` entry must pass `nil` regardless of the resolved CLI dataset.

## 5. Implement flags

Use the shared flag structs from `internal/asset/flags.go` where applicable:
- `asset.ListFlags` for list commands (`--limit`, `--all`, `--skip-header`, plus common flags).
- `asset.GetFlags` for get commands (common flags only).
- `asset.FileInputFlags` for create/update commands (`--file`, `--dry-run`, plus common flags).
- `asset.DeleteFlags` for delete commands (`--force`, plus common flags).

For non-asset commands, define a custom flags struct with the flags appropriate to the command type:
- **Query:** `--from`, `--to`, `--filter`, `--limit`, `--skip-header`, `--column`.
- **Send:** `--resource-attribute`, `--scope-attribute`, plus a signal-specific attribute flag (e.g., `--log-attribute`).
  Use `StringArrayVar` (not `StringSliceVar`, which splits on commas) for repeatable flags.
- **Organizational:** no `--dataset`, no `-f`, no `--dry-run`.

Register `-o` / `--output` with an empty-string default — never hardcode `"table"`.
See @docs/code-style.md [agent mode](code-style.md#agent-mode) for why.

For destructive commands, add `--force` and use `confirmation.ConfirmDestructiveOperation`.

For `delete` subcommands (and `remove`-shaped variants like `members remove` and `teams remove-members`), call `client.IsAlreadyDeleted(err, flags.Force, ectx)` before falling through to `client.HandleAPIError`.
When it returns `true`, return `nil` — the desired end-state already holds and the helper has already printed an "already deleted" line to stderr.
See the [Idempotent `delete --force`](cli-naming-conventions.md#idempotent-delete---force) rule in @docs/cli-naming-conventions.md; it is enforced in review.

## 6. Implement the command logic

- Use `RunE` (not `Run`) and return errors.
  See @docs/code-style.md for error handling conventions.
- Gate experimental commands with `experimental.RequireExperimental(cmd)` at the start of `RunE`.
- Create the API client via `client.NewClientFromContext` (or `client.NewOtlpClientFromContext` for send commands).
- Handle API errors via `client.HandleAPIError`.
- Use shared logic from the appropriate package:
  - **Asset CRUD:** `asset.Import<AssetType>()` for create/update, shared flag structs from `internal/asset/flags.go`.
  - **Query:** `query.ParseFilters()`, `query.ResolveColumns()` from `internal/query/`.
  - **Send:** `otlp.ParseKeyValuePairs()`, `otlp.ResolveScopeDefaults()` from `internal/otlp/`.

Do not duplicate shared logic — see @docs/project-structure.md for where shared code belongs.

## 7. Implement agent mode

- **Asset commands:** handled automatically via `output.ParseFormat`.
- **Non-asset commands:** write a local `parse*Format` function that defaults to JSON when `agentmode.Enabled`.
  See the [agent mode checklist](code-style.md#adding-a-new-command-agent-mode-checklist) in @docs/code-style.md.
- Confirmation prompts, error formatting, and help rendering are handled globally — no per-command logic needed.

## 8. Add examples and help text

- Add an `Example` field to every cobra command.
  See @docs/code-style.md for formatting rules (2-space indent, `<id>` placeholders, `#` comments).
- Add a `Long` description.
- Add standard aliases per @docs/cli-naming-conventions.md.

## 9. Write tests

- Add integration tests using the mock server.
  See @docs/testing.md for fixtures, mock server setup, and test structure.
- Test at minimum: success, empty result, auth error, not found, and all output formats.
- Run `make test-integration` to verify.
- Add a roundtrip test if the command creates or modifies assets.
  See the [roundtrip tests](testing.md#roundtrip-tests) section in @docs/testing.md.
- Ensure roundtrip tests work with `make test-roundtrip`.
- For Asset CRUD commands, the roundtrip test must also exercise `dash0 apply -f <fixture>` (or add a separate `test_apply_<asset>_idempotency.sh`) to prove the `apply` wiring from step 4 is in place.

## 10. Update documentation

- Add the command to @docs/commands.md under the appropriate [taxonomy category](commands.md#command-taxonomy), with flags, outputs, and examples.
- For Asset CRUD commands, add the new `kind` (and any CRD aliases) to the list of supported kinds in the `apply` section of @docs/commands.md, and add a YAML example under "Asset YAML formats".
- **For a new command or asset kind, also add an entry to `internal/skill/gen`'s topic map** (and, for asset kinds, its `assetYAMLLabels`, `quickRefRows`, and `identifierRows` sources) so the dash0-cli Agent Skill covers it — see @docs/agent-skill-maintenance.md.
  Run `make skill-bundle` afterward and commit the regenerated `internal/skill/content/references/*.md`; the two root-level publish paths (`.claude/skills/dash0-cli/` and `.agents/skills/dash0-cli/`) are symlinks to `internal/skill/content/` and pick the change up automatically. `make skill-validate` (part of `make lint`) fails the build if this is forgotten.
- Update @README.md if the command adds new user-facing functionality.
- Add to @docs/cli-naming-conventions.md if introducing new subcommand patterns.
- Create a changelog entry — see @docs/changelog-maintenance.md.

## 11. Verify

- `make build` succeeds.
- `make test` passes (unit + integration).
- `make lint` passes.
- `./dash0 <command> --help` shows correct help text.
- `./dash0 --agent-mode <command> --help` shows JSON help.
- For Asset CRUD commands: `./dash0 apply -f <fixture> --dry-run` accepts the new kind without error, and `apply` rejects malformed documents during validation (before any API call).
