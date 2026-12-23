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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Marker policy", Label("install"), func() {
	// Design item D-1.
	It("lets only status writers change the operator's markers", func() {
		const annotation = "storage.base-domain.io/request-uid"
		ns := newNamespace("policy")
		// The tenant may patch claims, but may not delete them.
		ns.kubectl("create", "role", "tenant", "--verb=get,patch,update",
			"--resource=persistentvolumeclaims,persistentvolumeclaims/status")
		ns.kubectl("create", "rolebinding", "tenant", "--role=tenant", "--user=tenant")

		ns.apply(claimManifest("victim"))
		ns.apply(storageRequestManifest("victim", "1Gi", "Delete", "csi-delete"))
		ns.eventually("storagerequest/victim", degradedReason, "PVCNameConflict", time.Minute)
		forged := fmt.Sprintf(`{"metadata":{"annotations":{%q:%q}}}`, annotation,
			ns.get("storagerequest/victim", uidPath))

		for _, extra := range [][]string{nil, {"--subresource=status"}} {
			out, err := ns.try(append([]string{"--as=tenant", "patch", "pvc", "victim",
				"--type=merge", "-p", forged}, extra...)...)
			Expect(err).To(HaveOccurred(), "the tenant forged the marker")
			Expect(out).To(ContainSubstring("pvc-markers"), "refused for another reason")
		}

		By("allowing unrelated edits, and repairs by an administrator")
		ns.kubectl("--as=tenant", "annotate", "pvc", "victim", "note=hello")
		ns.kubectl("annotate", "pvc", "victim", annotation+"=repaired")
	})
})
