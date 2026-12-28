#!/bin/sh
# Build all binaries or fail. Measure one idle webhook server in isolation.
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
pid=
cleanup() {
  if [ -n "$pid" ]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf -- "$tmp"
}
trap cleanup EXIT
go version
CGO_ENABLED=0 go build -ldflags="-s -w" -o "$tmp/" ./bots/...
for bot in bots/*/; do
  name=$(basename "$bot")
  test -x "$tmp/$name"
  printf '%s %d\n' "$name" "$(wc -c < "$tmp/$name")"
done > "$tmp/sizes"
awk '{printf "%s %.2f MiB\n",$1,$2/1048576; total+=$2}
     END {printf "Mean %.2f MiB across %d executables\n",total/NR/1048576,NR}' "$tmp/sizes"
env -i GITHUB_TOKEN=fixture WEBHOOK_SECRET=fixture DRY_RUN=true BIND_ADDR=127.0.0.1 \
  GITHUB_API_URL=http://127.0.0.1:1 PORT="${BENCH_PORT:-18999}" "$tmp/pr-size-labeler" >"$tmp/log" 2>&1 &
pid=$!
sleep 1
if ! kill -0 "$pid" 2>/dev/null; then
  cat "$tmp/log" >&2
  pid=
  exit 1
fi
if [ -r "/proc/$pid/status" ]; then
  awk '/^VmRSS:/ {printf "pr-size-labeler idle RSS %.2f MiB\n",$2/1024}' "/proc/$pid/status"
else
  echo "Idle RSS requires Linux /proc."
fi
