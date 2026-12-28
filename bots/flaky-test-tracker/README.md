# Flaky test tracker

A check or workflow that fails and then passes on the same commit within seven days counts as one possible flake. The default `FLAKE_THRESHOLD` is 3. The bot maintains a tracking issue labeled `flaky-test` once that threshold is reached.

Set `CI_WORKFLOW_NAME` to the exact PR build name for `workflow_run` completions. Third-party CI can send `check_run` events. Persist `flaky-state.json` in the working directory to keep counts between runs. An Actions cache is included in the [setup ZIP](../../docs/index.html#setup/flaky-test-tracker).

When a successful rerun arrives before the preceding attempt was saved, the tracker checks [GitHub’s attempt history](https://docs.github.com/en/rest/actions/workflow-runs#get-a-workflow-run-attempt) for that run and commit. This recovers the most recent failure. Older counts still require the state file.

GitHub gives `workflow_run` jobs [read-only cache access by default](https://docs.github.com/en/actions/reference/workflows-and-actions/dependency-caching#cache-access-for-low-trust-workflow-triggers). To retain counts across builds, the live tracker job sets `cache-mode: write` and caches only `flaky-state.json`. Keep that job on reviewed default-branch code and never run PR code or restore build artifacts in it. Dry runs only restore history.

Grant Actions read and Issues write. The webhook port defaults to 8129. See [deployment](../../docs/deploying-bots.md).
