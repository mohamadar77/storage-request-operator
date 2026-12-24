#!/usr/bin/env bash
# Check that a tag may be released. Needs the full git history.
# Usage: preflight.sh v1.2.3
set -euo pipefail
cd "$(dirname "$0")/../.."
tag=$1
crd=config/crd/bases/storage.base-domain.io_storagerequests.yaml

if ! [[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "$tag is not a version such as v1.2.3 or v1.2.3-alpha.1" >&2
  exit 1
fi
if ! git merge-base --is-ancestor "$tag^{commit}" origin/main; then
  echo "$tag is not on main" >&2
  exit 1
fi
hack/release/notes.sh "$tag" > /dev/null

if ! previous=$(git describe --tags --abbrev=0 --match 'v*' "$tag^" 2> /dev/null); then
  echo "First release, so there is no older CRD to compare with"
  exit 0
fi
echo "Comparing the CRD with $previous"
old=$(mktemp)
git show "$previous:$crd" > "$old"
go run sigs.k8s.io/crdify@v0.6.0 "file://$old" "file://$PWD/$crd"
