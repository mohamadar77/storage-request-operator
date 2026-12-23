/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// envtestKubectl returns the kubectl that ships with the envtest binaries, so
// these tests never use the developer's own kubectl.
func envtestKubectl(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join(os.Getenv("KUBEBUILDER_ASSETS"), "kubectl"))
	if err != nil {
		t.Fatalf("Could not resolve the envtest kubectl: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("Could not find the envtest kubectl: %v", err)
	}
	return path
}

// kubeconfigFor writes a kubeconfig for a new envtest user and returns its path.
func kubeconfigFor(t *testing.T, name string, groups ...string) string {
	t.Helper()
	user, err := testEnv.AddUser(envtest.User{Name: name, Groups: groups}, &rest.Config{})
	if err != nil {
		t.Fatalf("Could not add user %s: %v", name, err)
	}
	kubeconfig, err := user.KubeConfig()
	if err != nil {
		t.Fatalf("Could not build the kubeconfig of %s: %v", name, err)
	}
	return writeFile(t, "kubeconfig", string(kubeconfig), 0o600)
}

func writeFile(t *testing.T, name, content string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("Could not write %s: %v", path, err)
	}
	return path
}

// createForTest creates obj and deletes it when the test ends.
func createForTest(t *testing.T, obj client.Object) {
	t.Helper()
	if err := k8sClient.Create(context.Background(), obj); err != nil {
		t.Fatalf("Could not create %T: %v", obj, err)
	}
	t.Cleanup(func() { _ = k8sClient.Delete(context.Background(), obj) })
}

// runGuard runs the uninstall guard and returns its output and whether it
// allowed the caller to continue.
func runGuard(t *testing.T, kubectl, kubeconfig string, args ...string) (string, bool) {
	t.Helper()
	script := filepath.Join("..", "..", "hack", "check-no-storagerequests.sh")
	cmd := exec.Command("bash", append([]string{script}, args...)...)
	cmd.Env = append(os.Environ(), "KUBECTL="+kubectl, "KUBECONFIG="+kubeconfig)
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// TestUninstallGuard verifies the check behind `make uninstall` and
// `make undeploy`: it allows them only when it is certain that no storage would
// be deleted, and refuses when it cannot tell.
func TestUninstallGuard(t *testing.T) {
	kubectl := envtestKubectl(t)
	admin := kubeconfigFor(t, "guard-admin", "system:masters")

	newNamespace := func() string {
		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "guard-"}}
		createForTest(t, ns)
		return ns.Name
	}
	withRequest, withClaim, empty := newNamespace(), newNamespace(), newNamespace()

	sr := baseRequest("guarded")
	sr.Namespace = withRequest
	createForTest(t, sr)

	// What onDelete: Retain leaves behind: a claim without a request.
	createForTest(t, &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: "retained", Namespace: withClaim},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")},
			},
		},
	})

	// A user who may see the CRD but not list requests must be refused, not
	// told that there are none.
	const limited = "guard-limited"
	role := &rbacv1.ClusterRole{
		ObjectMeta: metav1.ObjectMeta{GenerateName: limited + "-"},
		Rules: []rbacv1.PolicyRule{{
			APIGroups: []string{"apiextensions.k8s.io"},
			Resources: []string{"customresourcedefinitions"},
			Verbs:     []string{"get"},
		}},
	}
	createForTest(t, role)
	createForTest(t, &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{GenerateName: limited + "-"},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: role.Name},
		Subjects:   []rbacv1.Subject{{APIGroup: rbacv1.GroupName, Kind: rbacv1.UserKind, Name: limited}},
	})
	limitedUser := kubeconfigFor(t, limited)

	unreachable := writeFile(t, "kubeconfig", `apiVersion: v1
kind: Config
clusters: [{name: none, cluster: {server: "https://127.0.0.1:1"}}]
users: [{name: none, user: {}}]
contexts: [{name: none, context: {cluster: none, user: none}}]
current-context: none
`, 0o600)
	// A server without the CRD: `kubectl get crd --ignore-not-found` prints
	// nothing and succeeds, and listing requests fails. One claim is left.
	noCRD := writeFile(t, "kubectl", `#!/bin/sh
case "$1 $2" in
  "get crd") ;;
  "get persistentvolumeclaims") echo operator/retained ;;
  *) echo "error: the server doesn't have a resource type $2" >&2; exit 1 ;;
esac
`, 0o700)

	tests := []struct {
		name       string
		kubectl    string
		kubeconfig string
		args       []string
		allowed    bool
		output     string
	}{
		{name: "request anywhere in the cluster", kubeconfig: admin, output: withRequest + "/guarded"},
		{name: "request in the checked namespace", kubeconfig: admin, args: []string{"-n", withRequest},
			output: withRequest + "/guarded"},
		{name: "retained claim in the checked namespace", kubeconfig: admin, args: []string{"-n", withClaim},
			output: withClaim + "/retained"},
		{name: "nothing in the checked namespace", kubeconfig: admin, args: []string{"-n", empty}, allowed: true},
		{name: "CRD not installed", kubectl: noCRD, kubeconfig: admin, allowed: true},
		{name: "CRD not installed but a claim is left", kubectl: noCRD, kubeconfig: admin,
			args: []string{"-n", "operator"}, output: "operator/retained"},
		{name: "cluster unreachable", kubeconfig: unreachable, output: "could not check"},
		{name: "not allowed to list requests", kubeconfig: limitedUser, output: "could not list StorageRequests"},
		{name: "not allowed to list claims", kubeconfig: limitedUser, args: []string{"-n", empty},
			output: "could not list PersistentVolumeClaims"},
		{name: "empty namespace argument", kubeconfig: admin, args: []string{"-n", ""}, output: "needs a namespace"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.kubectl == "" {
				tt.kubectl = kubectl
			}
			out, allowed := runGuard(t, tt.kubectl, tt.kubeconfig, tt.args...)
			if allowed != tt.allowed {
				t.Fatalf("Guard allowed = %v, want %v; output:\n%s", allowed, tt.allowed, out)
			}
			if !strings.Contains(out, tt.output) {
				t.Errorf("Guard output does not contain %q:\n%s", tt.output, out)
			}
		})
	}
}

// TestMakeTargetsHonorGuard runs the real `make uninstall` and `make undeploy`
// recipes with stand-ins for kubectl and kustomize, and verifies that nothing is
// deleted after a refusal, however make is called.
func TestMakeTargetsHonorGuard(t *testing.T) {
	kustomize := writeFile(t, "kustomize", "#!/bin/sh\necho 'kind: Stub'\n", 0o700)
	kubectl := writeFile(t, "kubectl", `#!/bin/sh
case "$1 $2" in
  "get crd") echo crd ;;
  "get persistentvolumeclaims") printf '%s' "$STUB_CLAIMS" ;;
  "get storagerequests.storage.base-domain.io") printf '%s' "$STUB_REQUESTS" ;;
  "delete "*) cat > "$STUB_DELETED" ;;
  *) echo "unexpected call: $*" >&2; exit 1 ;;
esac
`, 0o700)

	const uninstall, undeploy, forced = "uninstall", "undeploy", "force=true"
	const request, claim = "STUB_REQUESTS=ns/db", "STUB_CLAIMS=ns/db"
	tests := []struct {
		name    string
		args    []string
		env     []string
		deleted bool
	}{
		{name: "uninstall without requests", args: []string{uninstall}, deleted: true},
		{name: "uninstall with a request", args: []string{uninstall}, env: []string{request}},
		{name: "uninstall ignoring errors", args: []string{"-i", uninstall}, env: []string{request}},
		{name: "uninstall with force in the environment", args: []string{uninstall}, env: []string{request, forced}},
		{name: "uninstall with force and make -e", args: []string{"-e", uninstall}, env: []string{request, forced}},
		{name: "uninstall forced", args: []string{uninstall, forced}, env: []string{request}, deleted: true},
		{name: "undeploy of an empty namespace", args: []string{undeploy}, deleted: true},
		{name: "undeploy with a request", args: []string{undeploy}, env: []string{request}},
		{name: "undeploy with a retained claim", args: []string{undeploy}, env: []string{claim}},
		{name: "undeploy ignoring errors", args: []string{"-i", undeploy}, env: []string{claim}},
		{name: "undeploy cannot be forced", args: []string{undeploy, forced}, env: []string{claim}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deleted := filepath.Join(t.TempDir(), "deleted")
			// -o skips the prerequisites, which would build or download tools.
			args := append([]string{"-C", filepath.Join("..", ".."), "-o", "manifests", "-o", "kustomize",
				"KUBECTL=" + kubectl, "KUSTOMIZE=" + kustomize}, tt.args...)
			cmd := exec.Command("make", args...)
			// Do not inherit the flags of the `make test` that runs this test.
			cmd.Env = append(os.Environ(), "MAKEFLAGS=", "MFLAGS=", "MAKELEVEL=", "KUBECONFIG="+os.DevNull,
				"STUB_DELETED="+deleted)
			cmd.Env = append(cmd.Env, tt.env...)
			out, _ := cmd.CombinedOutput()

			_, err := os.Stat(deleted)
			if got := err == nil; got != tt.deleted {
				t.Fatalf("Deleted = %v, want %v; output:\n%s", got, tt.deleted, out)
			}
			if refused := strings.Contains(string(out), "Refusing to continue"); refused == tt.deleted {
				t.Errorf("Refused = %v, want %v; output:\n%s", refused, !tt.deleted, out)
			}
		})
	}
}

// TestUndeployKeepsCRD verifies that the manifests `make undeploy` deletes are
// exactly the deployed ones without the CRD, since deleting the CRD deletes
// every request.
func TestUndeployKeepsCRD(t *testing.T) {
	kubectl := envtestKubectl(t)
	build := func(overlay string) []string {
		cmd := exec.Command(kubectl, "kustomize", filepath.Join("..", "..", "config", overlay))
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("Could not build config/%s: %v", overlay, err)
		}
		return strings.Split(strings.TrimSpace(string(out)), "\n---\n")
	}

	const crdKind = "\nkind: CustomResourceDefinition\n"
	var want []string
	crds := 0
	for _, doc := range build("default") {
		if strings.Contains(doc, crdKind) {
			crds++
			continue
		}
		want = append(want, doc)
	}
	if crds == 0 {
		t.Fatal("config/default contains no CRD, so this test proves nothing")
	}
	got := build("undeploy")
	if strings.Join(got, "\n---\n") != strings.Join(want, "\n---\n") {
		t.Errorf("config/undeploy has %d objects, want the %d non-CRD objects of config/default", len(got), len(want))
	}
}
