# release-reminder

Tracks unreleased commits on the default branch in a GitHub issue. At or above the threshold, the bot updates the oldest open issue with its marker on the first line, or creates one if none exists. Below the threshold, it closes the tracked issue. It leaves an unchanged reminder alone. Before the first release, the title shows the age of the first commit only when its date is available and in the past.

Keep the first line intact. The bot can still find its reminder if the `release` label is missing. If older runs created duplicates, keep the oldest matching issue and review the others manually. Run one scheduler per repository to avoid overlapping checks.

The bot needs read access to repository contents and write access to issues. When a release comparison or issue lookup fails, the bot skips the update. Run `go test ./bots/release-reminder` from the repository root to check the workflow against a local fake GitHub API.

| Env | Default | Purpose |
|---|---|---|
| `REPO` | — | owner/repo (required) |
| `THRESHOLD_COMMITS` | 20 | unreleased commits that trigger the reminder |
| `PORT` | 8124 | health endpoint |
