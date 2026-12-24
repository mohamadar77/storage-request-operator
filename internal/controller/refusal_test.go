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

package controller

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/event"

	storagev1alpha1 "github.com/mohamadar77/storage-request-operator/api/v1alpha1"
)

var _ = Describe("refusal handling", func() {
	DescribeTable("requestPredicate", func(change func(*storagev1alpha1.StorageRequest), want bool) {
		before := &storagev1alpha1.StorageRequest{ObjectMeta: metav1.ObjectMeta{Name: requestName, ResourceVersion: "1"}}
		before.Status.Conditions = []metav1.Condition{{Type: storagev1alpha1.ConditionDegraded,
			Status: metav1.ConditionTrue, Reason: storagev1alpha1.ReasonResizeRejected, Message: "denied, request 1"}}
		after := before.DeepCopy()
		change(after)
		Expect(requestPredicate().Update(event.UpdateEvent{ObjectOld: before, ObjectNew: after})).To(Equal(want))
	},
		Entry("drops a new condition message", func(sr *storagev1alpha1.StorageRequest) {
			sr.ResourceVersion = "2"
			sr.ManagedFields = []metav1.ManagedFieldsEntry{{Manager: "manager"}}
			sr.Status.Conditions[0].Message = "denied, request 2"
		}, false),
		Entry("passes a new reason", func(sr *storagev1alpha1.StorageRequest) {
			sr.ResourceVersion = "2"
			sr.Status.Conditions[0].Reason = storagev1alpha1.ReasonResizeFailed
		}, true),
		Entry("passes a recorded PVC UID", func(sr *storagev1alpha1.StorageRequest) {
			sr.ResourceVersion, sr.Status.PVCUID = "2", "uid"
		}, true),
		Entry("passes a finalizer change", func(sr *storagev1alpha1.StorageRequest) {
			sr.ResourceVersion, sr.Finalizers = "2", []string{storagev1alpha1.Finalizer}
		}, true),
		Entry("passes a deletion", func(sr *storagev1alpha1.StorageRequest) {
			sr.ResourceVersion, sr.DeletionTimestamp = "2", new(metav1.Now())
		}, true),
		Entry("passes a spec change", func(sr *storagev1alpha1.StorageRequest) {
			sr.ResourceVersion, sr.Generation = "2", 2
		}, true),
		Entry("passes a periodic resync", func(*storagev1alpha1.StorageRequest) {}, true),
	)
})
