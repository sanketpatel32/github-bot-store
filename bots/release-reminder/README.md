# release-reminder

Compares the latest release tag with the repository’s default branch. At the threshold it opens one tracking issue. A changed count updates the issue. Falling below the threshold closes it.

Use the [updated setup ZIP](../../docs/index.html#setup/release-reminder) for the lookup fix. The bot checks open issues labeled `release` for the exact tracking marker before creating anything. If the lookup fails, it waits for the next run. When multiple matching issues exist it updates only the newest one and pauses automatic closure. Review replies and leave one tracked thread. Run one schedule per repository.

| Env | Default | Purpose |
|---|---|---|
| `REPO` | — | owner/repo (required) |
| `THRESHOLD_COMMITS` | 20 | unreleased commits that trigger the reminder |
| `PORT` | 8124 | health endpoint |
