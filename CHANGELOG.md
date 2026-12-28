# Changelog

## Unreleased

- Repo Triage links repository findings to affected issues, pull requests and workflows. The browser and local checker share the same rules. Setups start in dry-run mode.
- Priority items are exempt from stale cleanup. The scheduled workflow leaves automatic closure off. Release reminders reuse an existing issue and leave duplicates for review.
- Pull request metadata jobs run trusted source from the default branch. CI completion updates a single warning, tracks failed retries that pass, and rechecks merge eligibility against the current commit.
- The flaky test tracker retains counts across GitHub Actions runs. Existing installations should add `cache-mode: write` to the live tracker job. Dry runs only read history.
- The size labeler and reviewer assigner accept per-repository policies. The optional gateway routes signed deliveries to selected bots with separate credentials and state.
