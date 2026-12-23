# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

<!-- next version -->

## 1.32.0


### Enhancements


- `logs, spans, traces, failed-checks`: `logs query`, `spans query`, `traces get`, and `failed-checks query` need half as many API requests for large results: they fetch up to 200 records per request instead of 100 (#501)
  A `--limit` below 200 still requests only that many records.
  

- `logs, spans, failed-checks`: `logs query`, `spans query`, and `failed-checks query` return more than 100 records with `-o json`. (#502)
  `-o json --limit 250` used to fail with "json output is limited to 100 records".
  JSON output now reads as many pages as `--limit` needs, like table and CSV output, and stops at exactly `--limit` records.
  

- `logs, spans`: The docs and the dash0-cli Agent Skill now tell you, and AI agents, to pass `--precision disabled` to `logs query` and `spans query` when the answer depends on every match (#503)
  By default these queries use adaptive sampling, which can leave out matching records, and the output does not say when it did.
  Use `--precision disabled` to look up a specific record or span, to count matches, or before concluding from an empty result that something did not happen.
  

- `logs, spans`: See which dataset an empty `logs query` or `spans query` ran against: when nothing matches, a hint on stderr names the dataset (#504)
  The hint points at `--dataset` and at `dash0 -X datasets list`, so you can query the dataset that holds your data.
  It goes to stderr in every output format, also in JSON output and agent mode, so JSON on stdout stays valid.
  

- `metrics`: Get a metric over time in one call: `dash0 metrics range` runs a PromQL range query and returns a datapoint per step for each series (#507)
  For example, `--from now-24h --step 1h` returns hourly values for the last day, where `metrics instant` needed one call per hour.
  It takes the same `--promql`, `--filter`, `--column`, and `-o` flags as `metrics instant`; without `--step`, the range is split into 60 steps.
  

## 1.31.0


### Enhancements


- `apply`: Catch what Dash0 would reject before you apply it: `apply --dry-run=server` has Dash0 run every check of each write and stores nothing (#493)
  Unlike the local `--dry-run`, which is now also spelled `--dry-run=client`, it catches errors only Dash0 checks, such as an undefined variable in an annotation template, missing permissions, or a limit.
  It reports every rejected document and fails.
  AutoMerge settings have no server dry run yet; they are validated locally, with a warning.
  

## 1.30.0


### Enhancements


- `slos`: The SLO reference and the `slos` topic of `dash0 skill show` now say that you can apply the same SLO document with `kubectl apply` through the Dash0 operator, for ratio and threshold SLOs (#489)
  Before, the reference said that the operator's SLO custom resource was not released yet and accepted only ratio SLOs.
  The custom resource is available from operator 0.156.0, and threshold SLOs with `budgetingMethod: Timeslices` need operator 0.166.0 or later.
  


### Bug Fixes


- `slos`: `dash0 diff` no longer reports an unchanged SLO as changed because of the read-only annotations `dash0.com/built-in-alert-enabled` and `dash0.com/window-start` (#495)
  `dash0 apply` does not send these two annotations, so an SLO exported with `dash0 slos get -o yaml` applies as is.
  To turn off the built-in check rule of an SLO, set the annotation `dash0.com/enable-default-check-rules: "false"` in the SLO file; `apply` sends it unchanged.
  

## 1.29.0


### Enhancements


- `login, logout`: Log in from an AI coding agent session: `dash0 login` runs without a terminal, so in Claude Code you can type `! dash0 login` when the agent asks, instead of handing it a static token (#476)
  When a profile is not logged in or its session expired, agent-mode errors now tell the agent to ask you to run `dash0 login`, and never to ask for a token in the conversation.
  Creating a profile, or converting a static one to OAuth, needs `--force` where no prompt can be answered; in CI, `dash0 login` still fails at once.
  Declining the login in the browser leaves the profile as it was, and the error says so instead of showing `access_denied`.
  Commands run against an active OAuth profile that is not logged in now say so, instead of failing with "auth token is required".
  In agent mode, `dash0 logout` asks for `--force` only when it would revoke a refresh token.
  

- `skill`: The dash0-cli Agent Skill (`dash0 skill show`, `dash0 skill install`) gives agents working references instead of dead links, and corrects what it says about deletes and deep links (#477)
  Asset topics such as `dash0 skill show views` now describe their own kind, including the identifier `create` and `apply` upsert it by, instead of a table of every kind.
  A reference to content in another topic names the `dash0 skill show <topic>` call that has it.
  `delete` without `--force` exits 0 for a missing dashboard, check rule, view, spam filter, time series aggregation, sampling rule, or dataset, and `metrics instant` prints a Dash0 deep link; the skill now says so.
  

- `auth`: Use the new Dash0 secret tokens: every command accepts a `dash0_sk_` token wherever an `auth_` token works (#488)
  Public website tokens (`dash0_pk_`) only send Web SDK data, and the Dash0 API rejects them.
  Commands that call the Dash0 API or send data now fail on a public token with a hint to use a secret token, instead of a 401 from the server or data that ingestion drops.
  The CLI no longer checks token prefixes otherwise, so future Dash0 token types work without a CLI upgrade; for asset, query, and other typed commands, a 401 for a token without a known prefix adds a hint.
  

- `auth`: A malformed auth token now fails with `dash0: invalid auth token: <reason>` (#494)
  An auth token that is empty, has leading or trailing whitespace or a newline, or starts with `Bearer ` is reported as an invalid auth token, with the reason.
  


### Bug Fixes


- `login`: `dash0 login` reuses the OAuth client it registered for an API URL, instead of registering a new one on almost every run (#481)
  Before, a cached client was reused only when the callback listener got the same port, so every login, including a declined one, added another "Dash0 CLI" client to your account.
  When Dash0 no longer accepts the cached client, `dash0 login` registers a new one before it opens the browser, instead of showing an error page and waiting until it times out.
  

- `check-rules`: `diff`, `apply`, and `update` show a check rule threshold of 0 as a change when the file leaves it out (#485)
  Before, they reported no changes for a file without the threshold, although the rule's `$__threshold` expression reads the stored 0.
  

- `datasets`: `datasets get` exports `spec.retention.sessionReplays`, and `datasets update` sends it (#487)
  Before, the export left out the session replay retention, and an update dropped it from the file, so a change to it showed as no changes.
  

## 1.28.0


### New Components


- `aws-log-group-policies`: `dash0 -X aws-log-group-policies get|update|delete` manages the tag-based log-group instrumentation policy of an AWS integration, and `apply` accepts `Dash0AwsLogGroupInstrumentationPolicy` documents. (#416)
  `delete` keeps forwarding the matched log groups unless `--remove-forwarding` is given, and `apply --since` always keeps them.
  Writes and deletes expect the revision the CLI just read, so a policy changed in between fails instead of being overwritten.
  

## 1.27.0


### Enhancements


- `time-series-aggregations, signal-to-metrics-rules`: Aggregate metrics per Kubernetes workload and choose how gauges merge: time series aggregations accept the `keep_entity` and `drop_entity` attribute modifications, `context: resource`, and `spec.gaugeAggregation`, and gauge signal-to-metrics rules accept `spec.output.gaugeAggregation` (#467)
  `keep_entity` and `drop_entity` keep or remove all resource attributes of the OpenTelemetry entity types in `spec.entities`, such as `k8s.pod` or `k8s.deployment`.
  `gaugeAggregation` is `avg`, `sum`, `min`, `max`, or `last`, and a document that leaves it out resets it to `last`, which `diff` and `update` now show.
  

- `slos`: The SLO reference and the `slos` topic of `dash0 skill show` now describe `thresholdMetric` SLOs with `budgetingMethod: Timeslices`, which judge each minute against a limit, such as a p99 latency (#469)
  Before, the reference said that Dash0 rejects these fields.
  It now has an example, the rules a threshold query must follow, and the fields Dash0 still rejects.
  

## 1.26.0


### New Components


- `github-actions`: Review dashboard changes in Dash0 before you merge: the new `preview-dashboards` action previews the dashboards of a pull request as ephemeral dashboards and comments the links on the pull request (#458)
  The comment links each preview, and the dashboard it changes when that already exists, and later pushes update the same comment.
  On a pull request from a fork, which gets no secrets, the action skips with a warning instead of failing.
  It runs the experimental `dashboards preview` command and needs Dash0 CLI 1.23.0 or later.
  See `.github/actions/preview-dashboards/README.md` for the full reference.
  

- `automerge`: `automerge settings get` and `automerge settings update` read and replace the AutoMerge settings of a repository (experimental), and `apply` accepts `DarkplaneRepositorySettings` documents (#440)
  Name the repository by its `owner/repo` slug or its id. Export with `get -o yaml`, edit, and pass the file to `update -f`, with `--dry-run` to preview the diff.
  The exported version makes the update fail if someone changed the settings in between.
  `apply` replaces the settings of the repository named by `dash0.com/id` or the `metadata.name` slug, and `apply --since` resets the settings of a removed document to the defaults, keeping the repository and its settings history.
  


### Enhancements


- `datasets`: Dataset documents can grant the View, Edit, and Maintain permission levels of the Dash0 UI, and reapplying them reports no changes. (#465)
  Set a grant's `actions` to `[dataset:read]`, `[dataset:read, dataset:write]`, or `[dataset:read, dataset:write, dataset:delete]`.
  Dash0 stores each level as the full list of actions it grants, and `apply`, `diff`, and `datasets update` compare the level with that list.
  Other lists of granular actions still work as before.
  

## 1.25.0


### Breaking Changes


- `apply, dashboards, teams, notification-channels, time-series-aggregations, spam-filters`: `apply` and `create` read `dash0.com/id` before `dash0.com/origin` for dashboards, teams, notification channels, time series aggregations, and spam filters, and never create them by POST. (#333)
  When a document has `dash0.com/id`, the CLI updates the asset at that id, and fails when the stored origin differs from the origin in the file.
  When the id is not found, or the document has none, the CLI writes by `dash0.com/origin`, or by an origin it infers from the kind, `metadata.name`, and the dataset.
  Applying the same document again therefore updates the same asset, also without an identifier, and a time series aggregation no longer needs `dash0.com/origin`.
  The CLI sends the origin only when it creates an asset.
  Before, dashboards, teams, and spam filters were read by origin first, and notification channels and time series aggregations ignored `dash0.com/id`.
  So a document whose origin and id name two different assets now fails when the asset at the id has another origin, and updates that asset when it has none.
  A document copied from an export, with its origin removed and its `dash0.com/id` kept, now updates the exported asset instead of creating a new one.
  A failed read by id now stops the write; dashboards and spam filters used to write anyway.
  Assets that an earlier version created by POST from a document without an identifier are not adopted, so the first `apply` after upgrading creates one more copy.
  Delete the old copy, or add its `dash0.com/id` to the file so `apply` updates it.
  `update -f` without an argument reads `dash0.com/id` first, then `dash0.com/origin`, as `apply` does.
  It does not try the inferred origin.
  So it fails for a file with neither label, and for a file with only an id that is not found.
  `apply --since` deletes a removed document where `apply` wrote it.
  That is its id, or its origin or inferred origin when the id is not found.
  A removed document with neither label still fails the run.
  Two documents in one run that would get the same inferred origin fail validation.
  

- `apply, slos, evals, signal-to-metrics-rules, sampling-rules, agent0 skills`: `apply` and `create` read `dash0.com/id` before `dash0.com/origin` for SLOs, evals, signal-to-metrics rules, sampling rules, and Agent0 skills, and never create them by POST. (#333)
  Applying the same document again now updates the same asset, also when the document has no identifier.
  Without `dash0.com/origin`, the CLI infers one from the kind, `metadata.name`, and the dataset.
  For an Agent0 skill it uses the skill name from the `SKILL.md` frontmatter instead of `metadata.name`.
  Before, these kinds were read by origin first, so a document whose origin and id named two different assets now updates the asset at the id, and fails when the stored origin differs from the one in the file.
  A document with only an id that is not found, such as one exported from another organization, is created by its inferred origin instead of by POST.
  A document without an identifier used to create a new asset on every apply; now only the first apply after the upgrade creates one, and later applies update it.
  An eval or an Agent0 skill still fails on the duplicate name, as before, and now prints a hint.
  Set `dash0.com/origin` to the stored origin, or set `dash0.com/id`, to update the existing asset instead.
  `update -f` without an argument and `apply --since` follow the same order.
  `update <id> -f` with the file's id now also fails when the stored origin differs from the one in the file, for every kind that follows the routing rule, as `apply` does.
  

- `apply, views, check-rules, synthetic-checks, recording-rules, dashboards`: `apply` and `create` route views, check rules, synthetic checks, recording rules, PersesDashboards, and PrometheusRules by `dash0.com/id`, then `dash0.com/origin`, and never create them by POST. (#333)
  Applying the same document again now updates the same asset, also when the document has no identifier.
  Without `dash0.com/origin`, the CLI infers one from the kind, `metadata.name`, and the dataset.
  A check rule uses its top-level `name`, and reads its origin from its top-level `labels`.
  A check rule whose `id` and `dash0.com/origin` label differ now fails, because the CLI would create it at the id and could not match the origin on a later apply; before, the CLI dropped the label.
  Each alert of a PrometheusRule uses `metadata.name` and `<group name> - <alert name>`, and the recording rules use `metadata.name`.
  A PersesDashboard keeps its `dash0.com/id` and `dash0.com/origin` labels, which the conversion to a dashboard used to drop.
  Before, these kinds were written at the file's id, so a document whose id is not found now creates the asset at its origin or inferred origin, with a server-assigned id.
  Check rules and the alerting rules of a PrometheusRule are the exception: when the id is not found, the CLI creates the check rule at that id, so the id in the file is kept, and `check-rules update -f` fails instead of updating the rule at its origin.
  A document without an identifier used to create a new asset on every apply; now only the first apply after the upgrade creates one, and later applies update it.
  Set `dash0.com/origin` to the stored origin, or set `dash0.com/id`, to update the existing asset instead.
  Origins are unique per organization, so a document with an explicit `dash0.com/origin` now applies to one dataset only for PersesDashboards, check rules, PrometheusRules, synthetic checks, and views; before, the second dataset got a new asset by POST. Leave the origin out to get one inferred per dataset.
  A document whose `dash0.com/origin` is the inferred origin of another document in the run now fails validation.
  The CLI now sends `dash0.com/origin` when it creates one of these assets; a check rule gets it from the request path only, because its labels belong to its alerts. An update of a view, synthetic check, or recording rule at the stored origin sends that origin back, so a later read by id still shows it; an update never sends another origin.
  `update -f` without an argument and `apply --since` follow the same order.
  

- `apply, datasets, aws-metric-scrape-configs`: `apply` and `create` now give new datasets and first AWS metric scrape configs a stable `dash0-cli_` origin, and fail when the file's `dash0.com/origin` differs from the stored one. (#333)
  A dataset is still addressed by its slug, and an AWS metric scrape config by its integration id.
  Without `dash0.com/origin`, the CLI infers one from the slug or the integration id, so the same file gets the same origin in every run.
  A dataset whose slug is not found is created by its origin, which also restores a dataset deleted in the last 30 days.
  A file whose `dash0.com/origin` belongs to a dataset with another slug fails before the write, because a slug cannot change.
  An AWS integration that is not found still fails, because the CLI cannot create one.
  Before, a new dataset or a first scrape config got a server-assigned `api-` origin, and a differing origin in the file was ignored.
  Remove `dash0.com/origin` from the file, or set it to the stored value, to keep applying an existing dataset or scrape config.
  

- `apply, diff`: `apply --since` now deletes a removed document that has no `dash0.com/id` or `dash0.com/origin` at the origin `apply` inferred for it, instead of failing the run. (#333)
  The origin comes from the document's kind and `metadata.name` at the `--since` ref, and the `--dataset` of the run.
  Renaming `metadata.name` of such a document now deletes the asset at the old origin, and `apply` writes the new one.
  A `--since` run that used to stop with "no identifier its kind is upserted by" now deletes these assets, which is why this change is breaking.
  Datasets without a slug and AWS metric scrape configs without `dash0.com/id` still fail the run.
  `--since` skips, with a warning, an inferred origin that a document elsewhere in the repository still writes for the run's dataset.
  The dataset a directory was applied with is not in git, so a document moved to a directory applied with another dataset leaves the old asset in the first dataset; delete it by hand.
  `diff --since` lists the same deletions, and `diff` reads a document without an identifier at its inferred origin, so an asset `apply` already wrote shows as an update or no change.
  `diff` no longer crashes on a view without a `labels` block when the stored view has an id.
  


### New Components


- `telemetry-transformation-rules`: Manage telemetry transformation rules with `telemetry-transformation-rules list|get|create|update|delete` and `apply`. (#356)
  `apply` accepts `Dash0TelemetryTransformationRule` documents. `create` and `apply` follow the routing rule: id first, then origin, never POST, and a create at the origin of a deleted rule restores it.
  `update` replaces an existing rule and never creates an unknown target.
  Named transformations and statements retain their order. `update -f` keeps an explicit concurrency token and rejects a stale version; `create` and `apply` send the stored one, so an exported file applies again.
  Export complete rules with `get`: list omits stored examples, and omitting examples from a replacement removes them.
  


### Enhancements


- `debuginfo`: `debuginfo upload` help and docs now say that uploaded source maps also resolve browser errors (#445)
  Dash0 resolves browser error stack traces with source maps keyed by debug ID or by script URL.
  A browser build uploaded without `--base-url` still resolves errors, but not browser profiles, and the warning says so.
  

## 1.24.0


### Enhancements


- `debuginfo`: `debuginfo upload` uploads up to 8 source maps at the same time instead of one after another (#433)
  Set `--concurrency` to change how many uploads run at once.
  Each upload in flight holds its script and source map in memory, so lower it when memory is tight.
  

## 1.23.0


### New Components


- `debuginfo`: `dash0 -X debuginfo upload --type source-map` uploads JavaScript source maps, so Dash0 can resolve Node.js and browser profile frames to the original source. (#424)
  For Node.js, the command keys each source map by a debug ID, which it writes into the script and its source map when they have none.
  The debug ID is the same one `@polarsignals/sourcemap-cli` computes, and a debug ID that the files already carry is reused.
  For browser builds, pass a build output directory and `--base-url`, the public URL it is served from, or one script and `--script-url`; no file is changed.
  `--dry-run` lists the key of each source map without uploading, and source maps Dash0 already has are skipped unless you pass `--force`.
  The other debuginfo types (`debuginfo`, `executable`, `sources`) fail with a "not supported yet" error.
  


### Enhancements


- `dashboards`: `apply`, `diff`, and `dashboards create|update` accept `kind: EphemeralDashboard`, and the experimental `dashboards preview` prints a preview URL for each dashboard in a file or directory. (#375)
  Dash0 deletes an ephemeral dashboard once `spec.ttl` has passed since its latest write.
  `preview` upserts each preview with `--ttl` (default `1d`) under an id derived from the dashboard's id, so it never replaces the dashboard itself, and running it again updates the same previews and starts their ttl again.
  Like `percli dac preview`, `--prefix` prefixes each preview's name and keeps the previews of different prefixes apart, and the output links to the dashboard a preview comes from when it exists.
  

- `k8s`: Spot error spikes in a pod or workload: `k8s pods watch` and the workload watch commands chart the percentage of failed requests next to request rate and latency (#419)
  The chart plots the error rate over the time range, so you can see when failures started.
  It always covers all of the workload's pods, also with `--aggregate` or `--per-pod`.
  

## 1.22.1


### Bug Fixes


- `release`: Windows binaries build again, so the release publishes every platform (#407)
  v1.22.0 was tagged but never published, because the Windows build failed.
  This release contains everything listed under v1.22.0.
  

## 1.22.0


### New Components


- `sampling-rules`: Manage sampling rules with `sampling-rules` and `apply`. (#364)
  `apply` accepts the `Dash0Sampling` kind and upserts by `dash0.com/origin`, and `apply --since` deletes a rule removed from git.
  `create`, `update`, `apply`, and `diff` warn when a write enables the first rule of a dataset, which turns sampling on.
  Deletes are permanent, so in agent mode `sampling-rules delete` and an `apply --since` run that deletes a sampling rule require `--force`.
  

- `k8s`: Add the experimental `dash0 -X k8s pods watch` command, a terminal page with a pod's CPU, memory, requests and logs from Dash0 (#381, #399)
  Ports the dash0-k9s-plugin into the CLI. The page runs as a k9s plugin on `Shift-D`; see the README for the `plugins.yaml` snippet.
  Unlike the plugin, it works with OAuth profiles and renews the access token while the page stays open.
  `-o json` (the default in agent mode) prints the pod's series and Dash0 links.
  `k8s deployments watch`, `k8s statefulsets watch`, `k8s daemonsets watch`, `k8s replicasets watch`, `k8s jobs watch`, and `k8s cronjobs watch` show all the pods of a workload: their total, or their average, minimum, or maximum at each step (`--aggregate`, or `a` in the page), or a line per pod (`--per-pod`, or `p`).
  


### Enhancements


- `dashboards, apply`: Dashboards upsert by the `dash0.com/origin` label, so a dashboard kept as a Kubernetes custom resource no longer becomes a new dashboard on every apply. (#380)
  The CLI reads the identifier from `dash0.com/origin`, then `metadata.dash0Extensions.id`, then `dash0.com/id`.
  A file exported with `dashboards get -o yaml` updates the dashboard it came from, also after you add a `dash0.com/origin` label to it.
  The API does not set the origin on an update, so keep the `dash0.com/id` label in that file. `apply --since` deletes such a dashboard at the id.
  A file whose `dash0.com/origin` and `dash0Extensions.id` differ fails validation before anything is written.
  The API already rejected such a file, so no file that worked before fails now.
  A file with only the `dash0.com/id` label updates that dashboard instead of creating a new one.
  Commands that use an OAuth profile now resolve the access token when they start, so a rejected refresh shows the `dash0 login` hint before any request, as before v1.34.0 of the API client.
  

- `spam-filters`: `spam-filters list` shows an `ENABLED` column and `spam-filters get` an `Enabled:` line, read from the `dash0.com/enabled` annotation (#386)
  A filter without the annotation is shown as enabled, because that is how Dash0 reads it.
  

- `spam-filters`: `spam-filters list`, `get`, `create`, `update`, and `delete` no longer require `--experimental` (#386)
  `apply` already accepted `Dash0SpamFilter` documents without the flag.
  Passing `-X` still works, so existing scripts keep running.
  

- `metrics`: `metrics instant` prints a link that opens the PromQL in the Dash0 query builder (#405)
  The link goes to stderr in `table` and `csv` output, and into the `dash0ExplorerUrl` field in `json` output.
  With `--from`, the chart shows the hour that ends at the evaluation time.
  


### Bug Fixes


- `notification-channels`: `notification-channels update -f` without an argument now addresses the channel by its `dash0.com/origin` label, like `apply`; a file without an origin fails instead of addressing its id (#366)

- `time-series-aggregations`: `time-series-aggregations update -f` without an argument now fails for a file without a `dash0.com/origin` label, like `apply`, instead of addressing its id (#367)

- `datasets`: `datasets update -f` without an argument now addresses the dataset by its slug, like `apply`, when the file also has a `dash0.com/origin` label (#368)
  Before, such a file failed with a "not found" or mismatch error when the origin was not on that dataset. A file with only an origin now fails, as in `apply`; pass the origin as an argument instead.

- `slos`: `slos update -f` without an argument now addresses the SLO by its `dash0.com/origin` label when the file also has a `dash0.com/id`, like `apply` (#370)

- `apply`: `apply --since` now warns before it deletes a team that its removed document identified by `dash0.com/id` alone, as it already does for SLOs. (#392)
  Team ids are assigned by the server, so the live team can sit at a different id and the delete can miss it.
  Use `dash0.com/origin` for teams you manage with `--since`.
  

- `k8s`: `dash0 -X k8s pods watch` counts each container once in a pod's CPU and memory, and in its requests and limits (#397)
  Dash0 starts a new series for a container when its resource attributes change, for example when it restarts or the Dash0 operator is upgraded.
  The page added the old and new series while they overlapped, so a pod's 8.05-core CPU request could read as 32.2 cores.
  The request rate, errors, duration, and log counts were not affected.
  

- `logs, spans, failed-checks`: The Dash0 link that `logs query`, `spans query`, and `failed-checks query` print opens when `--from` or `--to` is an absolute timestamp without milliseconds (#404)
  Before, a value such as `2026-11-15T09:00:00Z` went into the link as typed, and Dash0 answered "URL Not Found".
  

## 1.21.0


### New Components


- `signal-to-metrics-rules`: Manage signal-to-metrics rules with `signal-to-metrics-rules` (alias `s2m`) and `apply`. (#354)
  `apply` accepts the `Dash0SignalToMetrics` kind and upserts by `dash0.com/origin`, and `apply --since` deletes a rule removed from git.
  `s2m test -f <file>` validates a rule and counts the logs or spans it matches over a time window, without creating it.
  

- `evals`: `dash0 -X evals list|get|create|update|delete` and `apply` manage the generative AI evaluations (evals) of a dataset. (#360)
  `apply` accepts `kind: Dash0GenerativeAiEvaluation` documents and upserts them by `dash0.com/origin`, with `dash0.com/id` as the fallback.
  The CLI never sends `dash0.com/version`, so a write overwrites the stored eval unconditionally.
  A change to `metadata.name` or to the judge output kind fails with an error that names the field and the fix.
  `apply --since` deletes an eval whose document was removed from git.
  

- `diff`: Add the experimental `dash0 diff` command, which previews what `apply` would do (creates, updates, and, with `--since`, deletions) without ever mutating anything. (#232)
  `diff` fetches each document's current state from Dash0 first, so it can accurately distinguish a create from
  an update, unlike `apply --dry-run`, which is local-only and cannot tell the two apart. It uses a three-way
  exit code (0 clean, 1 differences pending, 2 error), modeled on `kubectl diff`.
  The comparison (also used by every `<kind> update` diff) is semantic, not textual: key order, duration-string
  formatting, int-vs-float representation, and API-populated defaults never produce a spurious "changed" result.
  `apply --since --dry-run` no longer lists the deletion of a check rule that `-f` still declares, because the real
  run skips that deletion.
  `apply --since --dry-run` lists a removed PrometheusRule with two or more alerts as one check rule deletion per
  alert, at the id the run deletes, instead of one PrometheusRule row.
  `apply` and `teams create -f` update a team at its `dash0.com/id` when its `dash0.com/origin` is not found, so a
  re-applied export of an SSO/SCIM-provisioned team no longer creates a second team.
  


### Enhancements


- `logs, spans, traces, failed-checks`: The Dash0 explorer deep link of a query is now available in every output format, not just `table`. (#348)
  `logs query`, `spans query`, `failed-checks query`, and `traces get` carry the link in `json` output as a top-level `dash0ExplorerUrl` field, next to the payload, so it is available in agent mode, where `json` is the default.
  In `table` and `csv` output the link now goes to stderr instead of stdout, so redirecting or piping the results no longer picks up a stray line.
  The field is omitted when no link can be built, for example when the `api-url` host is `localhost`.
  Consumers that parse the OTLP/JSON of `logs query`, `spans query`, or `traces get` with a strict OpenTelemetry protobuf-JSON parser need to discard unknown fields, or strip the field with `jq 'del(.dash0ExplorerUrl)'`.
  


### Bug Fixes


- `client`: Report malformed asset API responses with the asset type, endpoint, and decoding details, and warn when a write may already have been applied. (#220)

- `apply`: `apply --since` no longer deletes a dashboard whose file was re-authored between the `PersesDashboard` and `Dashboard` kinds under the same identifier. (#270)
  `--since` now treats both kinds as one identity, matching how `apply` upserts them.
  

- `github-actions`: The `setup` action resolves the latest **published** CLI release instead of the newest git tag, so it no longer fails with a 404 while a release is still building. (#352)
  The release tag is pushed before GoReleaser uploads the assets, leaving a window
  (about 7 minutes for v1.20.0) in which the newest tag names a version whose download
  URL 404s. Resolving `/releases/latest` only ever yields a release whose assets exist.
  

- `deeplinks`: The CLI no longer prints a deep link to a nonexistent host when the API URL is an IP address. (#359)
  With an API URL such as `http://127.0.0.1:8080`, the `URL` column, the `URL:` line, and the explorer link of query commands showed a host such as `app.0.1`. They are now omitted.
  An API URL with a trailing dot, such as `https://api.dash0.com.`, now links to `app.dash0.com` instead of `app.com`.
  

- `views`: `views create`, `update`, `get`, and `apply` keep the `spec.frameFilters`, `spec.profileType`, `spec.stackFilters`, and `spec.sumBy` fields of profile views. (#359)
  Before, the CLI dropped these fields without a warning, so a profile view did not round-trip through `get -o yaml` and `apply`.
  

## 1.20.0


### New Components


- `auth-tokens`: `dash0 -X auth-tokens list|get|create|update|delete` manages the auth tokens of your organization. (#329)
  `create` prints the new token's secret once on an interactive terminal, or writes it to a new file with `--secret-file`.
  In CI, in a pipe, or in agent mode, `create` fails before it creates anything unless `--secret-file` is set.
  No other command or output format shows the secret.
  Granting the `*` action needs `--allow-all-actions`.
  `apply` does not support auth tokens yet.
  

- `aws-metric-scrape-configs`: `dash0 -X aws-metric-scrape-configs get|update|delete` manages which CloudWatch metrics Dash0 scrapes for an AWS integration, and `apply` accepts `Dash0AwsMetricScrapeConfig` documents. (#340)
  Each AWS integration has one scrape config, addressed by the integration id.
  `update` and `apply` replace the whole config, and `delete` clears it while keeping the integration.
  A config exported with `get -o yaml` applies back without a diff.
  A document without `spec.namespaces`, or with an unknown field under `spec`, fails before any API call.
  

- `agent0`: `dash0 -X agent0 skills list|get|create|update|delete` and `apply` manage the Agent0 custom skills of your organization. (#347)
  `apply` accepts `kind: Dash0Skill` documents and upserts them by `dash0.com/origin`; without an origin, `dash0.com/id` updates an existing skill only.
  `spec.permissions`, `defaultEnabled` included, round-trips through `agent0 skills get -o yaml` and `apply`.
  `spec.source` and the per-user `dash0.com/enabled` annotation are never sent.
  `apply --since` deletes a skill whose document was removed from git.
  


### Enhancements


- `members`: Display organization roles in members list output. (#69)
  The members list table displays full role values and leaves missing roles blank.


### Bug Fixes


- `homebrew`: The Homebrew cask uses `postflight_steps` instead of the deprecated `postflight`, so Homebrew no longer warns about it. (#330)

- `github-actions`: The `setup`, `send-log-event` and `sync-assets` actions no longer trigger the Node.js 20 deprecation warning. (#336)
  `actions/cache/restore` and `actions/cache/save` move from v4.3.0 (Node.js 20) to v6.1.0 (Node.js 24).
  

## 1.19.0


### Breaking Changes


- `agent-mode`: `--agent-mode` now takes precedence over `DASH0_AGENT_MODE`, so `--agent-mode=false` disables agent mode and `DASH0_AGENT_MODE=0` no longer overrides `--agent-mode`. (#296)
  All settings now follow one precedence order: CLI flags, then environment variables, then the profile, then the default.
  The documentation for connection settings (`api-url`, `otlp-url`, `auth-token`, `dataset`) incorrectly listed environment variables above CLI flags and is now corrected; their behavior is unchanged.
  


### New Components


- `datasets`: Add the experimental `datasets` commands and `Dash0Dataset` support in `apply` (#309)
  `datasets list`, `get`, `create`, `update`, and `delete` require `--experimental`.
  Deleting a dataset keeps its dashboards, check rules, synthetic checks, and views for 30 days. Telemetry is removed as its retention expires.
  `apply --since` deletes a dataset removed from git as a 30-day soft delete, and needs `--force` in agent mode.
  The `sync-assets` action always passes `--experimental`, so dataset documents also work without `since`.
  


### Enhancements


- `apply`: Fail validation when two check rules in one run resolve to the same ID, instead of applying both and keeping only the last one. (#317)
  The check covers `CheckRule` documents and the per-alert IDs of `PrometheusRule` CRDs, in one file or across files.
  The error names the ID and every document that uses it.
  

- `config`: Add the global `--config-dir` flag to override the configuration directory (#298)
  The configuration directory is resolved in this order: `--config-dir`, `DASH0_CONFIG_DIR`, `~/.dash0`.
  

- `config`: Add the global `--auth-token-file` flag to read the auth token from a file. (#299)
  The file must contain only the auth token; surrounding whitespace is removed.
  This supports Kubernetes secrets, Docker secrets, and systemd credentials that are mounted as files.
  Also, `dash0 api` and `dash0 metrics instant` now honor `--auth-token` when the active profile uses a static token.
  


### Bug Fixes


- `check-rules`: Show deleted check rules as deleted, instead of like active ones. (#318)
  `check-rules get` shows a `Deleted:` line in table output, and the `dash0.com/deleted-at` annotation in YAML and JSON output.
  `apply`, `check-rules create`, and `check-rules update` print `restored` when they bring back a deleted check rule, and fail if the API keeps it deleted.
  `apply` and `check-rules update` also show a diff of any other fields that changed.
  

- `assets`: Show deleted dashboards, views, synthetic checks, SLOs, recording rules, and time series aggregations as deleted, instead of like active ones. (#319)
  `get` shows a `Deleted:` line in table output, and the `dash0.com/deleted-at` annotation in YAML and JSON output.
  `apply`, `create`, and `update` print `restored` when they bring back a deleted asset, and fail if the API keeps it deleted.
  `apply` and `update` also show a diff of any other fields that changed.
  `update --dry-run` on a deleted asset of any kind, check rules included, prints `would be restored`, and the asset stays deleted.
  

- `dashboards`: Show `<name>` placeholders in table and wide output, empty names in CSV, and stderr warnings when individual dashboard name lookups fail. (#286)
  Other rows remain visible and name lookup failures do not change the exit status. JSON and YAML exports continue to return fetch errors.

- `apply`: Keep unquoted `y`, `n`, `yes`, `no`, `on`, and `off` keys as strings in YAML input, so a dashboard grid item's `y` key is no longer sent as `"true"`. (#306)
  YAML generators such as PyYAML write these words without quotes.
  Values are not changed by this fix.
  This affects `apply` and every `create` and `update` command.
  

## 1.18.0


### New Components


- `github-actions`: Add the `sync-assets` GitHub Action for syncing a directory of Dash0 asset YAML files, deleting assets removed since the last push (#277)
  Wraps `dash0 apply --since <ref>`, deriving `<ref>` from the triggering event so a workflow does
  not have to hand-write `github.event.before`'s corner cases itself.
  
  See `.github/actions/sync-assets/README.md` for the full reference.
  

- `time-series-aggregations`: Add the `time-series-aggregations` command group (alias `tsa`) and the `Dash0TimeSeriesAggregation` kind to `apply` (#281)
  The five standard CRUD subcommands (`list`, `get`, `create`, `update`, `delete`) are available as
  `dash0 time-series-aggregations <subcommand>` or `dash0 tsa <subcommand>`, and `apply` accepts
  `kind: Dash0TimeSeriesAggregation` documents.
  
  Three behaviors differ from the other asset kinds:
  
  - `metadata.labels["dash0.com/origin"]` is mandatory and is the only upsert key. The API rejects an
    aggregation without an origin, so there is no server-assigned-id fallback and no plain create: both
    `create -f` and `apply -f` PUT to the origin, which is create-or-replace. A document without the
    label fails before any API call, and during `apply`'s validation phase before any document in the
    run is applied.
  - Every endpoint requires the organization admin role, which is stricter than any other asset type.
  - Origins are unique per organization while each aggregation belongs to exactly one dataset, so one
    document cannot be applied to two datasets. The second dataset returns a 400; the CLI adds a hint
    naming the organization-wide origin namespace and suggesting a per-dataset origin.
  
  A `dash0.com/id` in a document body is ignored by the API, so a definition exported with
  `tsa get -o yaml` reapplies as a clean no-op.
  

- `slos`: Add `dash0 slos` commands to manage service level objectives (SLOs) as code (#206)
  SLO documents use the OpenSLO v1 format (`apiVersion: openslo.com/v1`, `kind: SLO`) and are dataset-scoped via `--dataset`.
  The commands support `create`, `list`, `get`, `update`, and `delete`, and SLOs can also be managed through `dash0 apply`.
  SLO IDs are assigned by the server, so `metadata.labels["dash0.com/origin"]` is the upsert key: pin it in version control to make `apply` idempotent.
  `slos get` and `slos delete` accept an origin or an ID, `slos list -o wide` and `-o csv` expose an `ORIGIN` column, and `slos get` prints `Origin:`.
  


### Enhancements


- `dashboards, check-rules, views, synthetic-checks, recording-rules, notification-channels, spam-filters, teams, time-series-aggregations`: Make `update` speak with one voice about which asset it addresses (#281)
  Every `update` command resolves the same thing — whether to address the asset named by the
  positional argument, the document's `dash0.com/origin`, or its id — and each one used to answer
  it with its own wording. The same mistake produced a different message depending on which asset
  type you typed.
  
  The wording is now uniform, and more precise than what it replaces:
  
  - A missing identifier reads `no <asset> id given: pass one as an argument, or set the id in the
    file`, and for the kinds that upsert by origin (spam filters, teams, time series aggregations)
    `no <asset> origin or id given: pass one as an argument, or set
    metadata.labels["dash0.com/origin"] in the file`.
  - A positional argument that matches neither identifier names only the identifiers the document
    actually carries, instead of reporting an empty one it never had.
  
  Only the message text changed; which asset each invocation resolves to is unchanged.
  


### Bug Fixes


- `login`: Send `client_id` on OAuth token revocation requests (#249)
  `dash0 logout`, `dash0 login` (on re-login), and `dash0 config profiles update --oauth=false` now
  include the profile's client_id when revoking a refresh token, matching the authorization server's
  requirement. Without it, revocation silently failed and the old refresh token stayed valid.
  

## 1.17.0


### Breaking Changes


- `apply`: `apply --dry-run` changed its output shape, including without `--since` (#253)
  `--since` renders its deletions in the same listing as creates and updates, so that
  listing had to name each row's operation and order the two kinds of row together. Plain
  `--dry-run` shares the renderer and therefore changed too, in three ways:
  
  - Each row is now prefixed with `*` and its operation instead of a per-file ordinal:
    `1. Dashboard "Production Overview" (a1b2c3d4-...)` becomes
    `* Apply Dashboard "Production Overview" (a1b2c3d4-...)`.
  - Rows within a file are ordered by identifier rather than by their position in the
    file, so a document's row can move relative to its siblings.
  - In agent mode, `--dry-run` now emits the documented JSON array of
    `{path, changes: [{op, kind, name, originOrId}]}` instead of the human-readable text,
    matching every other command's agent-mode contract.
  
  Separately, `Dash0Team` now renders as `Team` wherever an asset kind is displayed, so
  `apply` reports `Team "Backend Team" created` instead of `Dash0Team "Backend Team"
  created`. Every other kind already had a human-readable display name; teams fell
  through to the raw kind identifier, which also contradicted the `--- Team (before)`
  header their own update diff printed.
  
  Scripts that parsed `--dry-run`'s text output, or grepped for `Dash0Team`, need
  updating. Agent-mode callers should read the JSON rather than parsing text.
  


### Enhancements


- `apply`: Add `apply --since <ref>` and `--force` for git-history-based deletion sync (#253)
  Deletes assets whose definition existed at `<ref>` but is no longer present in `-f`'s
  current contents, detected by identifier (id or origin), never by file path. Requires
  `--experimental`/`-X`. `--dry-run --since` previews the deletion plan, merged with the
  existing create/update preview into one per-file listing, and now also resolves deleted
  assets' names from git history instead of only showing their id. Agent mode emits
  `--dry-run`'s preview as JSON.
  
  Also, while stabilizing this feature ahead of release:
  - `--since` now correctly detects an all-deletions run, whether `-f`'s target survives
    empty or was removed entirely, instead of failing outright.
  - Deleting a PrometheusRule CRD always cleans up both its check rule and its recording
    rule, instead of trusting a single git snapshot that could undercount which endpoints
    the CRD ever used.
  - A CRD's recording rule is deleted when its last `record:` entry is removed, even
    though the CRD's own identifier survives via a remaining `alert:` entry.
  - An asset already deleted by someone else no longer fails the whole run; this no
    longer requires `--force`, which keeps its own separate job of skipping confirmation
    prompts.
  - New `--accept-non-ancestor-ref` flag accepts a non-ancestor `--since` ref (e.g. after
    a force-push) without also skipping every per-asset deletion confirmation, which
    `--force` alone used to do together.
  - A concurrently-deleted asset is now reported once, not as both "already deleted" and
    "deleted".
  - Fixed a pre-existing, `--since`-independent bug in `apply`/`check-rules create`: a
    PrometheusRule CRD with 2+ alerting rules and a `dash0.com/id` label silently
    collapsed to one check rule (the last alert applied overwrote the rest under the
    shared id). Each alert now upserts its own derived id. Re-applying an existing
    multi-alert CRD leaves an orphaned duplicate at the literal `dash0.com/id`; delete it
    by hand once the new per-alert check rules look correct.
  


### Bug Fixes


- `apply`: Retry a 409 dataset version conflict instead of failing immediately when creating or updating dashboards, check rules, views, recording rules, synthetic checks, or spam filters (#261)
  Two `dash0` processes (e.g. a CI matrix, or a script running concurrent `apply`/`create`/`update`
  commands) writing to the same dataset at once could previously race the dataset's optimistic-concurrency
  version check: the losing write got a 409 that nothing retried, and surfaced as a fatal error. The losing
  write is now retried with backoff, up to the existing `--max-retries`/`DASH0_MAX_RETRIES` budget.
  

## 1.16.5


### Bug Fixes


- `check-rules`: Merge a PrometheusRule CRD's top-level `metadata.annotations` into each rule's own annotations, matching the Dash0 Kubernetes operator and Terraform provider (#245)
  Previously, a common setting defined once at the top level of a multi-rule PrometheusRule document -
  most importantly `dash0.com/notification-channel-ids` - was silently dropped for any rule that did not
  repeat it on its own annotations. A rule's own annotations still take precedence when the same key is
  set in both places. This affects `check-rules create` and `check-rules update` on PrometheusRule CRD
  input, and `apply`.
  

- `auth`: Refresh OAuth access tokens for the whole duration of a command, not just at startup (#258)
  An OAuth access token lasts 15 minutes, and the CLI resolved it once at startup then reused
  it for the rest of the command. Anything that ran longer failed partway through with
  `authentication failed; check your auth token (status: 401)`, leaving partial output. Large
  exports hit this most often, such as `dash0 logs query --from now-7d -o json`, along with
  bulk `dash0 apply -f` runs and `list` over many assets.
  
  The token is now resolved before every request and refreshed as it nears expiry, so a long
  command finishes on one `dash0 login`. A request rejected with 401 is retried once with a
  fresh token, which also covers a token revoked elsewhere and clock skew against the
  authorization server.
  
  `--profile <name>` and `DASH0_PROFILE` never refreshed at all, serving whatever token sat
  on disk. They now refresh like the active profile.
  
  Static `auth_*` tokens do not expire and are still sent unchanged.
  

## 1.16.4


### Enhancements


- `teams`: `teams update` now accepts `-f <file>` with a TeamDefinitionV1Alpha1 document, enabling the export → edit → reapply workflow every other asset kind already supports. (#237)
  The imperative `--name`, `--color-from`, and `--color-to` flags keep working for backward compatibility but are now deprecated in favor of `-f`.
  Unlike `teams create -f`, `teams update -f` does not create a team on 404 — the target must already exist.
  


### Bug Fixes


- `config`: Setting `DASH0_AUTH_TOKEN` together with `DASH0_API_URL` or `DASH0_OTLP_URL` no longer discards the rest of the active profile, so the profile's `dataset` reaches the API again. (#240)
  That combination used to bypass the active profile wholesale, so requests went out with no
  `dataset` query parameter and the API fell back to `default` — while `dash0 config show` kept
  reporting the profile's dataset, leaving nothing in the CLI to tell you the two disagreed.
  Every setting is now resolved on its own, as `docs/commands.md` has always documented: an
  environment variable overrides only the setting it names, and `otlp-url` and `dataset` keep
  coming from the profile.
  `--dataset` and `DASH0_DATASET` are unaffected, and env vars alone still work with no profile
  configured at all.
  

- `views, synthetic-checks`: `spec.permissions` on views and synthetic checks is now sorted lexicographically (by role, then team, then user) before being displayed or diffed. (#231)
  The Dash0 API does not guarantee a stable order for this field, which previously showed up as
  spurious changes in `views`/`synthetic-checks` `update --dry-run` and `apply` diffs, and as
  reordered output across repeated `get`/`list -o yaml` calls.
  

- `metrics`: `metrics instant`'s verbose table output now prints Prometheus labels in a stable, sorted order instead of Go's randomized map iteration order. (#231)
  Part of an audit into non-deterministic key/array ordering in CLI output (see docs/code-style.md's
  "Deterministic output ordering" section for the pattern and the guardrail added against recurrence).
  

- `notification-channels`: Warn when a `Dash0NotificationChannel` definition carries a non-empty `spec.routing.assets`, and omit the API-managed field from exports (#15826)
  `spec.routing.assets` lists the check rules and synthetic checks bound to the channel; the Dash0
  API populates it as a back-reference and silently ignores any value supplied on write (existing
  bindings are unaffected). `apply`, `notification-channels create`, and `notification-channels
  update` now warn when a definition carries non-empty assets, pointing at the supported binding
  mechanisms (the check rule's `dash0.com/notification-channel-ids` annotation, the synthetic
  check's `spec.notifications.channels`). `notification-channels get` and `list` omit the field
  from `-o yaml`/`-o json` output, so exported definitions re-apply without warnings.
  

## 1.16.3


### Bug Fixes


- `teams`: `teams create -f` and `apply` are now idempotent for team YAMLs downloaded from the Dash0 platform UI (#227)
  `ImportTeam` now consults `dash0.com/id` in `metadata.labels` as a fallback
  upsert key when `dash0.com/origin` is not set — the API accepts either as
  the `{originOrId}` path segment. UI-downloaded YAMLs carry only id, so
  before this fix every `create -f` and every `apply` POSTed a new team.
  
  For the cross-environment case (a YAML downloaded from one org, applied to
  another), a preflight `GET /api/teams/{id}` gates the routing: on hit the
  CLI PUTs (idempotent update), on miss it falls back to POST (fresh create,
  the id in the file becomes advisory). Previously the miss path surfaced as
  a "Forbidden: The given team does not belong to your organization" 404.
  
  Origin still wins when both labels are present.
  

## 1.16.2


### Bug Fixes


- `delete`: `delete --force` now treats an already-deleted asset as idempotent success (#217)
  Every `delete` subcommand (dashboards, check-rules, synthetic-checks, views,
  recording-rules, notification-channels, spam-filters, teams) and every
  `remove`-shaped variant (`members remove`, `teams remove-members`) now
  exits 0 and prints a short "already deleted" line to stderr when the target
  is already gone and `--force` was set. The `remove` variants apply the
  check per member so one concurrently-removed member does not fail the
  whole `--force` call. Without `--force`, a missing target still surfaces
  as a non-zero exit with a clean "not found" error. This makes
  `delete --force` safe to invoke from CI/CD and agent-driven pipelines where
  the target may have been removed concurrently by another actor.
  

- `metrics`: `metrics instant` now honors `--profile` and `DASH0_PROFILE` (#221)
  Previously the command always resolved its API URL, auth token, and dataset
  from the on-disk active profile, silently ignoring the per-invocation profile
  selector. It now goes through the same context-carried configuration that
  every other API-backed command uses.
  

## 1.16.1


### New Components


- `skill`: Add `dash0 skill install` and `dash0 skill show`, which distribute an Agent Skill teaching AI coding agents (Claude Code, Codex, Cursor, GitHub Copilot) this CLI's command surface without spending turns on `--help` exploration. (#212)
  `skill install` detects the current agent host (Claude Code, Codex, Cursor, or GitHub Copilot) and installs a
  SKILL.md plus reference docs into that host's conventional directory in the current project; `skill show [topic]`
  prints the same content to stdout for CI or ephemeral sessions. Neither command calls the Dash0 API or requires
  `--experimental`. In agent mode, a failing command now carries a follow-up hint pointing at `dash0 skill install`
  when the skill isn't installed yet, or at `dash0 skill show` / `dash0 --agent-mode --help` when it is — so an
  agent that mis-invokes has a concrete next step. Suppress with `--no-skill-hint` or `DASH0_NO_SKILL_HINT=1`;
  explicit `--no-skill-hint=false` or `DASH0_NO_SKILL_HINT=0` re-enables the hint on demand.
  

## 1.16.0


### Breaking Changes


- `teams`: `teams get -o json` and `teams get -o yaml` now emit the `TeamDefinitionV1Alpha1` envelope only, without the enriched `members` / `dashboards` / `checkRules` / `syntheticChecks` / `views` / `datasets` arrays (#200)
  Prior versions emitted the enriched `GetTeamResponse` wrapper (`{team, members, dashboards, ...}`). The new output is the CRD envelope directly (`{apiVersion, kind, metadata, spec}`), so `dash0 apply -f` can round-trip the exported document without post-processing. `spec.members` renders as email addresses rather than internal user ids.
  Scripts that read `.team.metadata.labels["dash0.com/id"]` or `.team.spec.display.name` need to drop the `.team.` prefix — e.g. `.metadata.labels["dash0.com/id"]`, `.spec.display.name`. Scripts that consumed the enriched arrays (`.dashboards[]`, `.members[].spec.display.email`, etc.) should use `dash0 teams get <id>` (the default table output) for a human-readable view, or `dash0 teams list-members <id>` for programmatic access to the member list.
  The `dash0 teams *` command tree is gated behind `--experimental` and does not carry a stability guarantee, but this shape change is nevertheless disruptive enough to warrant an explicit callout.
  


### Enhancements


- `teams`: Manage teams declaratively via `teams create -f` and `apply -f` on `Dash0Team` YAML (#200)
  `dash0 --experimental teams create -f <file>` accepts a `TeamDefinitionV1Alpha1` document. When the document carries a `metadata.labels["dash0.com/origin"]` label, the CLI upserts by origin (PUT, idempotent); otherwise it creates a new team (POST) and the server assigns id and origin.
  `dash0 apply` recognizes `kind: Dash0Team` and routes it through the same upsert path, so team definitions round-trip through the standard export-edit-reapply GitOps workflow alongside other assets.
  `spec.members` accepts either email addresses or internal member ids; the server resolves emails during reconciliation and rejects unresolvable ones with a single 400 listing every offender. The CLI renders team membership as emails on `teams get`, `teams list-members`, and the `apply` diff so review artifacts stay legible.
  The existing imperative commands (`teams create <name>`, `teams add-members`, `teams remove-members`, `teams update`) are preserved and now accept emails or ids for member arguments.
  

## 1.15.4


### Enhancements


- `check-rules`: Name check rules imported from a PrometheusRule CRD as `<group name> - <alert name>`, matching the Dash0 Kubernetes operator and Terraform provider (#182)
  Previously the CLI named such check rules after the alert only, so the same CRD produced a different name than the operator and Terraform provider.
  This affects `check-rules create`, `check-rules update`, and `apply`.
  Check rule identity for upsert is the `dash0.com/id` / `id`, not the name, so for definitions that pin an identifier this is a non-destructive in-place rename surfaced as a one-line diff on the next `apply`.
  

## 1.15.3


### Enhancements


- `build`: Add Nix flake packaging so the CLI can be installed and run on Nix and NixOS (#174)
  The flake builds the CLI with `buildGoModule`, installs Bash, Zsh, and Fish
  completions, and exposes `nix run`, `nix profile install`, an `overlays.default`
  for NixOS and Home Manager, and a `nix develop` shell. Non-flake `default.nix`
  and `shell.nix` shims are provided for systems without flakes enabled. A
  `homeManagerModules.default` declares profiles under `~/.dash0`: static tokens
  are read from `authTokenFile` at activation time and OAuth profiles are seeded
  for `dash0 login`, with runtime-acquired tokens preserved across rebuilds.
  A pre-built binary is published to a Nix User Repository for a compile-free
  install on small or non-x86_64 machines.
  

## 1.15.2


### Bug Fixes


- `homebrew`: Resume publishing the Homebrew cask to the dedicated tap on every release (#175)
  Tagged releases failed to update `Casks/dash0.rb` in `dash0hq/homebrew-dash0-cli`
  because the release pipeline could not write to the tap repository, leaving cask
  users pinned to a stale version. The cask is now published again on each release,
  so `brew upgrade --cask dash0` tracks the latest version.
  

## 1.15.1


### Bug Fixes


- `homebrew`: Fix `brew install --cask dash0hq/dash0-cli/dash0` failing on Linux (#172)
  The generated Homebrew cask ran an unconditional `postflight` hook invoking the
  macOS-only `/usr/bin/xattr` to strip the Gatekeeper quarantine attribute. On Linux
  that tool does not exist, so the install aborted at the postflight step even though
  the cask shipped correct Linux binaries. The hook is now guarded with `if OS.mac?`.
  

## 1.15.0


### New Components


- `failed-checks`: Add `dash0 failed-checks query` command to query active and historical alerting issues (#92)
  Supports filtering by `--status critical,degraded`, `--active` (unresolved only),
  and generic `--filter` expressions using the same syntax as `logs query` and `spans query`.
  Output formats: table (with semantic coloring for status), json, csv.
  Customize the displayed columns with `--column`; any issue label (such as `priority` or `owner`)
  can be used directly as a column name.
  The `list` and `ls` aliases are available for backwards compatibility.
  

## 1.14.1


### Bug Fixes


- `spam-filters`: Accept group-prefixed apiVersion values (e.g. `operator.dash0.com/v1alpha1`, `dash0.com/v1alpha1`) in spam filter YAML input (#169)
  The CLI rejected spam filter documents exported from the Dash0 Kubernetes operator because they
  carry a group-prefixed apiVersion. The CLI now normalizes these to the bare version before
  dispatching, so operator-exported and canonical-form YAML files work with create, update, and apply.
  

## 1.14.0


### New Components


- `auth`: Add `dash0 login` and `dash0 logout` for browser-based OAuth 2.0 + PKCE authentication (#27)
  Profiles now have an explicit auth mode: static (long-lived `auth_*` token) or OAuth (browser flow).
  Mark a new profile as OAuth at creation time with `dash0 config profiles create <name> --oauth --api-url <url>`,
  then run `dash0 login` to obtain access and refresh tokens.
  Access tokens are refreshed transparently before they expire; `dash0 logout` revokes them best-effort
  and clears the tokens from the profile while keeping the profile shell for re-login.
  Switch a profile between static and OAuth at any time with `dash0 config profiles update <name> --oauth[=true|=false]`
  (the transition is destructive and prompts for confirmation unless `--force` is passed).
  `dash0 config profiles list` gains an `AUTH` column showing the auth mode and remaining token lifetime,
  and `dash0 config show` annotates the `Auth Token:` line with OAuth state.
  `dash0 login` requires an interactive terminal — agent mode and non-TTY environments still use static tokens
  via `DASH0_AUTH_TOKEN` or `dash0 config profiles create --auth-token`.
  `dash0 logout` requires `--force` when invoked in agent mode (or when auto-detected via env vars like
  `CLAUDE_CODE`), so an AI agent cannot silently revoke a profile's refresh token.
  Telemetry send commands (`dash0 logs send`, `dash0 spans send`) refuse upfront when the active profile
  is OAuth-typed, because the Dash0 OTLP ingress does not (yet) accept OAuth access tokens — only static
  `auth_*` tokens. The error names the workarounds: pass `--auth-token auth_<...>` for the invocation,
  set `DASH0_AUTH_TOKEN`, or convert the profile with `dash0 config profiles update <name> --oauth=false`.
  Older `dash0` CLI binaries from before OAuth support shipped (e.g. v1.12.0) do not understand
  OAuth-typed profiles. `dash0 config show` and `dash0 config profiles list` silently render the
  access token as if it were a static one (no `(OAuth, ...)` annotation), and any command that calls
  the API fails with `auth token must start with 'auth_'` when the api-client library rejects the
  `dash0_at_*` prefix. If you have multiple `dash0` binaries installed (for example a homebrew-installed
  `dash0` alongside a development build) make sure every binary reading the profile is from this
  release or later. Static-token profiles are unaffected.
  

- `otlp`: Add `dash0 otlp proxy`, a long-running local OTLP forwarder that accepts OTLP/HTTP and OTLP/gRPC traffic and forwards every batch to Dash0 using the active profile's credentials. (#159)
  The proxy binds 127.0.0.1:4318 (OTLP/HTTP) and 127.0.0.1:4317 (OTLP/gRPC) by default — an OpenTelemetry SDK at default endpoint configuration connects with no environment variable change.
  It is gated behind `-X` (experimental) and is not intended as a replacement for the OpenTelemetry Collector.
  See `docs/commands.md` for the full reference including the agent-mode event schema and failure-mode classification.
  


### Enhancements


- `logs, spans, traces`: Add `--precision <adaptive|disabled>` to `logs query` and `spans query` to select the API sampling mode for the request. `traces get` always disables adaptive sampling so the complete trace is returned. (#167)
  Without the flag the API defaults to adaptive sampling, which samples telemetry data during query execution to keep queries fast on large datasets while returning statistically representative results.
  Pass `--precision disabled` for the API equivalent of the Precision toggle in the Dash0 UI: every matching record is returned, at the cost of higher query latency on wide time ranges.
  Use this for narrow lookups (e.g. `test.id is <uuid>`, `trace.id is <hex>`) that must be deterministic.
  `traces get` always disables adaptive sampling — retrieving a trace must return every span in the trace regardless of query window, so the flag is not exposed on that command.
  

- `homebrew`: Homebrew distribution is moving to a dedicated tap at `dash0hq/homebrew-dash0-cli` and switching from a formula to a cask. (#82, #162)
  Starting with the next release, new users install with:
  `brew install --cask dash0hq/dash0-cli/dash0` — no `brew tap`, no `brew trust`.
  Existing tap users will see a deprecation warning on `brew upgrade dash0`
  pointing at the new install path. The formula-to-cask switch follows
  Homebrew's convention for pre-built binary CLIs and aligns with
  goreleaser's deprecation of its `brews:` configuration. See
  `docs/brew-tap-migration-2026-06.md` for the full migration guide.
  

## 1.13.1


### Enhancements


- `notification-channels`: surface the Dash0 web app deep link in `notification-channels list` and `notification-channels get` (#147)
  The `list` table and CSV output now include a `URL` column with a direct link
  to the channel in the Dash0 web app. The `get` table output prints the same
  URL as a new `URL:` field.
  

## 1.13.0


### Breaking Changes


- `config`: Rename `DASH0_RETRY_COUNT` to `DASH0_MAX_RETRIES` and add `--max-retries` global flag (#141)
  The environment variable `DASH0_RETRY_COUNT` has been renamed to `DASH0_MAX_RETRIES` for consistency with the Terraform provider.
  A new `--max-retries` global flag is now available on all commands as an alternative to the environment variable.
  Resolution order: `--max-retries` flag, then `DASH0_MAX_RETRIES` env var, then default (3).
  


### Bug Fixes


- `send-log-event action`: Fix `send-log-event` action ignoring connection inputs when a profile already exists (#143)
  When a profile already existed (e.g., from the setup action), the action skipped profile creation
  and ignored any `otlp-url`, `auth-token`, or `dataset` inputs. The action now updates the existing
  profile with the provided values.
  

## 1.12.2


### Enhancements


- `apply`: Accept `Dash0NotificationChannel` and recording-rule `PrometheusRule` documents in `dash0 apply` (#137)
  `dash0 apply` now accepts `Dash0NotificationChannel` documents and dispatches them to the
  organization-level notification-channels endpoint without a dataset query parameter.
  PrometheusRule CRDs containing recording rules (entries with `record:`) are now dispatched to the
  recording-rule endpoint as a single PrometheusRule CRD; mixed CRDs that contain both alerting and
  recording rules are dispatched to both endpoints in one apply. Previously, recording rules in a
  PrometheusRule CRD were silently dropped during apply. A CRD with no rules of either kind now
  fails validation up front with a clear error. The unified diff that apply prints for notification
  channels and recording rules now strips server-managed fields (`dash0.com/created-at`,
  `dash0.com/updated-at`, and similar) so the second apply on unchanged input renders as
  "no changes".
  

- `spam-filters`: Accept v1alpha2 schema in spam-filters create/update/get and in apply (#136)
  The CLI now detects the `apiVersion` on spam filter documents (`v1alpha1` or `v1alpha2`) and routes to the
  matching API endpoint. `v1alpha2` uses `spec.context` (a single signal type) instead of `spec.contexts`
  (an array). A missing `apiVersion` defaults to `v1alpha1`. An unknown value is rejected with a clear
  error listing the supported versions. `dash0 apply` accepts `Dash0SpamFilter` documents in either
  schema and rejects unknown `apiVersion` values during validation, before any document is applied.
  


### Bug Fixes


- `client`: include the parsed server message, HTTP status, and trace ID in every API error printed by the CLI (#139)
  Errors now show the human-readable message extracted from the Dash0 API response (instead of dumping the raw JSON body).
  404 responses now also surface the HTTP status and trace ID so support can correlate to server-side logs.
  

## 1.12.1


### Bug Fixes


- `spam-filters`: Fix spam filter FilterCriteria format in fixtures and tests to match the Dash0 API schema (#134)
  The filter criteria now use the correct flat format with `operator` and `value` fields instead of the nested `stringValue` format.
  

## 1.12.0


### New Components


- `spam-filters`: Add spam-filters command with list, get, create, update, and delete subcommands (#132)
  Manage dataset-scoped spam filters via `dash0 spam-filters <subcommand>`.
  Supports file-based input (`-f`), dry-run validation, and all standard output formats (table, wide, json, yaml, csv).
  

## 1.11.1


### Bug Fixes


- `recording-rules`: Fix recording rules create and update not passing the dataset as a query parameter (#130)
  The `--dataset` flag and profile dataset were silently ignored for `recording-rules create` and `recording-rules update`.
  Updated `dash0-api-client-go` to v1.11.1 which passes the dataset as a query parameter.
  

## 1.11.0


### New Components


- `recording-rules`: Add recording rules commands (create, list, get, update, delete) for managing Prometheus recording rules via the PrometheusRule CRD format. (#126)


### Enhancements


- `config`: Add `--profile` global flag and `DASH0_PROFILE` environment variable to select a profile per invocation. (#127)
  The selector overrides the active profile on disk for the current invocation
  without modifying `~/.dash0/`. Precedence is `--profile` flag → `DASH0_PROFILE`
  → the active profile. A non-existent profile fails before any API call with a
  message listing the available profiles. Passing an empty value falls through
  to the next step. `config show` annotates the `Profile:` line with the source
  when a selector is in effect.
  

## 1.10.0


### New Components


- `api`: Add experimental `api` command for raw HTTP calls to the Dash0 API. (#122)
  The `dash0 -X api` command performs a raw HTTP request against any Dash0 API endpoint,
  reusing the active profile's API URL, auth token, and (by default) dataset.
  It is useful for endpoints that do not yet have a dedicated subcommand.
  


### Enhancements


- `metrics`: Rework `metrics instant` with new flags and output formats (#45)
  Add `--promql` flag (replacing the deprecated `--query`), `--filter` for PromQL label matcher generation,
  `--from` (replacing the deprecated `--time`), `-o csv` output format, `--skip-header`, and `--column` for
  columnar table and CSV output. The `timestamp` and `value` columns are always included automatically.
  Deprecated flags (`--query`, `--time`) remain functional for backwards compatibility.
  

- `logs, spans, traces`: Promote `logs query`, `spans query`, `spans send`, and `traces get` commands to stable (#124)
  These commands no longer require the `--experimental` (`-X`) flag.
  

## 1.9.0


### New Components


- `notification-channels`: Add notification-channels command for managing notification channels (list, get, create, update, delete) (#119)
  Notification channels are organization-level resources (no --dataset flag).
  The command uses CRD-enveloped NotificationChannelDefinition types with file-based input.
  All subcommands are experimental and require the -X flag.
  

## 1.8.1


### Bug Fixes


- `check-rules`: `check-rules update` now accepts PrometheusRule CRD files (#110)
  Previously, `check-rules update -f` failed with "no check rule ID provided" when given a PrometheusRule CRD file,
  because it did not detect the kind and route to the PrometheusRule parser. Both `apply` and `check-rules create`
  already handled this correctly.
  

- `dashboards`: `dashboards update` now accepts PersesDashboard CRD files (#111)
  Previously, `dashboards update -f` did not detect PersesDashboard CRD files, so the CRD-specific conversion
  (v1alpha1/v1alpha2 normalization, ID extraction from labels, annotation mapping) was skipped.
  Both `apply` and `dashboards create` already handled this correctly.
  

## 1.8.0


### New Components


- `agent-mode`: Add agent mode for AI coding agents (#68)
  When active, agent mode defaults output to JSON, returns errors as JSON on
  stderr, emits --help as structured JSON, skips confirmation prompts, and
  disables colored output. Agent mode is activated via --agent-mode, the
  DASH0_AGENT_MODE environment variable, or auto-detection of known AI agent
  environment variables (CLAUDE_CODE, MCP_SESSION_ID, CURSOR_SESSION_ID, etc.).
  

## 1.7.3


### Bug Fixes


- `dashboards`: Clear dashboard ID from the request body before update calls to avoid server-side rejection (#101)
  When updating a dashboard whose user-defined ID is a UUID, the server rejects the request if the
  same ID appears in both the URL path parameter and the request body. The CLI now strips the ID from
  the body before sending the update, since it is already passed as the URL path parameter.
  

- `dashboards`: Fix PersesDashboard annotations (folder-path, sharing, source) being silently dropped during conversion (#103)
  User-settable annotations (`dash0.com/folder-path`, `dash0.com/sharing`, `dash0.com/source`) on PersesDashboard CRDs
  were not carried over when converting to a Dashboard definition, affecting both `apply` and `dashboards create`.
  

## 1.7.2


### Enhancements


- `query`: `--filter` now accepts JSON filter criteria copied from the Dash0 UI (#96)
  The --filter flag on logs query and spans query now accepts JSON arrays and objects
  as produced by the Dash0 UI "copy filter criteria" feature, in addition to the
  existing text-based filter syntax. JSON and text filters can be mixed freely.
  


### Bug Fixes


- `apply`: Preserve user-settable annotations and permissions on asset round-trips (#99)
  `dash0.com/folder-path`, `dash0.com/source`, and `dash0.com/sharing` annotations were silently dropped during `apply`, `<asset> create` and `<asset> update`.
  `spec.permissions` on views and synthetic checks was also stripped.
  

## 1.7.1


### Enhancements


- `apply`: Migrate asset create/update from Import APIs to standard CRUD APIs (#90)
  The `apply` command and individual asset `create`/`update` subcommands now use the standard
  Create and Update APIs instead of the Import APIs, which are intended for one-time migrations.
  


### Bug Fixes


- `apply`: When an asset definition includes a user-defined ID, `apply` now always upserts, making repeated applies idempotent and preventing duplicate assets from being created. (#94)

## 1.7.0


### Enhancements


- `output`: The `update` and `apply` commands now show a unified diff of changes (#66)

- `dashboards`: `<asset> list -o yaml` and `-o json` now output full asset definitions instead of summary list items (#67)
  YAML output is a multi-document stream (separated by `---`) that can be piped directly to `dash0 apply -f -`.
  JSON output is an array of full asset definitions.
  This applies to all four asset types: dashboards, check-rules, views, and synthetic-checks.
  

## 1.6.0


### Enhancements


- `dashboards`: Accept PersesDashboard CRD files in `apply` and `dashboards create` (#85)
  PersesDashboard CRDs (perses.dev/v1alpha1 and perses.dev/v1alpha2) are now accepted as input.
  

## 1.5.4


### Enhancements


- `logs, spans, traces`: Add explorer deep link URL as the first line of output for logs query, spans query, and traces get (#71)
  The URL is printed after the table output and links to the corresponding Dash0 explorer view.
  

## 1.5.3


### Bug Fixes


- `synthetic-checks, views`: Display the human-readable name instead of the CRD name for synthetic checks and views (#80)
  The get, create, and update commands for synthetic checks and views now read from
  spec.display.name instead of metadata.name, consistent with dashboards.
  

## 1.5.2


### Enhancements


- `errors`: Include API response body in error messages when the backend does not return a structured error (#75)
  Previously, errors like 400 Bad Request only showed the HTTP status code and trace ID.
  Now, the full response body is displayed so that users can see the reason for the failure.
  

- `dashboards`: Make the `<id>` argument of `dash0 <asset> update` optional (#76)
  When the `<id>` argument is omitted, the ID is extracted from the file content.
  This applies to all asset types: dashboards, check rules, synthetic checks, and views.
  


### Bug Fixes


- `dashboards`: Fix `dashboards update` overwriting `dash0Extensions.id` with the origin string (#77)
  Unify ID and name extraction between `apply` and per-asset CRUD commands by
  delegating to shared `Extract*` functions in `internal/asset/`.
  

- `dashboards`: Stop force-setting origin in asset update commands (#78)
  The `synthetic-checks update`, `views update`, and `check-rules update` commands
  were force-setting the origin to `"dash0-cli"`, causing 400 errors when updating
  assets originally created with a different origin.
  

## 1.5.1


### Bug Fixes


- `views`: Fix view deeplink URLs to use the correct path for each view type (#72)
  Previously, all view deeplinks used `/goto/logs` regardless of view type.
  Now each view type maps to its correct deeplink path (e.g., `/goto/traces/explorer` for span views, `/goto/metrics/explorer` for metric views).
  The `views list` output also includes a new TYPE column.
  

## 1.5.0


### New Components


- `teams`: Add experimental team and member management commands (#47)
  New `teams` commands: list, get, create, update, delete, add-members, remove-members.
  New `members` commands: list, invite, remove.
  All commands require the `--experimental` (`-X`) flag.
  


### Enhancements


- `assets`: Add CSV output format to asset list commands (#62)
  The `dashboards list`, `check-rules list`, `views list`, and `synthetic-checks list` commands now accept `-o csv`.
  CSV output includes all columns from the `wide` format (name, id, dataset, origin, url).
  

- `query`: `--column` flag for `logs query`, `spans query`, and `traces get` to customize displayed columns (#56)
  Users can now select which columns appear in table and CSV output using repeatable `--column` flags.
  Predefined columns have short aliases (e.g., `time`, `severity`, `body` for logs).
  Any OTLP attribute key can be used as a column, enabling ad-hoc display of arbitrary attributes.
  

## 1.4.0


### New Components


- `spans`: Add `spans query` command to query spans from Dash0 (#51)
  Supports table, CSV, and OTLP JSON output formats with filtering, time range selection, and pagination.
  

- `spans`: Add `spans send` command to send spans to Dash0 via OTLP (#51)
  Supports span kind, status, duration, trace/span ID (auto-generated or explicit), parent span, span links, resource/span/scope attributes, and custom instrumentation scope.
  

- `traces`: Add `traces get` command to retrieve all spans in a trace from Dash0 (#51)
  Displays spans in table, JSON (OTLP/JSON), or CSV format.
  Table output shows timestamp, duration, trace ID, span ID, parent ID, span name, status, service name, and span links.
  Supports `--follow-span-links` to recursively fetch traces linked through span links.
  


### Enhancements


- `logs`: Color-code severity levels in `logs query` table output (#46)
  Severity levels (FATAL, ERROR, WARN, DEBUG, TRACE) are now color-coded when output is a terminal.
  A new global `--color` flag (env: `DASH0_COLOR`) controls color output: `semantic` (default) or `none`.
  

- `output`: Add `--skip-header` flag to suppress the header row in tabular output formats (#50)
  Available on all asset `list` commands (table and wide formats), `config profiles list` and `logs query` (table and CSV formats).
  

## 1.3.0


### Enhancements


- `logs`: Add `dash0 logs query` command to query log records from Dash0 (#41)
  The command syntax — especially the `--filter` format — is experimental and may change in future releases.

## 1.2.0


### New Components


- `github-actions`: `send-log-event` GitHub Action to send log events to Dash0 directly from your GitHub workflows. (#40)
  The action is standalone and installs the Dash0 CLI automatically.
  If the `setup` action has already run, the existing installation is reused.
  


### Enhancements


- `assets`: Add deeplink URLs to `get` and `list -o wide` output for all asset types (#36)
  The `get` command now shows a `URL` field linking directly to the asset in the Dash0 web UI.
  The `list -o wide` command includes a `URL` column with deeplink URLs for each asset.
  

## 1.1.0


### Breaking Changes


- `logging`: The `zerolog` logging library has been removed in favor of the standard `log` package. (#30)
  This affects the logging output format and may require updates to any log parsing tools or
  scripts that were previously used with `zerolog`'s output.
  (But let's be real here: there are no known users of the CLI's logging output, so this is
  effectively a non-breaking change.)
  


### New Components


- `github-actions`: Add `setup` GitHub Action to install the Dash0 CLI in CI/CD workflows (#37)
  The `dash0hq/dash0-cli/.github/actions/setup` action installs and caches the Dash0 CLI binary.
  It supports optional profile configuration via inputs (`api-url`, `otlp-url`, `auth-token`, `dataset`)
  and runs on Linux x64 and arm64 runners.
  


### Enhancements


- `apply`: `dash0 apply -f` now accepts directories, recursively discovering and applying all `.yaml` and `.yml` files. (#28)
  Hidden files and directories (starting with `.`) are automatically skipped.
  All documents across all files are validated before any are applied; if any document fails validation, no changes are made.
  The apply output now includes asset IDs alongside names, and when applying from a directory, each line is prefixed with the relative file path.
  Dry-run output groups documents by file and shows file and document counts.
  

- `check-rules`: `dash0 check-rules create` now accepts PrometheusRule CRD files in addition to plain CheckRule definitions. (#29)
  When a PrometheusRule CRD file is provided, each alerting rule in the CRD is created as a separate check rule.
  Recording rules are skipped.
  

- `config`: Allow creating profiles without requiring all fields upfront (#37)
  `dash0 config profiles create` no longer requires `--auth-token` and at least one of `--api-url` or `--otlp-url`.
  All profile fields are now optional at creation time; missing values can be supplied later via `config profiles update`
  or overridden at runtime with environment variables or CLI flags.
  

- `config`: Add dataset to configuration profiles, with `DASH0_DATASET` environment variable support (#22)
  Profiles now support a `--dataset` flag in `config profiles create` and `config profiles update`.
  The dataset is shown in `config show` and `config profiles list`.
  When no dataset is configured, `default` is displayed.
  The `DASH0_DATASET` environment variable can override the profile's dataset.
  

- `logs`: Added `dash0 logs create` command to create log records from the CLI, with support for setting all the attributes and fields of log records. (#3)
  This is the first step in a larger effort to add support for logs in the `dash0` CLI.
  The `dash0 logs create` command allows users to create log records from the CLI, which can be useful for integration in CI/CD and other automation workflows.
  The `scope` name and version are hard-coded to `dash0-cli` and the version of the `dash0` binary.
  


### Bug Fixes


- `check-rules`: Fix check rule re-import failing with 400 Bad Request (#34)
  Exported check rule YAML (from `check-rules get -o yaml`) could not be re-imported
  via `check-rules create` or `apply` because the server-managed `dataset` field was not
  stripped before sending the request to the API.
  

- `dashboards`: Fix dashboard re-import failing with 400 Bad Request (#33)
  Exported dashboard YAML (from `dashboards get -o yaml`) could not be re-imported
  via `dashboards create` or `apply` because the server-managed `metadata.dash0Extensions.dataset`
  field was not stripped before sending the request to the API.
  

## 1.0.1


### Bug Fixes


- `config`: Fix a bug that would prevent the creation of new profiles in the config file when no profiles existed yet. (#19)
  - The bug was caused by a check that would prevent any command with "config" as an ancestor from running, which would include "config profiles create" when no profiles existed yet.

## 1.0.0


### New Components


- `cli`: Expanding the scope of the Dash0 CLI to managing assets (#2)
  Provides commands for managing Dash0 assets including dashboards, check rules,
  synthetic checks, and views. Supports multiple configuration profiles and various
  output formats.
  


### Enhancements


- `config`: Improved error messages with colored output (#)
  Error messages now display "Error:" in red and "Hint:" in cyan for better visibility.
  The error message for invalid profile JSON now includes the actual file path instead
  of a hardcoded value, making it easier to identify and fix configuration issues.
