# reviewer-assigner

Auto-assigns reviewers to PRs based on which paths changed — a lightweight, self-hosted alternative to CODEOWNERS auto-assignment.

## Setup

The bot looks for CODEOWNERS on the PR’s target branch. You can use [repository-specific rules](../../docs/repository-policies.md) to override this lookup. For a repository without CODEOWNERS, create `reviewers.json` in the bot’s working directory.

```json
{
  "src/frontend/": ["alice"],
  "src/backend/": ["bob", "carol"],
  "docs/": ["dave"],
  "": ["fallback-dev"]
}
```

Keys are path patterns. Longer patterns take precedence, and the empty pattern supplies a fallback.

```bash
go build -o reviewer-assigner ./bots/reviewer-assigner
export GITHUB_TOKEN=... WEBHOOK_SECRET=...
./reviewer-assigner   # listens on :8106
```

## Webhook

- URL: `http://your-server:8106/webhook`
- Events: **Pull requests**
- Permissions: `pull-requests: write` and `contents: read` for CODEOWNERS.

## Notes

- Never assigns the PR author as their own reviewer.
- Re-runs on new pushes, so late-added files still pull in the right people.
