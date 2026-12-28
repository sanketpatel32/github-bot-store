# Run several bots

Use the supervisor for independent processes. Use gateway mode when several webhook bots need to share one public endpoint. Existing bot binaries still run on their own.

## Signed gateway

From the repository root, build the runner and the selected webhook bots side by side. The runner reads the trusted [manifest](../manifest.json) for ports, event types and supported actions.

```sh
mkdir -p bin
go build -o bin/bots-runner ./bots-runner
go build -o bin/pr-size-labeler ./bots/pr-size-labeler
go build -o bin/conventional-pr-check ./bots/conventional-pr-check
```

Save the following as `gateway.json`. Replace the example repository with yours. Keep credentials out of this file.

```json
{
  "version": 1,
  "state_dir": ".repo-triage-state",
  "bots": [
    {
      "name": "pr-size-labeler",
      "repositories": ["team/code"],
      "token_env": "SIZE_TOKEN",
      "events": ["pull_request"],
      "settings": { "SIZE_TIER_MAX": "20,100,300,800" },
      "dry_run": true
    },
    {
      "name": "conventional-pr-check",
      "repositories": ["team/code"],
      "token_env": "TITLE_TOKEN",
      "dry_run": true
    }
  ]
}
```

```sh
export WEBHOOK_SECRET_FILE=/run/secrets/github_webhook
export SIZE_TOKEN_FILE=/run/secrets/size_token
export TITLE_TOKEN_FILE=/run/secrets/status_token
./bin/bots-runner -config gateway.json -manifest manifest.json
```

The gateway listens on `127.0.0.1:8100` by default. `BIND_ADDR` and `PORT` change only the gateway listener. Expose `POST /webhook` over HTTPS. Use `application/json`, the same webhook secret and the union of the selected bots’ GitHub events. Check `GET /healthz` for readiness of every child.

- Each child has a private loopback port, working directory, spool, signing secret and scoped token. `token_env` names a variable or its `_FILE` counterpart. Avoid sharing a write token across jobs. Keep the state directory private. A gateway isolates configuration, while child processes still share the host’s operating system account.
- `events` can narrow the bot’s manifest subscriptions. Omitting it selects all supported events. `repositories` is required. Unknown bots, scheduled bots, unsupported settings, invalid subscriptions, duplicate selections, missing credentials and port conflicts stop startup. Set a numeric `port` on a child to override its manifest port.
- `dry_run` defaults to true. Set it to false for each bot only after reviewing the logs. The per-bot settings allowlist lives in [gateway.go](gateway.go). The size and reviewer bots accept a trusted [policy file](../docs/repository-policies.md). A workflow-run subscription needs `CI_WORKFLOW_NAME`.
- The gateway verifies the signature and routes matching events in parallel. A child acknowledges after writing to its own spool. `202` reports acceptance or no matching subscription. A rejected handoff returns `503` and identifies the unavailable child. Check logs before redelivering the original event. A later API error leaves that bot’s copy in its spool for the next restart. After repeated failures, inspect the retained `.failed` file and reconcile any earlier writes before manually retrying. Delivery is not exactly once.
- Configuration is read on startup. Restart to apply changes. The runner restarts a crashed process with exponential backoff. Shutdown cancels the children and waits for them to exit.

## Independent listeners

```sh
./bin/bots-runner pr-size-labeler conventional-pr-check
```

The positional command shares your environment. With several bots it ignores the shared `PORT` so each bot uses its usual port. It gives each bot its own subdirectory under `SPOOL_DIR` if configured. Use separate processes for independent credentials or gateway mode for webhook bots.

## Verify locally

`go test ./bots-runner` builds two actual child binaries and sends a signed event to loopback. A local API accepts the label and rejects the status. The test checks credential isolation, the two spools and shutdown.

`go test -run '^$' -bench Gateway -benchmem ./bots-runner` measures two-way routing with a mock HTTP transport. On Linux amd64 with Go 1.26.12 the fixture allocated about 14 KB per delivery. This measures request handling only. Each selected bot still has its own process.
