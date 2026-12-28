# Default branch CI watchdog

Find out when a change breaks the main branch. The bot checks push runs of one GitHub Actions workflow on the default branch and opens an issue with a link to the failed run. New failures update that issue. A successful retry or a newer passing run closes it.

The bot skips canceled and non-decisive results. It waits while the latest eligible run is in progress and leaves existing alerts open when the selected workflow is missing or inaccessible.

If an older alert links to a run that GitHub no longer retains, the bot reports the issue number and leaves it open. Check the current workflow result before resolving that alert manually.

## Run in GitHub Actions

1. Open the [watchdog setup](https://sanketpatel32.github.io/repo-triage/#setup/default-branch-ci-watchdog) and choose **GitHub Actions**.
2. Set `CI_WORKFLOW` to the workflow filename under `.github/workflows/`, such as `ci.yml`, or its quoted numeric ID. Choose the workflow that runs on pushes to your default branch.
3. Use **Download setup ZIP**. Review and commit the workflow and included Go source on your default branch. The default schedule is hourly at minute 17 UTC. Open **Actions** and select **Run workflow** to check the dry-run log. See [deployment instructions](../../docs/deploying-bots.md).

The workflow uses the bot source you commit to your default branch. Review changes to that source before deploying an update. Runs are serialized so two jobs cannot report the same failure at once.

## Run on your server

```sh
go build -o default-branch-ci-watchdog ./bots/default-branch-ci-watchdog
export REPO=your-account/your-project CI_WORKFLOW=ci.yml
export GITHUB_TOKEN_FILE=/run/secrets/github_token
./default-branch-ci-watchdog
```

Use a token with Actions read and Issues write access to the configured repository. Run one instance per repository and workflow. Change the polling interval with `SWEEP_INTERVAL_HOURS`. The default is one hour, and the health endpoint listens on port 8133.
