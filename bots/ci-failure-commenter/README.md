# CI failure commenter

On a failed PR build, the bot posts a link to the run and attempt. A passing rerun updates that comment. A delayed event for an older head or attempt is ignored. Successful runs do not start a new discussion.

Use the [setup ZIP](../../docs/index.html#setup/ci-failure-commenter) and set `CI_WORKFLOW_NAME` to the exact name of the PR build workflow. GitHub Actions [does not recursively trigger check events](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#check_run). The Actions integration listens for `workflow_run` completions and verifies the current attempt before looking up the PR. For forks without an association, it checks the source repository, branch and exact commit.

The webhook server listens on port 8115. For third-party CI subscribe to `check_run` and `check_suite`. For GitHub Actions add `workflow_run`. Grant Actions read, Checks read and Pull requests write. See [deployment](../../docs/deploying-bots.md).
