#!/bin/sh
# Install one published Linux bot. Set REPO_TRIAGE_VERSION to pin a tag.
set -eu

bot="${1:-}"
case "$bot" in
  ''|-*|*-|*--*|*[!a-z0-9-]*) echo "usage: $0 <bot-name> [install-dir]" >&2; exit 1 ;;
esac
dir="${2:-/usr/local/bin}"
[ -d "$dir" ] || { echo "Installation directory does not exist." >&2; exit 1; }
[ "$(uname -s)" = Linux ] || { echo "Only Linux binaries are published. Build from source on this platform." >&2; exit 1; }
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "Unsupported architecture. Build from source." >&2; exit 1 ;;
esac

tag="${REPO_TRIAGE_VERSION:-${BOT_STORE_VERSION:-latest}}"
base="https://github.com/sanketpatel32/repo-triage/releases"
case "$tag" in
  latest) base="$base/latest/download" ;;
  *[!a-zA-Z0-9._-]*) echo "Invalid release tag." >&2; exit 1 ;;
  v[0-9]*) base="$base/download/$tag" ;;
  *) echo "Expected a release tag such as v0.1.1." >&2; exit 1 ;;
esac

tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
binary="$bot-linux-$arch"
archive="$binary.tar.gz"
curl -fsSL "$base/$archive" -o "$tmp/$archive"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"
# Check just this exact release filename. A missing or duplicate checksum fails.
(
  cd "$tmp"
  awk -v name="$archive" '$2 == name && length($1) == 64 { print $1 "  " name; n++ } END { if (n != 1) exit 1 }' checksums.txt > selected.txt
  sha256sum -c selected.txt
)
# Stream only the expected regular file. No archive paths are installed.
[ "$(tar -tzf "$tmp/$archive")" = "$binary" ] || { echo "Unexpected archive layout." >&2; exit 1; }
tar -xOzf "$tmp/$archive" "$binary" > "$tmp/bot"
[ -s "$tmp/bot" ] || { echo "Missing bot executable." >&2; exit 1; }
if [ -w "$dir" ]; then
  install -m 755 -- "$tmp/bot" "$dir/$bot"
else
  sudo install -m 755 -- "$tmp/bot" "$dir/$bot"
fi
echo "Installed $dir/$bot"
