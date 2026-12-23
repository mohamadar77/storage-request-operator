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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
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

// runGuard runs the uninstall guard and returns its output and whether it
// allowed the uninstall to continue.
func runGuard(t *testing.T, kubectl, kubeconfig string, args ...string) (string, bool) {
	t.Helper()
	script := filepath.Join("..", "..", "hack", "check-no-storagerequests.sh")
	cmd := exec.Command("bash", append([]string{script}, args...)...)
	cmd.Env = append(os.Environ(), "KUBECTL="+kubectl, "KUBECONFIG="+kubeconfig)
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// TestUninstallGuard verifies the check behind `make uninstall` and
// `make undeploy`: it allows them only when it is certain that no request would
// be deleted, and refuses when it cannot tell.
func TestUninstallGuard(t *testing.T) {
	ctx := context.Background()
	kubectl := envtestKubectl(t)
	admin := kubeconfigFor(t, "guard-admin", "system:masters")

	const usedNamespace, emptyNamespace = "guard-used", "guard-empty"
	for _, name := range []string{usedNamespace, emptyNamespace} {
		if err := k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}); err != nil {
			t.Fatalf("Could not create namespace %s: %v", name, err)
		}
	}
	sr := baseRequest("guarded")
	sr.Namespace = usedNamespace
	if err := k8sClient.Create(ctx, sr); err != nil {
		t.Fatalf("Could not create the StorageRequest: %v", err)
	}
	t.Cleanup(func() { _ = k8sClient.Delete(ctx, sr) })

	// A user who may see the CRD but not list requests must be refused, not
	// told that there are none.
	const limited = "guard-limited"
	role := &rbacv1.ClusterRole{
		ObjectMeta: metav1.ObjectMeta{Name: limited},
		Rules: []rbacv1.PolicyRule{{
			APIGroups: []string{"apiextensions.k8s.io"},
			Resources: []string{"customresourcedefinitions"},
			Verbs:     []string{"get"},
		}},
	}
	binding := &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: limited},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: limited},
		Subjects:   []rbacv1.Subject{{APIGroup: rbacv1.GroupName, Kind: rbacv1.UserKind, Name: limited}},
	}
	if err := k8sClient.Create(ctx, role); err != nil {
		t.Fatalf("Could not create the ClusterRole: %v", err)
	}
	if err := k8sClient.Create(ctx, binding); err != nil {
		t.Fatalf("Could not create the ClusterRoleBinding: %v", err)
	}

	unreachable := writeFile(t, "kubeconfig", `apiVersion: v1
kind: Config
clusters: [{name: none, cluster: {server: "https://127.0.0.1:1"}}]
users: [{name: none, user: {}}]
contexts: [{name: none, context: {cluster: none, user: none}}]
current-context: none
`, 0o600)
	// Prints nothing and succeeds, as `kubectl get crd --ignore-not-found` does
	// when the CRD is not installed.
	noCRD := writeFile(t, "kubectl", "#!/bin/sh\nexit 0\n", 0o700)

	tests := []struct {
		name       string
		kubectl    string
		kubeconfig string
		args       []string
		allowed    bool
		output     string
	}{
		{name: "request in another namespace", kubeconfig: admin, output: usedNamespace + "/guarded"},
		{name: "request in the checked namespace", kubeconfig: admin, args: []string{"-n", usedNamespace},
			output: usedNamespace + "/guarded"},
		{name: "no request in the checked namespace", kubeconfig: admin, args: []string{"-n", emptyNamespace},
			allowed: true},
		{name: "CRD not installed", kubectl: noCRD, kubeconfig: admin, allowed: true},
		{name: "cluster unreachable", kubeconfig: unreachable, output: "could not check"},
		{name: "not allowed to list requests", kubeconfig: kubeconfigFor(t, limited), output: "could not list"},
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
