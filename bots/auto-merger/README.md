# Auto-merger

Merges an open, non-draft PR labeled `automerge` at the exact verified head SHA. Unknown mergeability, pending checks, incomplete responses and failing legacy statuses block the merge.

## Before enabling writes

Require reviews and the checks you depend on in GitHub branch protection. This bot does not enforce a review count. Its merge endpoint cannot handle a required merge queue. The [setup ZIP](../../docs/index.html#setup/auto-merger) starts with `DRY_RUN=true`.

Set `CI_WORKFLOW_NAME` to the exact name of your Actions PR build. The generated workflow checks a successful run even when triggered by a label or external status. It rechecks the PR immediately before a merge. A self-hosted installation without this setting accepts a commit with no checks. `MERGE_METHOD` accepts `squash` (default), `merge` or `rebase`.

## Self-hosting

Build with `go build -o auto-merger ./bots/auto-merger`. Provide the [token and webhook secret](../../docs/deploying-bots.md#self-host) and restrict `ALLOWED_REPOS`. The port defaults to 8110.

Subscribe to `pull_request`, `workflow_run`, `check_run`, `check_suite` and `status`. Grant Contents write and read access to Actions, pull requests, checks and commit statuses.
