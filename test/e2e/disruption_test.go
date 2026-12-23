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
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// burst is how many requests a disruption spec creates at once.
const burst = 60

var _ = Describe("Crashes during a burst of requests", Serial, func() {
	var ns testNamespace

	claims := func() int {
		out, err := ns.try("get", "pvc", "-o", "name")
		if err != nil || out == "" {
			return 0
		}
		return len(strings.Split(out, "\n"))
	}
	// startBurst creates the requests in the background, retrying while the API
	// server is away. The channel closes when all exist.
	startBurst := func() <-chan struct{} {
		manifests := make([]string, burst)
		for i := range manifests {
			manifests[i] = storageRequestManifest(fmt.Sprintf("data-%d", i), "1Gi", "Delete", "csi-delete")
		}
		done := make(chan struct{})
		go func() {
			defer GinkgoRecover()
			defer close(done)
			Eventually(func() error {
				return ns.tryApply(strings.Join(manifests, "---\n"))
			}, 3*time.Minute, time.Second).Should(Succeed())
		}()
		return done
	}
	// waitForSome returns once the operator is in the middle of the burst. The
	// spec would prove nothing if the crash came before or after the work.
	waitForSome := func() {
		GinkgoHelper()
		Eventually(claims, time.Minute, 50*time.Millisecond).Should(BeNumerically(">", 0))
	}
	pid := func(process string) string {
		GinkgoHelper()
		return run("docker", "exec", kindNode(), "pgrep", "-o", "-x", process)
	}
	expectAllClaims := func() {
		GinkgoHelper()
		Eventually(claims, 3*time.Minute, time.Second).Should(Equal(burst))
	}

	BeforeEach(func() { ns = newNamespace("burst") })

	// E21. The audit-log check after the shard proves the order of the steps
	// and that no request got two claims.
	It("creates every claim once when the operator is killed", Label("disruption", "AC-2", "AC-13"), func() {
		done := startBurst()
		waitForSome()
		run("docker", "exec", kindNode(), "pkill", "-9", "-x", "manager")
		Expect(claims()).To(BeNumerically("<", burst), "the operator was killed too late")

		Eventually(done, 3*time.Minute).Should(BeClosed())
		expectAllClaims()
		waitForOperator()
	})

	// E23. TERM lets the API server finish writing its audit log.
	It("creates every claim once when the API server restarts", Label("nightly", "AC-13"), func() {
		before := pid("kube-apiserver")
		done := startBurst()
		waitForSome()
		run("docker", "exec", kindNode(), "pkill", "-TERM", "-x", "kube-apiserver")

		Eventually(done, 4*time.Minute).Should(BeClosed())
		expectAllClaims()
		Expect(pid("kube-apiserver")).NotTo(Equal(before), "the API server did not restart")
		waitForOperator()
	})
})
