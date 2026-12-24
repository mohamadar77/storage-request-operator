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
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mohamadar77/storage-request-operator/test/utils"
)

// managerImage is the image under test. E2E_IMAGE names one that already exists
// in Docker; without it the suite builds this one.
var managerImage = "example.com/storage-request-operator:v0.0.1"

// TestE2E runs the suite against the cluster that `make test-e2e` creates.
func TestE2E(t *testing.T) {
	RegisterFailHandler(Fail)
	SetDefaultEventuallyTimeout(2 * time.Minute)
	SetDefaultEventuallyPollingInterval(time.Second)
	RunSpecs(t, "e2e suite")
}

// The operator is deployed once for all specs, so that any shard can run alone.
var _ = BeforeSuite(func() {
	// A personal kubectl configuration must not change what the specs do.
	Expect(os.Setenv("KUBECTL_KUBERC", "false")).To(Succeed())

	if image := os.Getenv("E2E_IMAGE"); image != "" {
		managerImage = image
	} else {
		By("building the manager image")
		run("make", "docker-build", "IMG="+managerImage)
	}
	By("loading the manager image on Kind")
	Expect(utils.LoadImageToKindClusterWithName(managerImage)).To(Succeed())

	By("deploying into a namespace that enforces the restricted Pod Security level")
	run("kubectl", "create", "ns", namespace)
	run("kubectl", "label", "ns", namespace, "pod-security.kubernetes.io/enforce=restricted")
	run("make", "install")
	run("make", "deploy", "IMG="+managerImage)
	waitForOperator()
})

var _ = AfterSuite(func() {
	// Run every step even if one fails, then report all failures.
	var errs []error
	for _, step := range []string{
		"make undeploy ignore-not-found=true",
		"kubectl get crd " + storageRequestCRD, // undeploy must keep it
		"make uninstall ignore-not-found=true",
	} {
		args := strings.Fields(step)
		if _, err := utils.Run(exec.Command(args[0], args[1:]...)); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", step, err))
		}
	}
	Expect(errors.Join(errs...)).NotTo(HaveOccurred())
})
