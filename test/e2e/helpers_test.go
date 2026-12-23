//go:build e2e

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

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mohamadar77/storage-request-operator/test/utils"
)

const (
	operatorDeployment = "deployment/storage-request-operator-controller-manager"
	readyStatus        = `{.status.conditions[?(@.type=="Ready")].status}`
	readyReason        = `{.status.conditions[?(@.type=="Ready")].reason}`
	degradedReason     = `{.status.conditions[?(@.type=="Degraded")].reason}`
	claimCapacity      = "{.status.capacity.storage}"
	uidPath            = "{.metadata.uid}"
)

// run executes a command and fails the spec if the command fails.
func run(name string, args ...string) string {
	GinkgoHelper()
	out, err := utils.Run(exec.Command(name, args...))
	Expect(err).NotTo(HaveOccurred(), out)
	return strings.TrimSpace(out)
}

func waitForOperator() {
	GinkgoHelper()
	run("kubectl", "-n", namespace, "rollout", "status", operatorDeployment, "--timeout=180s")
}

// kindNode is the only node of the test cluster.
func kindNode() string { return os.Getenv("KIND_CLUSTER") + "-control-plane" }

// testNamespace is a namespace that belongs to one spec.
type testNamespace string

// newNamespace creates a namespace and deletes it after the spec, while the
// operator still runs: only the operator removes the requests' finalizers.
func newNamespace(prefix string) testNamespace {
	GinkgoHelper()
	name := fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano()%1e9)
	run("kubectl", "create", "ns", name)
	DeferCleanup(func() { run("kubectl", "delete", "ns", name, "--timeout=4m") })
	return testNamespace(name)
}

// try runs kubectl in the namespace and returns the error, for use in pollers
// and for calls that must be refused.
func (n testNamespace) try(args ...string) (string, error) {
	out, err := utils.Run(exec.Command("kubectl", append([]string{"-n", string(n)}, args...)...))
	return strings.TrimSpace(out), err
}

func (n testNamespace) kubectl(args ...string) string {
	GinkgoHelper()
	return run("kubectl", append([]string{"-n", string(n)}, args...)...)
}

func (n testNamespace) tryApply(manifest string) error {
	cmd := exec.Command("kubectl", "-n", string(n), "apply", "-f", "-")
	cmd.Stdin = strings.NewReader(manifest)
	_, err := utils.Run(cmd)
	return err
}

func (n testNamespace) apply(manifest string) {
	GinkgoHelper()
	Expect(n.tryApply(manifest)).To(Succeed())
}

func (n testNamespace) get(object, path string) string {
	GinkgoHelper()
	return n.kubectl("get", object, "-o", "jsonpath="+path)
}

// eventually waits until path of the object equals want.
func (n testNamespace) eventually(object, path, want string, timeout time.Duration) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		got, err := n.try("get", object, "-o", "jsonpath="+path)
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(got).To(Equal(want))
	}, timeout, time.Second).Should(Succeed(), "%s %s", object, path)
}

func (n testNamespace) eventuallyReady(name string) {
	GinkgoHelper()
	n.eventually("storagerequest/"+name, readyStatus, "True", 2*time.Minute)
}

func (n testNamespace) resize(name, size string) {
	GinkgoHelper()
	n.kubectl("patch", "storagerequest", name, "--type=merge",
		"-p", fmt.Sprintf(`{"spec":{"storage":{"size":%q}}}`, size))
}

// claimManifest renders a PVC that no StorageRequest made.
func claimManifest(name string) string {
	return fmt.Sprintf(`apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: %s
spec:
  accessModes: [ReadWriteOnce]
  storageClassName: csi-delete
  resources:
    requests:
      storage: 1Gi
`, name)
}

// On failure, keep what is needed to explain it. The cluster is deleted later.
var _ = ReportAfterEach(func(report SpecReport) {
	dir := os.Getenv("E2E_OUT")
	if !report.Failed() || dir == "" {
		return
	}
	prefix := filepath.Join(dir, fmt.Sprintf("failed-%d-", report.LeafNodeLocation.LineNumber))
	for file, args := range map[string][]string{
		"operator.log": {"-n", namespace, "logs", operatorDeployment, "--tail=-1"},
		"previous.log": {"-n", namespace, "logs", operatorDeployment, "--tail=-1", "--previous"},
		"events.txt":   {"get", "events", "-A", "--sort-by=.lastTimestamp"},
		"objects.yaml": {"get", "storagerequests,pvc,pv,pods", "-A", "-o", "yaml"},
	} {
		out, err := utils.Run(exec.Command("kubectl", args...))
		if err != nil {
			out += "\n" + err.Error()
		}
		if err := os.WriteFile(prefix+file, []byte(out), 0o600); err != nil {
			GinkgoWriter.Println("could not save", file, err)
		}
	}
})
