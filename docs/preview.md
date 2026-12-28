# Try a bot locally

Run from the repository root with Go 1.25 or later. No GitHub account, webhook registration or token is required.

```sh
go run ./tools/previewtest -scenario bug-report-issue -bot keyword-issue-labeler
go run ./tools/previewtest -scenario large-pr -bot pr-size-labeler
```

The command compiles the bot, replays a local event and prints the methods, paths and bodies the bot sent to a loopback API. It uses a temporary working directory and a synthetic token. The equivalent shell entry point is `tools/preview.sh large-pr pr-size-labeler`.

## Check behavior

```sh
go run ./tools/previewtest
go test ./bots-runner
```

The first command checks all ten PR metadata jobs for fork, Dependabot and same-repository contributions. It checks expected writes, denied reads and writes, dry runs, failed CI, a passing rerun, an outdated PR head and third-party check feedback. It also replays all four [manual bot trials](deploying-bots.md#try-selected-items) against a fake API, verifying that dry runs write nothing and only selected open items change when writes are enabled.

The second starts two real webhook processes behind the signed gateway and verifies isolation and shutdown. These tests do not register webhooks, merge actual pull requests or test an organization’s live token policy.

## Add a fixture

Create a directory under `fixtures/` using lowercase letters, numbers and hyphens. Add a sanitized `payload.json` containing the repository `example/demo` and a `responses.json` object. Keys are `GET /repos/example/demo/...` paths, optionally including the query string. Values are JSON responses. Use [large-pr](../fixtures/large-pr) as an example.

The preview detects PR or issue events from the payload. It reports missing reads and returns a local 404 for them. Add any new regression assertions to [the replay tool](../tools/previewtest). Keep real credentials, private content and personal data out of fixtures.
