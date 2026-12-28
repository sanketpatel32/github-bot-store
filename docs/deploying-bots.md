# Deploy a bot

Check the [evidence](../README.md#what-gets-checked) first. If a workflow already handles the job, review its trigger, schedule and permissions before adding another one. The report never changes GitHub.

## Try selected items

1. In a report, choose **Preview changes** for stale cleanup, issue triage, review reminders or PR age labels. Pick a delay when offered. The preview uses only the items in that finding. A longer delay removes selections that no longer qualify. Review reminders skip PRs with failed or blocked builds recorded in the report. Check those links again if the build status has changed.
2. Pick up to ten items. **Save plan** exports their titles and links as a Markdown checklist. Keep private plans local. **Download trial ZIP** includes the repo name, item numbers, settings and bot source. It omits the report and item titles.
3. Review and commit the included `.github/workflows/trial-<bot>.yml` and `.github/repo-triage/trials/<bot>/` together on the default branch. A new trial of the same bot replaces the previous selection in those files. Existing scheduled workflows and caches use separate paths.
4. In **Actions**, select the trial and choose **Run workflow** on the default branch. Leave **Apply changes** unchecked. The read-only job posts a summary with a link and proposed action for each selected item, including any it skipped. If the list looks right, start another run with **Apply changes** checked. Only the second job can write, after a successful preview. Both jobs in that run use the same source commit.
5. Review the results on GitHub. The trial has no schedule. Remove its workflow and source folder when you’re done.

The workflow passes `TRIAL_ITEMS` in the form `owner/repo#17,42`. The bundled bot fetches those numbers directly and checks whether the items are still open and eligible. An invalid selection or repository mismatch fails the job. A trial may create a missing repository label. Cleanup trials never close issues or reuse scheduled timers. Reviewers and age labels can change between the saved check and a run. The build filter applies when choosing PRs in the report, so recheck CI before sending reminders.

## GitHub Actions

1. Choose **Full setup** or **Set up bot** in a finding, or **Set up** in the [library](https://sanketpatel32.github.io/repo-triage/#gallery). For existing jobs, review the fix and choose **Preview updated workflow**. Set the workflow name, thresholds or schedule. Keep **Dry run** selected.
2. Open **Preview file** and inspect the permissions. Select **Download setup ZIP**. Unpack into a temporary directory and review the files before copying them to the target repository. Include the hidden `.github` folder.
3. A new installation has `.github/workflows/<bot>.yml` and Go source under `.github/repo-triage/`. Commit both on the default branch. If the source directory already exists, review the differences before replacing anything shared with another bot. **Save YAML** or **Copy workflow** alone assumes that matching source is already present.
4. For an existing bot, **Download update ZIP** puts the inactive example in `.github/repo-triage/examples/`. Merge settings into the existing job. Preserve unrelated permissions, schedules, exemptions, and state. For a job that already builds this repository’s own code, update the bot and shared helpers together.
5. For scheduled bots, use **Run workflow** in Actions. For event-driven bots, inspect the next matching event. Review the dry-run log and the affected items. To enable writes, regenerate with dry run off and review the resulting permission changes. Removing only `DRY_RUN` from a preview workflow leaves a read-only token.

The archive is generated locally from reviewed source in this checkout. It includes the selected bot, the common helpers, `go.mod` and the license. It needs no third-party Go packages. GitHub Actions sets up Go on its runner.

### Reusable composite action

After the rename, change the repository in each `uses` step to `sanketpatel32/repo-triage` and keep the same `@` reference. [GitHub does not redirect Action calls](https://docs.github.com/en/repositories/creating-and-managing-repositories/renaming-a-repository).

For a new setup, pin `uses: sanketpatel32/repo-triage@<reviewed-commit-sha>` to a reviewed commit. With no `version` input the current action builds the bot from that revision. An explicit release tag uses [the Linux installer](package-managers.md). Earlier releases may lack newer event handlers and workflow safeguards.

Pass `bot` and a scoped `token`. Supply one `KEY=VALUE` line per bot setting in `env_config`. Unknown keys fail the action. The bot runs from `GITHUB_WORKSPACE` so a cache step can restore `stale-state.json` or `flaky-state.json` there. Use a trusted workspace and keep the action’s credentials out of PR code.

### Pull requests and CI

Keep untrusted builds on `pull_request` with read permissions. Metadata jobs use [pull_request_target](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#pull_request_target) and check out only trusted default-branch bot code. Never run the PR head, execute shell fragments from event fields, or consume untrusted artifacts or build caches in a privileged job. See [GitHub’s secure use guidance](https://docs.github.com/en/actions/reference/security/secure-use#mitigating-the-risks-of-untrusted-code-checkout).

- For the **PR check commenter**, **flaky tracker** and **auto-merger**, enter the exact `name` of the PR build workflow in `CI_WORKFLOW_NAME`. The generator adds the same name to [workflow_run](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#workflow_run) and filters for completed PR runs. Keep the build and bot workflow names distinct. The bots also support their listed third-party check events.
- For **default branch CI**, set `CI_WORKFLOW` to a filename or numeric workflow ID. A failed push finding supplies the ID. The watchdog maintains a separate issue per workflow.
- Fork and [Dependabot](https://docs.github.com/en/code-security/reference/supply-chain-security/troubleshoot-dependabot/dependabot-on-actions) permissions depend on GitHub policy. Check the actual job permissions. Rejected writes fail the one-shot job. Do not enable write access to a job that executes PR code.
- For **project sync**, provide the `GH_PAT` Actions secret with Projects write access and appropriate repository read permissions. The workflow’s own permissions cannot restrict that separate credential.

### Limit the first run

The generated stale, age, triage and review jobs set `MAX_ITEMS_PER_RUN=10`. Each affected issue or PR counts once even when it requires several API calls. The cap is configurable from 1 to 1,000. Existing self-hosted instances without this setting keep their previous scope.

Stale cleanup starts with issues only, warning without closing. A positive `CLOSE_AFTER_DAYS` permits closure after a fresh warning. Keep the state cache for stale cleanup and flake detection. A stale label by itself never starts a timer. Cache eviction can lose history. Use a persistent volume when reliable retention is essential.

## Self-host

Choose **Local Go build** or **Docker Compose** and enter the repository. Unzip into an empty directory outside your repository. The downloaded source includes changes since v0.1.1. For older Linux releases, see [packages](package-managers.md) and [signature verification](verifying-releases.md).

- **Go build** requires Go 1.25 or newer. Provide `/run/secrets/github_token` and, for a webhook bot, `/run/secrets/webhook_secret`. Inspect the script, then run `sh <bot>.sh`. It binds to loopback. Use a writable state directory.
- **Compose** requires `GITHUB_TOKEN` and, for webhook bots, `WEBHOOK_SECRET` in the process environment. Inspect `compose.yml`, then run `docker compose up --build` from the extracted folder. The port binds to localhost. The named volume keeps state and the webhook spool. Use a distinct Compose project name per deployment.
- **Webhook delivery** requires a matching secret, `application/json`, and HTTPS forwarding to `/webhook`. Restrict the repository list with `ALLOWED_REPOS`. See the [reverse proxy example](../deploy/caddy-reverse-proxy.example) and [permission table](permissions.md). The [gateway](../bots-runner/README.md) can route one webhook to multiple isolated bots.
- **Multiple repositories** can use [local policy settings](repository-policies.md) for size tiers and reviewer mappings. The optional `BOT_LOGIN` identifies the account that owns managed issue and PR comments. Set it when running with a personal token or GitHub App.
- **Rate limits** affect previews too. The client honors [GitHub’s retry headers](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api#handle-rate-limit-errors-appropriately) across calls. A long delay fails the current job or keeps the signed delivery for later replay. Recheck the logs before retrying.
- **Scheduled processes** use `REPO=owner/repo` and run immediately, then at intervals. Keep one active writer per target and persist any state files. The calendar selection in the generator applies to GitHub Actions.

## Troubleshoot

| Symptom | What to check |
| --- | --- |
| Workflow never starts | Confirm the file is on the default branch and inspect its event filters. Check the exact upstream workflow name. |
| Access denied | Check the failed API method, token scope, repository access and [permission reference](permissions.md). |
| Webhook returns 401 | Match the configured secret and the original, unmodified request body. |
| Missing watchdog workflow | Check the workflow filename or ID and the token’s Actions read access. |
| Healthy process with no changes | Inspect dry-run mode, exemptions, event types, repository allowlists and API errors. |

Use the [offline preview](preview.md) to replay events against a local API without credentials.
