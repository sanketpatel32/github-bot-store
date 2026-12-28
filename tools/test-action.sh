#!/usr/bin/env bash
# Run the composite entry point with synthetic events and offline release
# fixtures. Never inherit an installation credential or notification webhook.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
mkdir -p "$tmp/work" "$tmp/fixtures" "$tmp/bin" "$tmp/installed"
export GITHUB_ACTION_PATH="$root" GITHUB_WORKSPACE="$tmp/work"
export GITHUB_TOKEN=fixture GITHUB_API_URL=http://127.0.0.1:1
export GITHUB_ACTIONS=true GITHUB_REPOSITORY=example/demo
export GITHUB_EVENT_PATH="$tmp/event.json" GITHUB_EVENT_NAME=check_run
export BOT=flaky-test-tracker VERSION= ENV_CONFIG='FLAKE_THRESHOLD=3'
unset GITHUB_APP_ID GITHUB_APP_INSTALLATION_ID GITHUB_APP_PRIVATE_KEY GITHUB_APP_PRIVATE_KEY_FILE NOTIFY_WEBHOOK_URL REPO_POLICY_FILE DRY_RUN
printf '%s\n' '{"action":"completed","repository":{"full_name":"example/demo"},"check_run":{"name":"build","conclusion":"failure","head_sha":"abc"}}' > "$GITHUB_EVENT_PATH"
bash "$root/tools/run-bot.sh"
grep -q 'example/demo|build|abc' "$tmp/work/flaky-state.json"
export ENV_CONFIG='GITHUB_API_URL=invalid'
if bash "$root/tools/run-bot.sh" >"$tmp/invalid-config.log" 2>&1; then echo 'unexpected setting accepted'; exit 1; fi

# A local curl fixture copies only the requested archive or checksum file.
cat > "$tmp/bin/curl" <<'CURL'
#!/bin/sh
set -eu
[ "$1" = -fsSL ] && [ "$3" = -o ] || exit 1
case "$2" in
  https://github.com/sanketpatel32/github-bot-store/releases/download/v0.1.1/*) ;;
  *) exit 1 ;;
esac
cp "$FIXTURES/${2##*/}" "$4"
CURL
chmod +x "$tmp/bin/curl"
export PATH="$tmp/bin:$PATH" FIXTURES="$tmp/fixtures"
arch=$(uname -m)
case "$arch" in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo 'No published release target for this platform.'; exit 0 ;;
esac
bin="$BOT-linux-$arch"
archive="$bin.tar.gz"
export VERSION=v0.1.1 ENV_CONFIG='DRY_RUN=true'
(
  cd "$FIXTURES"
  printf '%s\n' '#!/bin/sh' 'test "$DRY_RUN" = true && test "$PWD" = "$GITHUB_WORKSPACE"' > "$bin"
  tar czf "$archive" "$bin"
  sha256sum "$archive" > checksums.txt
)
bash "$root/tools/run-bot.sh"
reject() {
  if BOT_STORE_VERSION="$VERSION" sh "$root/install.sh" "$BOT" "$tmp/installed" >"$tmp/reject.log" 2>&1; then
    echo 'invalid release accepted'; exit 1
  fi
  test ! -f "$tmp/installed/$BOT"
}
printf 'corrupt' >> "$FIXTURES/$archive"
reject
(cd "$FIXTURES" && tar czf "$archive" "$bin" checksums.txt && sha256sum "$archive" > checksums.txt)
reject
(cd "$FIXTURES" && tar czf "$archive" "$bin" && sha256sum "$archive" "$archive" > checksums.txt)
reject
VERSION='../untrusted' reject
echo 'Verified workspace state, isolated settings and offline release installation.'
