# Permissions and webhook events

Use each bot's README for its self-hosted token requirements and webhook subscriptions. The catalog generates the Actions `permissions` block from `actions_perms` in [manifest.json](../manifest.json). Webhook events decide when the bot is called. Token permissions decide which API operations it can perform.

The table below is a reference for common bots. When running in Actions, start with the generated permission block. When self-hosting, restrict the token to the target repositories and grant the documented permissions.

| Bot | Webhook events | Token permissions |
|---|---|---|
| pr-size-labeler | pull_request | Pull requests: read, Issues: write (labels live on issues API) |
| first-touch-welcomer | issues, pull_request | Issues: write, Pull requests: write |
| stale-bot | none (cron) | Issues: write, Pull requests: write |
| branch-sweeper | pull_request | Pull requests: read, Contents: write (branch deletion) |
| conventional-pr-check | pull_request | Commit statuses: write, Pull requests: read |
| reviewer-assigner | pull_request | Pull requests: write, Contents: read (CODEOWNERS) |
| duplicate-issue-hunter | issues | Issues: write |
| review-reminder | none (scheduled) | Pull requests: write (PR comments) |
| todo-tracker | push | Issues: write, Contents: read |
| merge-conflict-detector | pull_request, push | Pull requests: read/write (comments) |
| auto-merger | pull_request, check_suite | Pull requests: write, Checks: read, Contents: write |
| repo-digest | none (cron) | Issues: write, Pull requests: read |
| pr-template-checker | pull_request | Pull requests: read/write (comments) |
| release-drafter | push, pull_request | Contents: write (releases) |
| keyword-issue-labeler | issues | Issues: write |
| ci-failure-commenter | check_run, check_suite | Checks: read, Pull requests: write |
| default-branch-ci-watchdog | none (scheduled) | Actions: read, Issues: write |

## Troubleshooting

- For `Resource not accessible by integration`, inspect the run's token permissions, repository access, and event context. Grant the permission required by the failing call.
- If a webhook delivery succeeds but the bot takes no action, check the logs for bot-authored event skips, an `ALLOWED_REPOS` mismatch, or a subscription mismatch. Invalid signatures return `401`.
- If a webhook returns `429`, the bot's worker queue is full. Wait for capacity to recover and redeliver the failed event from GitHub. Failed deliveries are not automatically redelivered. [GitHub webhook redelivery](https://docs.github.com/en/webhooks/testing-and-troubleshooting-webhooks/redelivering-webhooks)
- If the GitHub API reports a rate limit, inspect the run log and the token's remaining quota. `DRY_RUN=true` skips writes but still performs reads.
