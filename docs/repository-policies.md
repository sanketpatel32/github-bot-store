# Per-repository policies

Set `REPO_POLICY_FILE` to a trusted local JSON file when one instance of the PR size labeler or reviewer assigner serves multiple repositories. A policy controls behavior. `ALLOWED_REPOS` still controls access. Store credentials in separate environment variables or secret files.

```json
{
  "version": 1,
  "defaults": {
    "pr-size-labeler": { "size_tier_max": [20, 100, 300, 800] }
  },
  "repositories": {
    "team/core": {
      "reviewer-assigner": {
        "rules": [
          { "pattern": "*", "owners": ["@maintainer"] },
          { "pattern": "/api/", "owners": ["@team/api"] }
        ]
      }
    },
    "team/docs": {
      "pr-size-labeler": { "size_tier_max": [100, 200, 300, 400] },
      "reviewer-assigner": {
        "rules": [{ "pattern": "*.md", "owners": ["@team/editors"] }]
      }
    }
  }
}
```

With these rules, a 50-line change is `size/S` in `team/core` and `size/XS` in `team/docs`. The last matching pattern for a file wins. A requested team must belong to the target organization. An empty `rules` array disables assignment for that repository.

1. A matching repository entry replaces that bot’s settings. Repository names are case-insensitive.
2. Missing bot entries use the corresponding `defaults` block.
3. With no policy for the bot, the size labeler uses `SIZE_TIER_MAX` or built-in bounds. The reviewer bot reads CODEOWNERS on the PR’s target branch, then tries local `reviewers.json` if no CODEOWNERS file exists.

Save the example as `policies.json` and check it before restarting. This runs the startup validator offline and needs no credentials.

```sh
go run ./bots/pr-size-labeler check-policy policies.json
```

For a standalone process, put the following variables in the service environment.

```sh
export REPO_POLICY_FILE=/etc/repo-triage/policies.json
export ALLOWED_REPOS=team/core,team/docs
export GITHUB_TOKEN_FILE=/run/secrets/github_token
export WEBHOOK_SECRET_FILE=/run/secrets/webhook_secret
export DRY_RUN=true
./pr-size-labeler
```

The [gateway](../bots-runner/README.md) accepts `REPO_POLICY_FILE` in the bot’s `settings`. Relative paths resolve from the gateway configuration directory. The standalone process resolves them from its working directory. The file is read once at startup. Restart after editing it.

Use a UTF-8 file up to 1 MiB, version 1, four strictly increasing positive bounds and ordered path rules with at least one login or team per rule. Invalid versions, unknown settings, duplicate keys, null values and malformed rules stop startup. The credential-free tests in `go test ./shared/ghbot ./bots/pr-size-labeler ./bots/reviewer-assigner` exercise separate policies in the same process.
