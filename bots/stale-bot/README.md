# Stale cleanup

This scheduled bot marks inactive issues or PRs and posts a warning. It requires a recorded warning, a current stale label and a fresh check for activity before closing anything. An item with a stale label and no saved warning is left for review.

The [setup ZIP](../../docs/index.html#setup/stale-bot) starts in dry-run mode, limits each sweep to ten items and leaves issues open. This repository also uses warnings only. Existing standalone installations keep their previous defaults.

## Standalone settings

| Environment variable | Standalone default | Behavior |
| --- | --- | --- |
| `REPO` | Required | Repository in owner/repo form |
| `STALE_DAYS` | 30 | Days without activity, 1–365 |
| `CLOSE_AFTER_DAYS` | 7 | Set 0 for warnings only, or 1–90 days to allow closure |
| `MAX_ITEMS_PER_RUN` | Unlimited | Optional cap of 1–1,000 affected items |
| `SWEEP_INTERVAL_HOURS` | 12 | Hours between sweeps, 1–168 |
| `EXEMPT_LABELS` | None | Additional labels. The pinned label always protects the item. |
| `EXEMPT_TITLE_PREFIXES` | None | Comma-separated prefixes, such as `[P0],[P1],[P2]` |
| `EXEMPT_PRS` | false | Skip all PRs |
| `EXEMPT_DRAFT_PRS` | true | Skip draft PRs |
| `EXEMPT_BOTS` | false | Skip bot authors |
| `EXEMPT_ASSIGNED` | false | Skip assigned items |
| `EXEMPT_MILESTONE` | false | Skip items with milestones |
| `DRY_RUN` | false | Preview decisions without changing GitHub or the timer file |

Store `stale-state.json` on persistent storage or set `STATE_FILE` to another path. New activity, removal of the stale label or an exemption cancels the timer. Turning closure back on after a warning-only run requires a new warning and a full grace period. Do not reuse one state file across unrelated instances.

Build with `go build -o stale-bot ./bots/stale-bot`. Follow [self-hosting](../../docs/deploying-bots.md#self-host) for credentials. The health endpoint listens on port 8103. No webhook is needed.
