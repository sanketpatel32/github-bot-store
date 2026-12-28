# pr-size-labeler

Labels every PR `size/XS` through `size/XL` by total lines changed (additions + deletions), and comments a gentle nudge on XL PRs suggesting a split.

| Size | Lines changed |
|------|---------------|
| XS | < 20 |
| S | < 100 |
| M | < 300 |
| L | < 800 |
| XL | 800+ |

## Setup

```bash
go build -o pr-size-labeler ./bots/pr-size-labeler
export GITHUB_TOKEN=... WEBHOOK_SECRET=...
./pr-size-labeler   # listens on :8101
```

## Webhook

- URL: `http://your-server:8101/webhook`
- Events: **Pull requests**
- Permissions: `pull-requests: write`

## Configuration

The bot excludes generated files by default. Set `EXCLUDE_GENERATED=false` to include them, or customize the list with `GENERATED_PATTERNS`. Four increasing bounds in `SIZE_TIER_MAX` replace the defaults. A shared service can select [repository-specific bounds](../../docs/repository-policies.md).

The bot adds the new size before removing any obsolete managed size labels. It keeps unrelated labels. A PR already carrying the correct size generates no writes.
