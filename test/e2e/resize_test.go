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

var _ = Describe("Failed expansion", Label("storage"), func() {
	// E14. The driver refuses volumes above 3Gi, see cluster/csi/plugin.yaml.
	It("recovers with a lower target that is above the actual capacity", Label("AC-7"), func() {
		ns := newNamespace("resize")
		ns.apply(storageRequestManifest("data", "2Gi", "Delete", "csi-delete"))
		ns.apply(sleeperPodManifest("consumer", "data"))
		ns.eventuallyReady("data")

		ns.resize("data", "5Gi")
		ns.eventually("storagerequest/data", degradedReason, "ResizeFailed", 2*time.Minute)
		Expect(ns.get("storagerequest/data", readyStatus)).To(Equal("False"))
		Expect(ns.get("pvc/data", claimCapacity)).To(Equal("2Gi"))

		ns.resize("data", "3Gi")
		ns.eventually("pvc/data", claimCapacity, "3Gi", 3*time.Minute)
		ns.eventuallyReady("data")
	})
})
