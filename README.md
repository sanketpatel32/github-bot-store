# GitHub Bot Store

GitHub Bot Store is a collection of standalone Go bots for pull requests, issues, CI, and releases. Run a bot in GitHub Actions or on your own server. Each bot builds into a single executable with no third-party Go dependencies.

**[Browse the Bot Store](https://sanketpatel32.github.io/github-bot-store/)** to pick a bot by job or permission and generate its setup.

## Get started

### Run in GitHub Actions

For guided setup, select **Copy AI prompt** and paste it into your coding agent with the target repository open. The prompt includes the workflow and asks the agent to validate its changes.

1. For manual setup, select **Set up manually**, then **Copy workflow**.
2. Copy the workflow into `.github/workflows/<bot-name>.yml` in your repository. Set the values called out in the setup and keep the generated permissions.
3. Put the workflow on the default branch. Use **Run workflow** for a scheduled bot when offered, or trigger the event the workflow listens for.

The [default-branch CI watchdog](bots/default-branch-ci-watchdog) is a starting point for CI monitoring. Set `CI_WORKFLOW` to the workflow that runs on default-branch pushes. It opens one issue when CI fails and closes it after a successful retry or a newer passing run.

### Run on your own server

Use **Download and run** for a released Linux binary, **Build and run** when the catalog offers a source build, or **Docker Compose** to build a container. Source builds need Go 1.25 or later. Scheduled bots need a repository such as `REPO=owner/repo`. Webhook bots need a reachable HTTPS endpoint and a matching webhook secret.

See the [deployment guide](docs/deploying-bots.md) for commands, credentials, and first-run checks. Try a bot locally with the [offline preview](docs/preview.md) before connecting it to GitHub.

## Bots

| Bot | What it does | Mode |
| --- | --- | --- |
| [pr-size-labeler](bots/pr-size-labeler) | When someone opens a pull request, this bot looks at how much code changed and sticks a size label on it — XS for tiny fixes, XL for monsters. Giant PRs are hard to review, so it gently nudges the author to split them. | webhook |
| [first-touch-welcomer](bots/first-touch-welcomer) | The first time someone opens an issue or pull request in your project, this bot posts a friendly welcome comment. New contributors feel noticed instead of shouting into the void. | webhook |
| [stale-bot](bots/stale-bot) | Hunts down issues and pull requests nobody has touched in 30 days, marks them as stale, and closes them a week later if nobody responds. Any comment resets the clock. | cron |
| [branch-sweeper](bots/branch-sweeper) | Deletes branches that were merged months ago and are just cluttering up the branch list. It double-checks before deleting anything, and never touches protected branches. | webhook |
| [conventional-pr-check](bots/conventional-pr-check) | Makes sure every pull request title follows the conventional format like 'fix: crash on startup' or 'feat: dark mode'. Keeps your history readable and your changelogs automatic. | webhook |
| [reviewer-assigner](bots/reviewer-assigner) | Checks which files a pull request changes and asks the right people to review the code. | webhook |
| [duplicate-issue-hunter](bots/duplicate-issue-hunter) | Comments on new issues with links to similar reports so maintainers can decide whether to close a duplicate. | webhook |
| [todo-tracker](bots/todo-tracker) | Watches for new TODO and FIXME comments in the code and opens a tracking issue for each one, so they don't rot in the codebase forgotten. Closes the issue when the TODO is removed. | webhook |
| [merge-conflict-detector](bots/merge-conflict-detector) | Warns you the moment a pull request can no longer merge cleanly because the main branch moved on. Flips the warning to resolved when you fix it. | webhook |
| [auto-merger](bots/auto-merger) | Merges pull requests automatically once they're approved and all checks pass. No more sitting around waiting to click the green button. | webhook |
| [repo-digest](bots/repo-digest) | Posts a weekly issue with merged pull requests, opened and closed issues, and top contributors. | cron |
| [pr-template-checker](bots/pr-template-checker) | Checks that pull request authors actually filled in the template instead of leaving the placeholder text. Reminds them politely if they didn't. | webhook |
| [release-drafter](bots/release-drafter) | Keeps a draft release up to date as pull requests merge, grouped by change type. When it's time to ship, your release notes are already written. | webhook |
| [keyword-issue-labeler](bots/keyword-issue-labeler) | Reads new issues and labels them based on what they mention — 'crash' gets the bug label, 'feature request' gets enhancement. Instant triage with zero effort. | webhook |
| [ci-failure-commenter](bots/ci-failure-commenter) | When CI fails on a pull request, this bot posts a compact comment explaining what broke, with links to the logs. Updates the same comment when it goes green again. | webhook |
| [pr-aging-bot](bots/pr-aging-bot) | Flags pull requests that have been sitting open too long without review. Old PRs die in silence; this makes them visible. | cron |
| [review-reminder](bots/review-reminder) | Tags requested reviewers in a comment when a pull request has been waiting too long for review. | cron |
| [issue-triage-reminder](bots/issue-triage-reminder) | Reminds maintainers about new issues that nobody has labeled or answered. Nothing slips through the cracks. | cron |
| [changelog-checker](bots/changelog-checker) | Reminds authors to update the changelog when their pull request changes user-facing behavior. No more forgotten entries at release time. | webhook |
| [license-header-checker](bots/license-header-checker) | Checks that new source files carry the project's license header. Keeps you compliant without manual review. | webhook |
| [pr-path-labeler](bots/pr-path-labeler) | Labels pull requests by which part of the codebase they touch — frontend, backend, docs — so you can filter work by area. | webhook |
| [contributor-milestones](bots/contributor-milestones) | Celebrates contributors when they hit milestones — first PR merged, tenth, fiftieth. Small celebrations keep people coming back. | webhook |
| [breaking-change-guard](bots/breaking-change-guard) | Flags pull requests that look like they break existing behavior, so they get extra scrutiny before merging. | webhook |
| [release-reminder](bots/release-reminder) | Nags you when lots of unreleased work has piled up on the main branch. A gentle push to actually ship. | cron |
| [docs-link-checker](bots/docs-link-checker) | Checks links in your documentation and README, and reports the dead ones. Nothing embarrasses like a 404 in the getting-started guide. | cron |
| [issue-form-validator](bots/issue-form-validator) | Makes sure new issues follow your template — a bug report without steps to reproduce gets a friendly request to fill it in properly. | webhook |
| [flaky-test-tracker](bots/flaky-test-tracker) | Notices when the same test fails intermittently across runs and files a tracking issue. Flaky tests stop being invisible. | webhook |
| [discussion-triage-bot](bots/discussion-triage-bot) | Flags discussions that have been sitting unanswered. Questions from your community deserve replies. | cron |
| [project-board-sync](bots/project-board-sync) | Keeps your GitHub project board in sync automatically — new issues and PRs land on the board, status follows the work. | webhook |
| [default-branch-ci-watchdog](bots/default-branch-ci-watchdog) | Opens an issue when a workflow fails on the default branch and closes it after a successful retry or a newer passing run. | cron |

## Documentation

- [Deployment and troubleshooting](docs/deploying-bots.md) covers Actions, self-hosting, and what to check when a bot does not run.
- [Permissions and webhook events](docs/permissions.md) explains how to grant each bot the access it needs.
- [Package installation](docs/package-managers.md) and [release verification](docs/verifying-releases.md) cover Linux downloads, checksums, and signatures.
- [Bot catalog review](docs/bot-catalog-review.md) explains which bots were retired and what replaces them.

## Contributing

Bot entry points live in `bots/`, and shared scheduling, webhook handling, and GitHub API code live in `shared/ghbot/`. The [manifest](manifest.json) drives the generated catalog and bot list.

See the [contributing guide](CONTRIBUTING.md) for local checks, catalog updates, and the release process. For vulnerabilities, follow the [security policy](SECURITY.md).

Licensed under the [MIT License](LICENSE).
