# issue-triage-reminder

Marks issues `needs-triage` when they sit unlabeled/unassigned past a grace period. It removes the mark automatically once a maintainer triages them.

| Env | Default | Purpose |
|---|---|---|
| `REPO` | — | owner/repo (required) |
| `GRACE_HOURS` | 24 | grace period before marking |
| `MAX_ITEMS_PER_RUN` | Unlimited | Optional limit of 1 to 1,000 items. The setup ZIP starts with 10. |
| `PORT` | 8118 | health endpoint |
