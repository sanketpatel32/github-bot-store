# review-reminder

Nudges requested reviewers when a PR waits too long — one reminder per reviewer per PR.

## Run in GitHub Actions

Copy the workflow from the [Bot Store](https://sanketpatel32.github.io/github-bot-store/#setup/review-reminder) into `.github/workflows/review-reminder.yml`. The workflow uses `pull-requests: write` to post the reminder on the pull request.

| Env | Default | Purpose |
|---|---|---|
| `REPO` | — | owner/repo (required) |
| `REMIND_AFTER_HOURS` | 24 | Hours after the review request before nudging. Fractional hours are supported, for example `0.1` for six minutes. |
| `PORT` | 8117 | health endpoint |
