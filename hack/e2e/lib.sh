#!/usr/bin/env bash
# Shared by the probes. Source it with the Kind node image as $1; the manager
# image $IMG must exist in docker. Sets up the cluster, driver, and operator.
set -uo pipefail
NODE_IMAGE=$1; IMG=${IMG:-example.com/storage-request-operator:spike}
C=probe; NS=probe; OPNS=storage-request-operator-system; OPD=storage-request-operator-controller-manager
FAILED=0; T0=$SECONDS; O=$(mktemp)
ok()   { echo "PASS [$((SECONDS-T0))s] $*"; }
bad()  { echo "FAIL [$((SECONDS-T0))s] $*"; FAILED=1; }
check(){ local d=$1; shift; if "$@" >"$O" 2>&1; then ok "$d"; else bad "$d: $(tail -3 "$O")"; fi; }
deny() { local d=$1; shift; if "$@" >"$O" 2>&1; then bad "$d: was allowed"; else ok "$d: $(tail -1 "$O" | cut -c1-260)"; fi; }
mark() { echo "TIME $1 $((SECONDS-T0))s"; }
k()    { kubectl -n $NS "$@"; }
sr() { # name size class policy [mode] [access]
k apply -f - <<Y
apiVersion: storage.base-domain.io/v1alpha1
kind: StorageRequest
metadata: {name: $1}
spec:
  storage: {size: $2, storageClassName: $3, volumeMode: ${5:-Filesystem}, accessModes: [${6:-ReadWriteOnce}]}
  lifecycle: {onDelete: $4}
Y
}
pod() { # claim [mode]
local v='volumeMounts: [{name: d, mountPath: /data}]'; [ "${2:-}" = Block ] && v='volumeDevices: [{name: d, devicePath: /dev/xvda}]'
k apply -f - <<Y
apiVersion: v1
kind: Pod
metadata: {name: use-$1}
spec:
  terminationGracePeriodSeconds: 0
  containers:
  - {name: c, image: "busybox:1.36", command: [sleep, "3600"], $v}
  volumes: [{name: d, persistentVolumeClaim: {claimName: $1}}]
Y
}
victim() { k apply -f - <<Y
apiVersion: v1
kind: PersistentVolumeClaim
metadata: {name: $1}
spec: {accessModes: [ReadWriteOnce], storageClassName: csi-delete, resources: {requests: {storage: 1Gi}}}
Y
}
ready() { k wait storagerequest/$1 --for=condition=Ready --timeout=120s; }
size()  { k patch storagerequest $1 --type merge -p "{\"spec\":{\"storage\":{\"size\":\"$2\"}}}"; }
cap()   { k get pvc $1 -o jsonpath='{.status.capacity.storage}'; }
burst() { k get pvc -o name | grep -cE '/k[0-9]+$'; }
until_eq() { local want=$1; shift; for _ in $(seq 90); do [ "$("$@" 2>/dev/null)" = "$want" ] && return 0; sleep 1; done; echo "want $want, got $("$@" 2>&1)"; return 1; }
forge() { local u; u=$(k get storagerequest $1 -o jsonpath='{.metadata.uid}'); shift
  k --as=tenant patch pvc "$@" --type merge -p "{\"metadata\":{\"annotations\":{\"storage.base-domain.io/request-uid\":\"$u\"}}}"; }

kind create cluster --name $C --image "$NODE_IMAGE" --config test/e2e/cluster/kind.yaml --wait 120s || exit 1
trap 'kind delete cluster --name $C' EXIT
mark cluster
kind load docker-image "$IMG" --name $C || exit 1; mark image-loaded
kubectl apply -k test/e2e/cluster/csi || exit 1
make -s deploy IMG="$IMG" >"$O" 2>&1 || { cat "$O"; exit 1; }
check "CSI driver ready" kubectl rollout status statefulset/csi-hostpathplugin --timeout=180s
check "operator ready" kubectl -n $OPNS rollout status deploy/$OPD --timeout=120s
mark setup-done
kubectl create ns $NS
