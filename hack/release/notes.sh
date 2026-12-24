#!/usr/bin/env bash
# Print the CHANGELOG.md section of a version. Fails if it is missing or empty.
# Usage: notes.sh v1.2.3
set -euo pipefail
cd "$(dirname "$0")/../.."
notes=$(awk -v heading="## [${1#v}]" '
  /^## / { found = index($0, heading) == 1; next }
  found' CHANGELOG.md)
if [ -z "${notes//[[:space:]]/}" ]; then
  echo "CHANGELOG.md has no section \"## [${1#v}]\"" >&2
  exit 1
fi
printf '%s\n' "$notes"
