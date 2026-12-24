#!/usr/bin/env bash
# Install the release files on the current cluster and run the sample. Use only
# a disposable cluster.
# Usage: try-install.sh <directory with crds.yaml and operator.yaml>
set -euo pipefail
sample=$(dirname "$0")/../../config/samples/storage_v1alpha1_storagerequest.yaml

kubectl apply -f "$1/crds.yaml"
kubectl wait --for=condition=Established crd/storagerequests.storage.base-domain.io --timeout=60s
kubectl apply -f "$1/operator.yaml"
kubectl -n storage-request-operator-system rollout status \
  deployment/storage-request-operator-controller-manager --timeout=180s

kubectl apply -f "$sample"
# The class of the cluster may wait for a Pod before it provisions a volume.
kubectl apply -f - <<'POD'
apiVersion: v1
kind: Pod
metadata:
  name: consumer
spec:
  containers:
    - name: main
      image: busybox:1.36
      command: ["sleep", "3600"]
      volumeMounts:
        - {name: data, mountPath: /data}
  volumes:
    - name: data
      persistentVolumeClaim:
        claimName: app-data
POD
kubectl wait --for=condition=Ready storagerequest/app-data --timeout=180s
