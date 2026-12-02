# Deploy a bot

Choose a bot in the [Bot Store](https://sanketpatel32.github.io/github-bot-store/) and open its setup. The bot's README and catalog entry list its required settings, events, and permissions.

## GitHub Actions

To use a coding agent, select **Copy AI prompt** and paste it into the agent with the target repository open. Review the workflow changes it proposes before pushing them.

1. To install manually, open the bot's setup and choose **Set up manually**, then **Copy workflow**. Paste it into `.github/workflows/<bot-name>.yml` in the repository you want to automate.
2. Set the bot-specific values in the YAML. Keep the generated permissions and token reference unless the bot's README calls for different credentials.
3. Put the workflow on the default branch. Open **Actions** and run it manually if **Run workflow** is available. For an event-driven bot, trigger one of the events listed in the YAML.
4. Check the job log and confirm the intended result in GitHub, such as an issue label or a CI alert.

Scheduled workflows run from the default branch and may start after the scheduled minute. [GitHub workflow troubleshooting](https://docs.github.com/en/actions/how-tos/troubleshoot-workflows)

For the [default-branch CI watchdog](../bots/default-branch-ci-watchdog/README.md), set `CI_WORKFLOW` to the workflow that runs on pushes to your default branch. The generated setup builds the watchdog from a pinned Bot Store commit. The watchdog needs Actions read and Issues write.

## Self-host

Use the Linux binary for your architecture when the bot has a released asset. [Package installation](package-managers.md) and [release verification](verifying-releases.md) cover download and verification. To build from source, install Go 1.25 or later. This example builds the watchdog and assumes a token file at the path shown.

```sh
git clone https://github.com/sanketpatel32/github-bot-store.git
cd github-bot-store
go build -o default-branch-ci-watchdog ./bots/default-branch-ci-watchdog
export GITHUB_TOKEN_FILE=/run/secrets/github_token
export REPO=owner/repo CI_WORKFLOW=ci.yml
./default-branch-ci-watchdog doctor
./default-branch-ci-watchdog
```

From another terminal, run `curl -fsS http://127.0.0.1:8133/healthz` to check that the process is listening. Use the bot logs to check whether API calls and scheduled sweeps succeed.

- **Scheduled bots** need `REPO` and any bot-specific settings. Keep one instance per watched target when the bot creates or updates shared state.
- **Webhook bots** need a matching GitHub webhook secret. Set `WEBHOOK_SECRET_FILE` to its file, restrict accepted repositories with `ALLOWED_REPOS`, and expose the bot's `/webhook` route over HTTPS. Select the bot's documented GitHub events and use `application/json`. See the [reverse proxy example](../deploy/caddy-reverse-proxy.example).
- **Long-running processes** can use the [systemd unit](../deploy/systemd-example.service) or the catalog's **Docker Compose** setup. Keep writable state and spool paths on persistent storage where the bot uses them.

## Troubleshoot

| Symptom | What to check |
| --- | --- |
| Workflow does not start | Check the default branch, event filters, and workflow status in GitHub Actions. |
| `Resource not accessible by integration` | Compare the job's token permissions with the [permission guide](permissions.md) and the bot README. |
| Webhook returns `401` | Compare the configured secret with the one GitHub uses to sign the payload. |
| Watchdog reports a missing workflow | Check the filename or ID in `CI_WORKFLOW`, the target repository, and the token's Actions access. |
| `/healthz` responds but the bot does not act | Check the logs for event skips, rejected repositories, and GitHub API errors. |

Use the [offline preview](preview.md) to run the provided webhook scenarios against a fake GitHub API before deploying.
