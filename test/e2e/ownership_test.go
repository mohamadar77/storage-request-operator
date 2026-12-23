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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Claim ownership", Label("core"), func() {
	// E05
	It("leaves a same-name foreign claim alone and recovers when it goes", Label("AC-3"), func() {
		ns := newNamespace("ownership")
		ns.apply(claimManifest("data"))
		uid := ns.get("pvc/data", uidPath)

		ns.apply(storageRequestManifest("data", "1Gi", "Delete", "csi-delete"))
		ns.eventually("storagerequest/data", degradedReason, "PVCNameConflict", time.Minute)
		Expect(ns.get("storagerequest/data", readyReason)).To(Equal("PVCNameConflict"))
		Expect(ns.get("pvc/data", uidPath)).To(Equal(uid))

		ns.kubectl("delete", "pvc", "data")
		ns.apply(sleeperPodManifest("consumer", "data"))
		ns.eventuallyReady("data")
		Expect(ns.get("pvc/data", uidPath)).NotTo(Equal(uid))
	})
})
