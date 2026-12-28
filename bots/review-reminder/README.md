# review-reminder

Reminds individual reviewers after the latest request reaches the configured age. Earlier reminders do not suppress a new request. Draft PRs are skipped.

## Run in GitHub Actions

Download the [setup ZIP](../../docs/index.html#setup/review-reminder) and follow the [deployment guide](../../docs/deploying-bots.md). The workflow uses `pull-requests: write` for reminders. It verifies the request time against the timeline.

| Env | Default | Purpose |
|---|---|---|
| `REPO` | — | owner/repo (required) |
| `REMIND_AFTER_HOURS` | 24 | Hours after the review request before nudging. Fractional hours are supported, for example `0.1` for six minutes. |
| `MAX_ITEMS_PER_RUN` | Unlimited | Optional limit of 1 to 1,000 PRs. The setup ZIP starts with 10. |
| `PORT` | 8117 | health endpoint |
