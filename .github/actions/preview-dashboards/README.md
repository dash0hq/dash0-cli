# Preview Dash0 dashboards

Preview the [Dash0](https://www.dash0.com) dashboards of a pull request before you merge it.
For each `Dashboard` and `PersesDashboard` in a file or directory, this action creates or updates an ephemeral dashboard in Dash0, and comments the preview links on the pull request.
Dash0 deletes each preview once its `ttl` has passed since the latest push.

This action wraps the experimental [`dash0 dashboards preview`](https://github.com/dash0hq/dash0-cli/blob/main/docs/commands.md#dashboards-preview) command.
It is standalone: it installs the Dash0 CLI automatically if it is not already on `PATH`.
If the [setup](../setup/README.md) action has already run, the existing installation and profile are reused.

## Quick start

```yaml
on:
  pull_request:
    paths:
      - 'dashboards/**'

permissions:
  contents: read
  pull-requests: write

jobs:
  preview:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - name: Preview Dash0 dashboards
        uses: dash0hq/dash0-cli/.github/actions/preview-dashboards@main
        with:
          api-url: ${{ vars.DASH0_API_URL }}
          auth-token: ${{ secrets.DASH0_AUTH_TOKEN }}
          path: dashboards/
```

You can use any git ref: `@main`, `@v1.25.0`, or `@<commit-sha>`.
The `pull-requests: write` permission lets the action comment on the pull request.

## The pull request comment

The action posts one comment with a table of the previews:

| Dashboard | Status | Preview | Current |
|-----------|--------|---------|---------|
| Orders | NEW | [Open](https://app.dash0.com) | - |
| Checkout | UPDATED | [Open](https://app.dash0.com) | [Open](https://app.dash0.com) |

`NEW` means the dashboard does not exist in Dash0 yet, and `UPDATED` means it does, so the `Current` column links to it.
On every later push, the action updates the same comment instead of posting a new one.
The comment shows no diff, because the pull request already shows the change to the dashboard files.

## Pull requests from forks

GitHub does not pass secrets to a workflow that runs on a pull request from a fork.
Without an auth token, the action skips the previews with a warning instead of failing the job.
On any other event, a missing auth token fails the job.

## Inputs

### CLI installation

| Input | Required | Default | Description |
|-------|----------|---------|-------------|
| `cli-version` | No | latest | Dash0 CLI version to install (e.g., `1.25.0`). Minimum supported: `1.23.0`, which introduced `dashboards preview`. Ignored if the CLI is already on `PATH`. |

### Connection

| Input | Required | Default | Description |
|-------|----------|---------|-------------|
| `api-url` | Recommended | | Dash0 API URL. Overrides the active CLI profile. Find yours under [Endpoints](https://app.dash0.com/goto/settings/endpoints?endpoint_type=api_http). |
| `auth-token` | Recommended | | Dash0 auth token. Overrides the active CLI profile. Store it in a [GitHub secret](https://docs.github.com/en/actions/security-for-github-actions/security-guides/using-secrets-in-github-actions). |
| `dataset` | No | `default` | Dash0 dataset name. Overrides the active CLI profile. |

If the [setup](../setup/README.md) action already configured a profile with these values, you do not need to specify them again.

### Preview

| Input | Required | Default | Description |
|-------|----------|---------|-------------|
| `path` | **Yes** | | Path to a file or directory containing dashboard definitions (mirrors `dashboards preview -f`). Documents of other kinds are skipped. |
| `ttl` | No | `1d` | How long each preview lives after its latest write, as a duration such as `12h` or `7d`. |
| `prefix` | No | `pr-<number>` | Prefix for the name of each preview. It also keeps the previews of different prefixes apart, so the previews of one pull request do not replace those of another. Outside a pull request, the default is no prefix. |
| `comment` | No | `true` | Comment the preview links on the pull request. Has no effect outside a pull request. |

## Outputs

| Output | Description |
|--------|-------------|
| `previews` | JSON array of previews, each `{"name", "id", "action", "url", "current"}`, as printed by `dash0 dashboards preview -o json`. `current` is present only when the dashboard exists in Dash0. Empty when the action skipped. |
| `preview-count` | Number of previews created or updated. Empty when the action skipped. |

## Supported runners

- `ubuntu-latest` (x64)
- `ubuntu-24.04-arm` (arm64)
