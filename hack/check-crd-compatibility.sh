#!/usr/bin/env bash

# Fails if the CRD has a breaking change that nobody has accepted.
#
# Usage: check-crd-compatibility.sh <git ref to compare with>
#
# To make a breaking change on purpose, copy the line that this script prints
# into hack/accepted-crd-changes.txt in the same pull request, and give the
# reason in a comment above it. Everything else is still refused.

set -euo pipefail
cd "$(dirname "$0")/.."

crd=config/crd/bases/storage.base-domain.io_storagerequests.yaml
accepted=hack/accepted-crd-changes.txt
old=bin/previous-crd.yaml # bin/ is ignored by Git

mkdir -p bin
git show "$1:$crd" > "$old"

if findings=$(go run sigs.k8s.io/crdify@v0.6.0 "file://$PWD/$old" "file://$PWD/$crd"); then
  echo "The CRD is compatible with $1"
  exit 0
fi

errors=$(grep -F -- ' - ERROR - ' <<< "$findings" || true)
if [ -z "$errors" ]; then
  echo "crdify failed without reporting a finding" >&2
  exit 1
fi

refused=$(grep -vxF -f <(grep '^- ' "$accepted" || true) <<< "$errors" || true)
if [ -n "$refused" ]; then
  echo "Breaking CRD changes since $1:" >&2
  echo "$refused" >&2
  echo "If they are intended, see $0" >&2
  exit 1
fi

echo "All breaking CRD changes since $1 are accepted in $accepted:"
echo "$errors"
