# Contributing

The repository uses Go 1.25 or later. CI runs on Go 1.26.

## Develop a bot

Keep Go dependencies in the standard library. Reuse `shared/ghbot` for scheduling, webhook handling, and GitHub API calls.

1. Use an existing webhook or scheduled bot as a starting point.
2. Add the entry point and a README under `bots/<bot-name>/`. Document the required environment variables, token permissions, and webhook events or schedule.
3. Pick an unused port and add the bot to [manifest.json](manifest.json). Set `gh_events`, `actions_perms`, and `required_env` so the catalog can generate the setup.
4. Regenerate the catalog with `go run ./tools/gencatalog`. Review the resulting README table, catalog data, and bot pages. Update [the sitemap](docs/sitemap.xml) when adding or retiring a public bot page.
5. Add the bot to a repository workflow only if this repository should run it. CI discovers bot packages under `bots/` for builds and health checks.

## Run checks

```sh
gofmt -l bots shared
go vet ./...
go test -race ./...
go build ./...
go run ./tools/previewtest
go run ./tools/checkmatrix
```

Format any files listed by `gofmt -l` and use a toolchain with race-detector support. The [offline preview](docs/preview.md) replays webhook events against a local fake API. [CI](.github/workflows/ci.yml) also runs the vulnerability scan and checks that each bot answers `/healthz`.

## Publish

GitHub Pages serves `docs/` from `main`. After publishing catalog changes, check the Pages deployment and verify the live catalog output. The watchdog setup in `docs/index.html` pins a Bot Store source commit. Update the pin to a reviewed commit containing the watchdog changes when publishing a new version of that setup.

The [release workflow](.github/workflows/release.yml) runs on `v*` tags and publishes Linux amd64 and arm64 archives, checksums, and signatures. Check the tagged release assets before changing a bot's catalog setup from source to binaries.

## Reporting bugs

Open an issue with the bot name, version or commit, deployment mode, and triggering event. Include relevant logs with credentials removed. Use the [security policy](SECURITY.md) for vulnerabilities.
