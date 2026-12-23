#!/usr/bin/env bash
# Feasibility probe 2: failures while work is really in flight, and the
# scenarios of the specs that no plan step covers.
. hack/e2e/lib.sh "$1"
kubectl apply -f config/policy/pvc-markers.yaml
NODE=$C-control-plane
st()   { k get storagerequest $1 -o jsonpath='{range .status.conditions[*]}{.type}={.status}/{.reason} {end}'; }
has()  { [[ "$(st $1)" == *"$2"* ]]; }
wait_has() { for _ in $(seq 60); do has $1 "$2" && return 0; sleep 1; done; st $1; return 1; }
uid()  { k get pvc $1 -o jsonpath='{.metadata.uid}'; }
feed() { for i in $(seq $1 $2); do sr k$i 1Gi csi-delete Delete >/dev/null 2>&1 || { sleep 1; i=$i; until sr k$i 1Gi csi-delete Delete >/dev/null 2>&1; do sleep 1; done; }; done; }
audit(){ docker cp $NODE:/var/log/kubernetes/audit.log audit/$1.log >/dev/null; check "audit rules hold after $1" go run ./test/e2e/auditcheck audit/$1.log; cat "$O"; }
mkdir -p audit

echo "== E12 sample"
k apply -k config/samples >/dev/null; pod app-data; check "sample Ready" ready app-data

echo "== E04 immutable fields"
sr m 1Gi csi-delete Delete; pod m; ready m >/dev/null; u=$(uid m)
sr m 1Gi csi-retain Delete; sleep 3; echo "class: $(st m)"
sr m 1Gi csi-delete Delete Block; sleep 3; echo "mode: $(st m)"
sr m 1Gi csi-delete Delete Filesystem ReadWriteOncePod; sleep 3; echo "access: $(st m)"
check "same claim kept" until_eq "$u" uid m
sr m 1Gi csi-delete Delete; check "Ready when reverted" ready m

echo "== E05 foreign claim"
victim x; u=$(uid x); sr x 1Gi csi-delete Delete; sleep 5; echo "foreign: $(st x)"
check "foreign claim untouched" until_eq "$u" uid x
k delete pvc x; pod x; check "recovers once it is gone" ready x

echo "== E06 claim deleted, then replaced"
k delete pod use-x --wait; k delete pvc x --wait; sleep 5; echo "missing: $(st x)"
deny "claim not recreated" k get pvc x
victim x; sleep 40; echo "replaced: $(st x)"
k delete pvc x; k delete storagerequest x --timeout=60s

echo "== E07 no default class, then one"
kubectl annotate sc standard storageclass.kubernetes.io/is-default-class-
sed 's/name: app-data/name: nodef/; s/20Gi/1Gi/' config/samples/storage_v1alpha1_storagerequest.yaml | k apply -f -; sleep 5
echo "no default: $(st nodef) class=[$(k get pvc nodef -o jsonpath='{.spec.storageClassName}')]"
kubectl annotate sc csi-delete storageclass.kubernetes.io/is-default-class=true
check "class assigned later" until_eq csi-delete k get pvc nodef -o jsonpath='{.spec.storageClassName}'
pod nodef; check "Ready with the late class" ready nodef

echo "== E25 metrics refused without permission"
k create sa nobody; T=$(k create token nobody)
kubectl -n $OPNS port-forward svc/$OPD-metrics-service 18443:8443 >/dev/null 2>&1 & PF=$!; sleep 4
code() { curl -sk -o /dev/null -w '%{http_code}' ${1:+-H "Authorization: Bearer $1"} https://localhost:18443/metrics; }
check "no token: 401" until_eq 401 code; check "no permission: 403" until_eq 403 code "$T"
kubectl create clusterrolebinding m --clusterrole=storage-request-operator-metrics-reader --serviceaccount=$NS:nobody
check "with permission: 200" until_eq 200 code "$T"; kill $PF

echo "== E29 permissions"
SA=system:serviceaccount:$OPNS:$OPD
for n in $NS $OPNS; do echo "PERMS $n"; kubectl auth can-i --list --as=$SA --as-group=system:serviceaccounts -n $n | grep -v '\[/'; done

echo "== E27 remove the operator, keep CRD and requests, reinstall"
kubectl -n $OPNS delete deploy $OPD --wait; size m 2Gi; sr late 1Gi csi-delete Delete
make -s deploy IMG="$IMG" >/dev/null 2>&1; pod late
check "existing request resumes" until_eq 2Gi cap m; check "new request served" ready late
mark scenarios

echo "== E21 kill -9 during a burst"
docker exec $NODE sh -c 'command -v pkill' ; feed 1 60 & F=$!
for _ in 1 2; do sleep 2; docker exec $NODE pkill -9 -x manager && echo "killed manager with $(burst) claims made"; done
wait $F; check "all 60 claims exist" until_eq 60 burst
echo "restarts: $(kubectl -n $OPNS get pod -l control-plane=controller-manager -o jsonpath='{.items[*].status.containerStatuses[*].restartCount}')"
audit manager-kill; mark manager-kill

for s in TERM KILL; do echo "== E23 API server $s during a burst"
  n=$([ $s = TERM ] && echo 61 || echo 121); before=$(docker exec $NODE pgrep -x kube-apiserver); feed $n $((n+59)) & F=$!
  sleep 2; echo "claims before: $(burst)"; docker exec $NODE pkill -$s -x kube-apiserver; wait $F
  check "API server returns" until_eq ok kubectl get --raw /readyz
  check "API server really restarted" test "$before" != "$(docker exec $NODE pgrep -x kube-apiserver)"
  check "all claims exist" until_eq $((n+59)) burst; audit api-$s; mark api-$s
done
kubectl -n $OPNS logs deploy/$OPD --tail=200 > audit/operator.log
exit $FAILED
