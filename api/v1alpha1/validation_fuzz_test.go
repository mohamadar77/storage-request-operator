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

package v1alpha1

import (
	"regexp"
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"
)

// longExponent matches exponents that the CRD rule refuses. ParseQuantity needs
// minutes for some of them, such as 1e2148483647, before validation even runs.
var longExponent = regexp.MustCompile(`[eE][+-]?[0-9]{3,}`)

// FuzzValidateSize checks that validation never panics or hangs, and never
// accepts a size that is zero or negative.
func FuzzValidateSize(f *testing.F) {
	for _, seed := range []string{"1Gi", "0", "-1", "1e99", "-1e-9", "500m", "9E"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if longExponent.MatchString(text) {
			t.Skip()
		}
		size, err := resource.ParseQuantity(text)
		if err != nil {
			t.Skip()
		}
		sr := StorageRequest{Spec: StorageRequestSpec{Storage: StorageSpec{Size: size}}}
		if errs := sr.ValidateStorageRequest(); len(errs) == 0 && size.Sign() <= 0 {
			t.Errorf("accepted size %q", text)
		}
	})
}
