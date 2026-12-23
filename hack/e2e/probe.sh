#!/usr/bin/env bash
# Feasibility probe 1: marker policy, storage, deletion, audit rules.
. hack/e2e/lib.sh "$1"

echo "== D-1 without the policy, then with it"
k create role tenant --verb=get,patch,update --resource=persistentvolumeclaims,persistentvolumeclaims/status
k create rolebinding tenant --role=tenant --user=tenant
victim v1; sr v1 1Gi csi-delete Delete; sleep 3
check "tenant can forge the marker today" forge v1 v1
k delete storagerequest v1 --timeout=60s
if k get pvc v1 >/dev/null 2>&1; then bad "D-1 did not reproduce"; else ok "D-1 reproduced: victim claim deleted"; fi
check "policy accepted" kubectl apply -f config/policy/pvc-markers.yaml
sleep 5; echo "policy type check: $(kubectl get validatingadmissionpolicy pvc-markers -o jsonpath='{.status}')"
victim v2; sr v2 1Gi csi-delete Delete; sleep 3
deny "tenant forge via patch" forge v2 v2
deny "tenant forge via /status" forge v2 v2 --subresource=status
check "tenant may still edit other metadata" k --as=tenant annotate pvc v2 note=hi
check "admin may repair markers" k annotate pvc v2 storage.base-domain.io/request-uid=x
k annotate pvc v2 storage.base-domain.io/request-uid-
# The policy stays on, so everything below also proves the operator works with it.

echo "== provision, expand, fail, recover"
sr a 1Gi csi-delete Delete; pod a; check "a Ready at 1Gi" ready a
size a 2Gi; check "expansion reaches 2Gi" until_eq 2Gi cap a; check "Ready after expansion" ready a
size a 5Gi; sleep 25
echo "sr: $(k get storagerequest a -o jsonpath='{.status}')"
echo "pvc: $(k get pvc a -o jsonpath='{.status}')"
size a 3Gi; check "recovery reaches 3Gi" until_eq 3Gi cap a; check "Ready after recovery" ready a
mark expansion

echo "== other classes and modes"
sr f 1Gi csi-fixed Delete; pod f; check "fixed Ready" ready f; size f 2Gi; sleep 5
echo "fixed: $(k get storagerequest f -o jsonpath='{.status.conditions}')"; check "fixed stays 1Gi" until_eq 1Gi cap f
sr b 1Gi csi-delete Delete Block; pod b Block; check "Block Ready" ready b
k wait pod/use-b --for=condition=Ready --timeout=60s; check "Block device present" k exec use-b -- test -b /dev/xvda
sr p 1Gi csi-delete Delete Filesystem ReadWriteOncePod; pod p; check "RWOP Ready" ready p
sr g 1Gi csi-delete Delete; sleep 3; size g 2Gi; sleep 3
echo "pre-bind growth: $(k get pvc g -o jsonpath='{.spec.resources.requests.storage}') $(k get storagerequest g -o jsonpath='{.status.conditions[*].reason}')"
pod g; check "growth before binding ends at 2Gi" until_eq 2Gi cap g; check "g Ready" ready g

echo "== reclaim policy x deletion policy"
for c in delete retain; do for d in Delete Retain; do n=r-$c-$(echo $d | tr A-Z a-z)
  sr $n 1Gi csi-$c $d; pod $n; ready $n >/dev/null; pv=$(k get pvc $n -o jsonpath='{.spec.volumeName}')
  k delete pod use-$n --wait >/dev/null; k delete storagerequest $n --timeout=90s >/dev/null; sleep 8
  echo "MATRIX class=$c onDelete=$d -> pvc=$(k get pvc $n -o jsonpath='{.status.phase}' 2>/dev/null || echo gone) pv=$(kubectl get pv "$pv" -o jsonpath='{.status.phase}' 2>/dev/null || echo gone)"
done; done
mark matrix

echo "== operator killed during a burst"
for i in $(seq 20); do sr k$i 1Gi csi-delete Delete >/dev/null
  [ $((i%4)) = 0 ] && kubectl -n $OPNS delete pod -l control-plane=controller-manager --grace-period=0 --force --wait=false >/dev/null 2>&1; done
check "all 20 burst claims exist" until_eq 20 burst
echo "== API server killed mid-work"
for i in $(seq 21 25); do sr k$i 1Gi csi-delete Delete >/dev/null; done
docker exec $C-control-plane pkill -9 kube-apiserver; sleep 5
check "API server returns" until_eq ok kubectl get --raw /readyz
check "all 25 claims exist" until_eq 25 burst
check "operator recovers" kubectl -n $OPNS rollout status deploy/$OPD --timeout=120s
k delete storagerequest a --wait=false; sleep 5
echo "delete waits: $(k get storagerequest a -o jsonpath='{.metadata.finalizers} Ready={.status.conditions[?(@.type=="Ready")].status}') pvc=$(k get pvc a -o jsonpath='{.metadata.deletionTimestamp}')"
k delete pod use-a --wait; check "delete finishes once the pod is gone" k wait --for=delete storagerequest/a --timeout=90s
mark disruption

echo "== audit log"
mkdir -p audit; docker cp $C-control-plane:/var/log/kubernetes/audit.log audit/audit.log && ls -la audit
check "audit rules hold" go run ./test/e2e/auditcheck audit/audit.log; cat "$O"
echo "== positive control: break R5 with the operator's own token"
kubectl config view --minify --raw -o jsonpath='{.clusters[0].cluster.certificate-authority-data}' | base64 -d > ca.crt
SERVER=$(kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}')
TOKEN=$(kubectl -n $OPNS create token $OPD)
KUBECONFIG=/dev/null kubectl --server "$SERVER" --certificate-authority ca.crt --token "$TOKEN" -n $NS delete pvc k1 --wait=false
sleep 2; docker cp $C-control-plane:/var/log/kubernetes/audit.log audit/after.log
go run ./test/e2e/auditcheck audit/after.log >"$O" 2>&1
if grep -q '^R5' "$O"; then ok "checker catches it: $(grep -m1 '^R5' "$O")"; else bad "checker missed it: $(cat "$O")"; fi
mark total
kubectl -n $OPNS logs deploy/$OPD --tail=50 > audit/operator.log
exit $FAILED
