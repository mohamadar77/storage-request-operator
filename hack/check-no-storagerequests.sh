#!/usr/bin/env bash

# Exits 0 only when it is certain that no StorageRequest exists. It protects
# "make uninstall" and "make undeploy", which could otherwise delete data:
# removing the CRD deletes every request, and the operator then deletes the
# PersistentVolumeClaims of those set to onDelete: Delete.
#
# It fails closed: if the cluster cannot be reached or the caller may not list
# requests, it refuses rather than assuming there are none.
#
# Usage: check-no-storagerequests.sh [-n <namespace>]
#   -n  check one namespace only (default: all namespaces)

set -euo pipefail

readonly crd=storagerequests.storage.base-domain.io
readonly max_listed=10
kubectl=${KUBECTL:-kubectl}

refuse() {
  echo "Refusing to continue: $1" >&2
  exit 1
}

scope=(--all-namespaces)
where="in the cluster"
if [ "${1:-}" = "-n" ]; then
  [ -n "${2:-}" ] || refuse "-n needs a namespace."
  scope=(--namespace "$2")
  where="in namespace $2"
elif [ $# -gt 0 ]; then
  refuse "unknown argument $1."
fi

if ! found=$("$kubectl" get crd "$crd" --ignore-not-found -o name --request-timeout=30s); then
  refuse "could not check whether the StorageRequest CRD is installed."
fi
[ -n "$found" ] || exit 0

if ! requests=$("$kubectl" get "$crd" "${scope[@]}" --request-timeout=30s \
  -o jsonpath='{range .items[*]}{.metadata.namespace}/{.metadata.name}{"\n"}{end}'); then
  refuse "could not list StorageRequests $where."
fi
[ -n "$requests" ] || exit 0

count=$(wc -l <<<"$requests" | tr -d ' ')
{
  echo "StorageRequests $where: $count"
  head -n "$max_listed" <<<"$requests" | sed 's/^/  /'
  if [ "$count" -gt "$max_listed" ]; then
    echo "  ... and $((count - max_listed)) more"
  fi
} >&2
refuse "this would delete them and could delete their PersistentVolumeClaims.
Delete the requests first, while the operator is running, or see
docs/operational-safety.md before using force=true."
