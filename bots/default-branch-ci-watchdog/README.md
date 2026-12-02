# Default branch CI watchdog

Find out when a change breaks the main branch. The bot checks push runs of one GitHub Actions workflow on the default branch and opens an issue with a link to the failed run. New failures update that issue. A successful retry or a newer passing run closes it.

The bot skips canceled and non-decisive results. It waits while the latest eligible run is in progress and leaves existing alerts open when the selected workflow is missing or inaccessible.

If an older alert links to a run that GitHub no longer retains, the bot reports the issue number and leaves it open. Check the current workflow result before resolving that alert manually.

## Run in GitHub Actions

1. Open the watchdog in the [Bot Store](https://sanketpatel32.github.io/github-bot-store/) and choose **Set up manually**, then **Copy workflow**. You can also select **Copy AI prompt** and paste it into a coding agent with your repository open.
2. Set `CI_WORKFLOW` to the workflow filename under `.github/workflows/`, such as `ci.yml`, or its quoted numeric ID. Choose the workflow that runs on pushes to your default branch.
3. Save the YAML as `.github/workflows/default-branch-ci-watchdog.yml` on your default branch. The schedule is hourly at minute 17 UTC. To check the setup immediately, open **Actions** and select **Run workflow**.

The generated workflow pins `BOT_STORE_COMMIT` to a reviewed revision in the public Bot Store repository. Keep the pin unless you are upgrading to another reviewed commit that contains the watchdog. The workflow fetches the source without repository credentials, builds the bot, and serializes its runs. Each sweep uses the repository token with Actions read and Issues write permissions.

## Run on your server

```sh
go build -o default-branch-ci-watchdog ./bots/default-branch-ci-watchdog
export REPO=your-account/your-project CI_WORKFLOW=ci.yml
export GITHUB_TOKEN_FILE=/run/secrets/github_token
./default-branch-ci-watchdog
```

Use a token with Actions read and Issues write access to the configured repository. Run one instance per repository and workflow. Change the polling interval with `SWEEP_INTERVAL_HOURS`. The default is one hour, and the health endpoint listens on port 8133.
