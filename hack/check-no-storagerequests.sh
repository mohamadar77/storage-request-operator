#!/usr/bin/env bash

# Exits 0 only when it is certain that the calling Makefile target deletes no
# storage. It refuses otherwise.
#
# Usage:
#   check-no-storagerequests.sh
#       For "make uninstall", which deletes the CRD: refuses while any
#       StorageRequest exists. Deleting the CRD deletes every request, and the
#       operator then deletes the PersistentVolumeClaims of those set to
#       onDelete: Delete.
#   check-no-storagerequests.sh -n <namespace>
#       For "make undeploy", which deletes the namespace of the operator:
#       refuses while that namespace holds a StorageRequest or any
#       PersistentVolumeClaim. A claim kept by onDelete: Retain has no request
#       any more, but is deleted with its namespace all the same.
#
# It fails closed: if the cluster cannot be reached or the caller may not list
# these objects, it refuses rather than assuming there are none.

set -euo pipefail

readonly crd=storagerequests.storage.base-domain.io
readonly names='{range .items[*]}{.metadata.namespace}/{.metadata.name}{"\n"}{end}'
readonly max_listed=10
kubectl=${KUBECTL:-kubectl}

refuse() {
  echo "Refusing to continue: $1" >&2
  exit 1
}

# list_found <kind> <lines> prints how many objects were found and the first few.
list_found() {
  [ -n "$2" ] || return 0
  local count
  count=$(wc -l <<<"$2" | tr -d ' ')
  {
    echo "$1 found: $count"
    head -n "$max_listed" <<<"$2" | sed 's/^/  /'
    if [ "$count" -gt "$max_listed" ]; then
      echo "  ... and $((count - max_listed)) more"
    fi
  } >&2
}

namespace=""
scope=(--all-namespaces)
if [ "${1:-}" = "-n" ]; then
  namespace=${2:-}
  [ -n "$namespace" ] || refuse "-n needs a namespace."
  scope=(--namespace "$namespace")
elif [ $# -gt 0 ]; then
  refuse "unknown argument $1."
fi

# Checked even when the CRD is not installed, because claims can outlive it.
claims=""
if [ -n "$namespace" ]; then
  if ! claims=$("$kubectl" get persistentvolumeclaims "${scope[@]}" --request-timeout=30s -o jsonpath="$names"); then
    refuse "could not list PersistentVolumeClaims."
  fi
fi

if ! installed=$("$kubectl" get crd "$crd" --ignore-not-found -o name --request-timeout=30s); then
  refuse "could not check whether the StorageRequest CRD is installed."
fi
requests=""
if [ -n "$installed" ]; then
  if ! requests=$("$kubectl" get "$crd" "${scope[@]}" --request-timeout=30s -o jsonpath="$names"); then
    refuse "could not list StorageRequests."
  fi
fi

[ -n "$requests$claims" ] || exit 0

list_found StorageRequests "$requests"
list_found PersistentVolumeClaims "$claims"
if [ -n "$namespace" ]; then
  refuse "this would delete namespace $namespace and everything in it,
including claims kept by onDelete: Retain. Delete the requests while the operator
is running, then delete the claims once you no longer need their data.
See docs/operational-safety.md."
fi
refuse "this would delete these requests, and the PersistentVolumeClaims of those
set to onDelete: Delete. Delete the requests first, while the operator is
running, or see docs/operational-safety.md before using force=true."
