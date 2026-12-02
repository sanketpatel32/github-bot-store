# review-reminder

Nudges requested reviewers when a PR waits too long — one reminder per reviewer per PR.

| Env | Default | Purpose |
|---|---|---|
| `REPO` | — | owner/repo (required) |
| `REMIND_AFTER_HOURS` | 24 | Hours after the review request before nudging. Fractional hours are supported, for example `0.1` for six minutes. |
| `PORT` | 8117 | health endpoint |
