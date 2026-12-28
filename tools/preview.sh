#!/bin/sh
# Run one canned event against the same isolated API used in CI.
set -eu
cd "$(dirname "$0")/.."
exec go run ./tools/previewtest -scenario "${1:-bug-report-issue}" -bot "${2:-keyword-issue-labeler}"
