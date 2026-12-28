# Repo Triage

Repo Triage checks GitHub for failed builds, pull requests waiting for review and issues that might close too soon. Each finding links to the work and explains what you can fix yourself or automate with a bot.

**[Check a public repo](https://sanketpatel32.github.io/repo-triage/)** · [Try the cleanup bot](https://sanketpatel32.github.io/repo-triage/#example-intro) · [Check a private repo](#run-locally)

Paste a GitHub link or `owner/repo` and choose **Check repo**. Links to issues, pull requests and builds work too. The page reads public data directly from GitHub. It needs no sign-in, runs no code from the repository and makes no changes. You can also open [docs/index.html](docs/index.html) from a checkout.

The [saved example](https://sanketpatel32.github.io/repo-triage/#example/protected) shows this project before we fixed four problems. We found priority issues marked stale, [duplicate release reminders](https://github.com/sanketpatel32/repo-triage/issues/155), [bots missing build results](https://github.com/sanketpatel32/repo-triage/issues/97) and [bots unable to update pull requests from forks](https://github.com/sanketpatel32/repo-triage/issues/98). Choose **Check the repo today** to compare it with the current repository.

## Try a bot on just the items you pick

The homepage shows six issues from a December 2026 check of `cli/cli`. At 30 days of inactivity all six would get a reminder. At 90 days only four would. Changing the delay updates the list and the proposed comment without contacting GitHub.

In your own report, choose **Preview changes** for quiet issues, issues awaiting triage, overdue reviews or pull request age labels. Select up to ten items. **Save plan** gives you a Markdown checklist. **Download trial ZIP** builds a [manual GitHub Actions workflow](docs/deploying-bots.md#try-selected-items) for those numbers in that repository.

The preview uses the report’s snapshot. It excludes review requests with failed or blocked builds in that report and links to the runs. The workflow rechecks the selected items when you run it. It logs changes by default. Cleanup trials can post reminders but never close issues.

## Run locally

On the site, choose **Private repo?** to download the checker and build a command for your repository. You’ll need Node.js 22 or later and a signed-in [GitHub CLI](https://cli.github.com/) for private repositories. From a checkout, you can run the same checks with these commands.

```sh
node tools/check-repo.mjs owner/repo
node tools/check-repo.mjs owner/repo --gh --workflows --save before.json
node tools/check-repo.mjs owner/repo --gh --workflows --compare before.json --save after.json
```

- Omit `owner/repo` to use the current checkout’s GitHub origin. `--gh` uses the signed-in [GitHub CLI](https://cli.github.com/) for private repositories or higher request limits.
- The terminal prints Markdown. `--save` writes a new JSON file. Choose **Open saved report** to inspect it in the browser. Only the theme is saved in browser storage.
- Compare two reports for the same repository to see what is new and what is no longer visible. A change in coverage can also remove an item from the results.
- Exit status `0` means the requested reads succeeded within the stated limits. `1` means the check failed. `2` means some reads failed and the report is partial.
- Reports contain titles, repository and workflow names, timestamps, counts and GitHub references. Keep private reports local. Tokens, issue bodies and workflow source stay out of the exported data.

## What gets checked

| Evidence | Default | Expanded with `--full` |
| --- | --- | --- |
| Open issues and PRs | Up to 100 least recently updated and 100 most recent | Up to 10,000 |
| Push runs on the default branch | Latest 100 | Latest 1,000 |
| PR builds | Latest 100 runs matched to up to 100 current PR heads | Latest 100 runs matched against up to 10,000 heads |
| Pending individual reviews | Up to 3 complete timelines | Up to 100 timelines of up to 10 pages each |
| Workflow files, only with `--workflows` | Up to 12, prioritizing likely bot jobs | Up to 100 |

Broken builds, blocked runs and priority work at risk of closure come first. Review timing uses the latest request, including re-requests. Age labels and title conventions are optional. A human makes approval decisions. The check uses bot defaults and reports missing evidence, so a quiet result only covers the data checked.

The release check compares the latest published release with the default branch. It looks for duplicate reminders and reminders below their recorded threshold. Choose **Include workflow files** to check for Go bot commands and Repo Triage Action steps on the default branch. The checker can miss dynamic commands, reusable workflows, external installations and unusual YAML layouts.

## Act on a finding

1. Follow the links to the issue, PR, build or workflow line. If the repo already runs the bot, compare the current job first.
2. For recurring automation, choose **Full setup** or **Set up bot**. Review the suggested fix first if there’s an existing workflow. The setup starts in dry-run mode. Download the ZIP for the selected bot. It includes the source needed by its workflow.
3. Review the diff and the preview log. A new workflow goes under `.github/workflows/`. An update template goes under `.github/repo-triage/examples/` so it cannot start a second job.

[Try the local replays](docs/preview.md) without GitHub credentials. The [deployment guide](docs/deploying-bots.md) covers GitHub Actions, Docker Compose and local Go builds. Self-hosters can use [per-repository policies](docs/repository-policies.md) and [one signed webhook for several bots](bots-runner/README.md).

## Bots

| Bot | What it does | Mode |
| --- | --- | --- |
| [pr-size-labeler](bots/pr-size-labeler) | Labels pull requests from XS to XL by changed lines. Excludes generated files by default. | webhook |
| [first-touch-welcomer](bots/first-touch-welcomer) | Posts a welcome comment on a contributor’s first issue or pull request. | webhook |
| [stale-bot](bots/stale-bot) | Warns about inactive work and can close it after a grace period. New setups leave work open. | cron |
| [branch-sweeper](bots/branch-sweeper) | Deletes the source branch after a merge if its tip has not changed and no other open PR needs it. | webhook |
| [conventional-pr-check](bots/conventional-pr-check) | Checks PR titles against conventional commit types and posts a commit status. | webhook |
| [reviewer-assigner](bots/reviewer-assigner) | Requests reviewers from CODEOWNERS for the files a pull request changes. | webhook |
| [duplicate-issue-hunter](bots/duplicate-issue-hunter) | Suggests up to three similar issues in a comment. Maintainers decide whether to close a report. | webhook |
| [todo-tracker](bots/todo-tracker) | Opens issues for new TODO and FIXME comments on the default branch and closes them when removed. | webhook |
| [merge-conflict-detector](bots/merge-conflict-detector) | Checks pull requests after a branch push and updates one warning when a conflict clears. | webhook |
| [auto-merger](bots/auto-merger) | Merges a labeled PR at the verified commit after its checks pass. Enforce approvals through branch protection. | webhook |
| [repo-digest](bots/repo-digest) | Summarizes merged pull requests, issue activity and top contributors in a weekly issue. | cron |
| [pr-template-checker](bots/pr-template-checker) | Flags missing or empty PR template sections in one comment and updates it after edits. | webhook |
| [release-drafter](bots/release-drafter) | Adds each merged pull request to a draft release, grouped by change type. | webhook |
| [keyword-issue-labeler](bots/keyword-issue-labeler) | Labels new or edited issues by keywords in the title and body. | webhook |
| [ci-failure-commenter](bots/ci-failure-commenter) | Links to the failed build on a PR and updates the existing comment after recovery. | webhook |
| [pr-aging-bot](bots/pr-aging-bot) | Updates an age label as an open PR reaches 7, 14 and 30 days. | cron |
| [review-reminder](bots/review-reminder) | Mentions an individual reviewer when the latest request has waited 24 hours without a reminder. | cron |
| [issue-triage-reminder](bots/issue-triage-reminder) | Adds needs-triage to issues without labels, assignees or a milestone after 24 hours. | cron |
| [changelog-checker](bots/changelog-checker) | Reports a failing status when a pull request omits the changelog and has no skip label. | webhook |
| [license-header-checker](bots/license-header-checker) | Checks new source files for a license header and lists missing headers in a PR comment. | webhook |
| [pr-path-labeler](bots/pr-path-labeler) | Applies existing area labels based on the directories a pull request changes. | webhook |
| [contributor-milestones](bots/contributor-milestones) | Thanks contributors at 1, 5, 10, 25, 50 and 100 merged pull requests. | webhook |
| [breaking-change-guard](bots/breaking-change-guard) | Reports a failing status until a declared breaking change has the breaking-change label. | webhook |
| [release-reminder](bots/release-reminder) | Tracks the gap between the latest release and the default branch in one issue. The default threshold is 20 commits. | cron |
| [docs-link-checker](bots/docs-link-checker) | Scans Markdown files for broken external links and lists them in a tracking issue. | cron |
| [issue-form-validator](bots/issue-form-validator) | Flags missing or placeholder text in issue forms and clears its feedback after edits. | webhook |
| [flaky-test-tracker](bots/flaky-test-tracker) | Tracks checks that fail and then pass on the same commit. Opens an issue after three occurrences. | webhook |
| [discussion-triage-bot](bots/discussion-triage-bot) | Lists discussions with no replies or accepted answer after three days. | cron |
| [project-board-sync](bots/project-board-sync) | Adds issues and pull requests to a GitHub project and updates their status on assignment or closure. | webhook |
| [default-branch-ci-watchdog](bots/default-branch-ci-watchdog) | Opens one issue for a failing push workflow and closes it when the workflow passes again. | cron |

## Documentation

- [Deployment and troubleshooting](docs/deploying-bots.md) covers Actions, self-hosting, and what to check when a bot does not run.
- [Permissions and webhook events](docs/permissions.md) explains how to grant each bot the access it needs.
- [Package installation](docs/package-managers.md) and [release verification](docs/verifying-releases.md) cover Linux downloads, checksums, and signatures.
- [Bot catalog review](docs/bot-catalog-review.md) explains which bots were retired and what replaces them.

## Contributing

Bot entry points live in `bots/`, and shared scheduling, webhook handling, and GitHub API code live in `shared/ghbot/`. The [manifest](manifest.json) drives the generated catalog and bot list.

See the [contributing guide](CONTRIBUTING.md) for local checks, catalog updates, and the release process. For vulnerabilities, follow the [security policy](SECURITY.md).

Licensed under the [MIT License](LICENSE).
