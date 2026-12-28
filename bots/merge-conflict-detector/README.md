# merge-conflict-detector

When the default branch moves, checks every open PR and comments on the ones that now conflict — no more surprise red merge buttons.

## Setup

```bash
go build -o merge-conflict-detector ./bots/merge-conflict-detector
export GITHUB_TOKEN=... WEBHOOK_SECRET=...
./merge-conflict-detector   # listens on :8109
```

## Webhook

- URL: `http://your-server:8109/webhook`
- Events: **Push**
- Permissions: `pull-requests: write`

## Notes

- Checks open PRs whose base or head matches the branch that received a push. Set the push filter to include the branches you want to monitor.
- GitHub computes mergeability asynchronously. The bot tries up to three times and leaves the current warning alone if the result is unknown.
- One comment follows each PR through conflict and recovery.
