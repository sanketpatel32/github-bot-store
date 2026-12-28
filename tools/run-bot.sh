#!/usr/bin/env bash
# Composite action entry point. Configuration is data, never shell input.
set -euo pipefail
if [[ ! "$BOT" =~ ^[a-z0-9]+(-[a-z0-9]+)*$ || ! -f "$GITHUB_ACTION_PATH/bots/$BOT/main.go" ]]; then
  echo "Unknown bot. Choose a directory from the bot catalog." >&2
  exit 1
fi
if [[ -z "$GITHUB_TOKEN" || "$GITHUB_ACTIONS" != true ]]; then
  echo "Expected a GitHub Actions event and a scoped token." >&2
  exit 1
fi

config=()
while IFS= read -r line; do
  line=${line%$'\r'}
  [[ -z "$line" ]] && continue
  key=${line%%=*}
  if [[ "$line" != *=* ]]; then
    echo "Expected KEY=VALUE in env_config." >&2
    exit 1
  fi
  case "$key" in
    ALLOWED_TYPES|ALLOW_BREAKING|BOT_LOGIN|BRANCH|CHANGELOG_FILE|CI_WORKFLOW|CI_WORKFLOW_NAME|\
    CLOSE_AFTER_DAYS|DIGEST_INTERVAL_HOURS|DRY_RUN|EXCLUDE_GENERATED|EXEMPT_ASSIGNED|\
    EXEMPT_BOTS|EXEMPT_DRAFT_PRS|EXEMPT_LABELS|EXEMPT_MILESTONE|EXEMPT_PRS|EXEMPT_TITLE_PREFIXES|\
    FLAKE_THRESHOLD|GENERATED_PATTERNS|GRACE_DAYS|GRACE_HOURS|HEADER_TEXT|MAX_ITEMS_PER_RUN|\
    MERGE_METHOD|OPTIONAL_SECTIONS|PROJECT_NUMBER|PROJECT_OWNER|PROTECTED_BRANCHES|REMIND_AFTER_HOURS|\
    REPO|REPO_POLICY_FILE|REQUIRE_SCOPE|REQUIRED_SECTIONS|SIZE_TIER_MAX|SKIP_DRAFTS|SKIP_LABEL|\
    SOURCE_EXTENSIONS|STALE_DAYS|STATE_FILE|SWEEP_INTERVAL_HOURS|THRESHOLD_COMMITS)
      config+=("$line") ;;
    *) echo "Unsupported env_config key. Use bot settings only." >&2; exit 1 ;;
  esac
done <<< "$ENV_CONFIG"

tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
if [[ -n "$VERSION" ]]; then
  REPO_TRIAGE_VERSION="$VERSION" sh "$GITHUB_ACTION_PATH/install.sh" "$BOT" "$tmp"
else
  (cd "$GITHUB_ACTION_PATH" && GOWORK=off go build -o "$tmp/$BOT" "./bots/$BOT")
fi

# Keep state and local configuration in the caller's workspace, where
# actions/cache can restore them. The executable is always outside it.
cd "$GITHUB_WORKSPACE"
env "${config[@]}" "$tmp/$BOT"
