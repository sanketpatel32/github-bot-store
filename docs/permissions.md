# Permissions and webhook events

Scope each credential to the repositories it serves. Webhook event subscriptions control which deliveries arrive. Token permissions control what API calls can succeed. The table comes from [manifest.json](../manifest.json). It lists the GitHub Actions job token when writes are enabled. Dry-run workflows request only read permissions.

The generated jobs check out trusted bot code with Contents read. A standalone process needs only the API scopes on its [bot page](index.html#gallery). The [labels](https://docs.github.com/en/rest/issues/labels) and [comments](https://docs.github.com/en/rest/issues/comments) endpoints accept Pull requests write for PR operations. The [merge endpoint](https://docs.github.com/en/rest/pulls/pulls#merge-a-pull-request) requires Contents write. Project sync additionally uses a separate `GH_PAT` secret with Projects write permission and repository read access.

GitHub Actions maps webhook `pull_request` to a trusted `pull_request_target` metadata workflow. Keep builds on a separate read-only workflow. For `workflow_run`, use the exact name of your PR build in `CI_WORKFLOW_NAME`. See the [deployment guide](deploying-bots.md#pull-requests-and-ci).

<!-- matrix:start -->
| Bot | Webhook events or schedule | Actions token scopes |
| --- | --- | --- |
| [pr-size-labeler](../bots/pr-size-labeler) | pull_request | contents read, pull-requests write |
| [first-touch-welcomer](../bots/first-touch-welcomer) | issues, pull_request | contents read, issues write, pull-requests write |
| [stale-bot](../bots/stale-bot) | Every 12 hours | contents read, issues write, pull-requests write |
| [branch-sweeper](../bots/branch-sweeper) | pull_request | contents write, pull-requests read |
| [conventional-pr-check](../bots/conventional-pr-check) | pull_request | contents read, pull-requests write, statuses write |
| [reviewer-assigner](../bots/reviewer-assigner) | pull_request | contents read, pull-requests write |
| [duplicate-issue-hunter](../bots/duplicate-issue-hunter) | issues | contents read, issues write |
| [todo-tracker](../bots/todo-tracker) | push | contents read, issues write |
| [merge-conflict-detector](../bots/merge-conflict-detector) | push | contents read, pull-requests write |
| [auto-merger](../bots/auto-merger) | workflow_run, pull_request, check_run, check_suite, status | actions read, checks read, contents write, pull-requests read, statuses read |
| [repo-digest](../bots/repo-digest) | Weekly | contents read, issues write, pull-requests read |
| [pr-template-checker](../bots/pr-template-checker) | pull_request | contents read, pull-requests write |
| [release-drafter](../bots/release-drafter) | pull_request | contents write, pull-requests read |
| [keyword-issue-labeler](../bots/keyword-issue-labeler) | issues | contents read, issues write |
| [ci-failure-commenter](../bots/ci-failure-commenter) | workflow_run, check_run, check_suite | actions read, checks read, contents read, pull-requests write |
| [pr-aging-bot](../bots/pr-aging-bot) | Daily | contents read, pull-requests write |
| [review-reminder](../bots/review-reminder) | Daily | contents read, pull-requests write |
| [issue-triage-reminder](../bots/issue-triage-reminder) | Daily | contents read, issues write |
| [changelog-checker](../bots/changelog-checker) | pull_request | contents read, pull-requests read, statuses write |
| [license-header-checker](../bots/license-header-checker) | pull_request | contents read, pull-requests write, statuses write |
| [pr-path-labeler](../bots/pr-path-labeler) | pull_request | contents read, pull-requests write |
| [contributor-milestones](../bots/contributor-milestones) | pull_request | contents read, pull-requests write |
| [breaking-change-guard](../bots/breaking-change-guard) | pull_request | contents read, issues write, statuses write |
| [release-reminder](../bots/release-reminder) | Daily | contents read, issues write |
| [docs-link-checker](../bots/docs-link-checker) | Daily | contents read, issues write |
| [issue-form-validator](../bots/issue-form-validator) | issues | contents read, issues write |
| [flaky-test-tracker](../bots/flaky-test-tracker) | workflow_run, check_run | actions read, contents read, issues write |
| [discussion-triage-bot](../bots/discussion-triage-bot) | Daily | contents read, discussions read, issues write |
| [project-board-sync](../bots/project-board-sync) | issues, pull_request | contents read, issues read, pull-requests read |
| [default-branch-ci-watchdog](../bots/default-branch-ci-watchdog) | Hourly | actions read, contents read, issues write |
<!-- matrix:end -->

## Troubleshooting

- For a denied write, inspect the job's failed API method, actual token permissions, repository access and triggering event.
- If a webhook succeeds but no change appears, check dry-run settings, sender type, repository allowlists, subscriptions and downstream API errors. Invalid signatures return `401`.
- If delivery fails or the worker queue is full, check for a partial result and [redeliver the event](https://docs.github.com/en/webhooks/testing-and-troubleshooting-webhooks/redelivering-webhooks) when ready. The gateway can succeed for some children and fail for others.
- A dry run still reads GitHub and consumes request quota. Check the remaining quota and reset time before retrying a rate-limited job.
