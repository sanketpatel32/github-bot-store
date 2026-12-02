# Default branch CI watchdog

Find out when a change breaks the main branch. The bot checks push runs of one GitHub Actions workflow on the default branch and opens an issue with a link to the failed run. New failures update that issue. A successful retry or a newer passing run closes it.

The bot skips canceled and non-decisive results. It waits while the latest eligible run is in progress and leaves existing alerts open when the selected workflow is missing or inaccessible.

If an older alert links to a run that GitHub no longer retains, the bot reports the issue number and leaves it open. Check the current workflow result before resolving that alert manually.

## Run in GitHub Actions

Choose **Alerts you when the main branch breaks** in the Bot Store, then copy the GitHub Actions setup. Set `CI_WORKFLOW` to the filename under `.github/workflows/` that runs on pushes to your default branch, such as `ci.yml`, or to its quoted numeric ID. Set `BOT_STORE_COMMIT` to the full 40-character SHA of a reviewed commit in this public repository that contains the watchdog. Save the generated workflow on the default branch. GitHub runs the check hourly at minute 17. You can also run it from the Actions tab.

The workflow fetches the public source at the pinned commit without repository credentials. It builds the bot and serializes its runs. Each sweep uses the repository token with Actions read and Issues write permissions.

## Run on your server

```sh
go build -o default-branch-ci-watchdog ./bots/default-branch-ci-watchdog
export REPO=your-account/your-project CI_WORKFLOW=ci.yml
export GITHUB_TOKEN_FILE=/run/secrets/github_token
./default-branch-ci-watchdog
```

Use a token with Actions read and Issues write access to the configured repository. Run one instance per repository and workflow. Change the polling interval with `SWEEP_INTERVAL_HOURS`. The default is one hour, and the health endpoint listens on port 8133.
