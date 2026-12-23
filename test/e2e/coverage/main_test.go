package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/onsi/ginkgo/v2/types"
)

func spec(state types.SpecState, message string, labels ...string) types.SpecReport {
	return types.SpecReport{LeafNodeType: types.NodeTypeIt, LeafNodeText: "s", State: state,
		LeafNodeLabels: labels, Failure: types.Failure{Message: message}}
}

func TestCheck(t *testing.T) {
	const first = "AC-1"
	var most []string // AC-2 to AC-14
	for i := 2; i <= criteria; i++ {
		most = append(most, fmt.Sprintf("AC-%d", i))
	}
	base := spec(types.SpecStatePassed, "", most...)
	for name, tc := range map[string]struct {
		gaps  []string
		specs []types.SpecReport
		want  string // empty: no problem expected
	}{
		"covered":      {nil, []types.SpecReport{base, spec(types.SpecStatePassed, "", first)}, ""},
		"known gap":    {[]string{first}, []types.SpecReport{base}, ""},
		"filtered out": {[]string{first}, []types.SpecReport{base, spec(types.SpecStateSkipped, "", first)}, ""},
		"uncovered":    {nil, []types.SpecReport{base}, "AC-1 has no passing spec"},
		"stale gap":    {[]string{"AC-2", first}, []types.SpecReport{base}, "AC-2 is covered now"},
		"called Skip":  {[]string{first}, []types.SpecReport{base, spec(types.SpecStateSkipped, "why")}, "skipped"},
		"pending":      {[]string{first}, []types.SpecReport{base, spec(types.SpecStatePending, "")}, "skipped"},
		"failed":       {[]string{first}, []types.SpecReport{base, spec(types.SpecStateTimedout, "x")}, "failed"},
		"mistyped label": {[]string{first}, []types.SpecReport{base, spec(types.SpecStatePassed, "", "AC-15")},
			"unknown criterion"},
	} {
		t.Run(name, func(t *testing.T) {
			got := check(tc.gaps, []types.Report{{SpecReports: tc.specs}})
			if tc.want == "" && len(got) != 0 {
				t.Fatalf("unexpected problems: %v", got)
			}
			if tc.want != "" && (len(got) != 1 || !strings.HasPrefix(got[0], tc.want)) {
				t.Fatalf("want one %q, got %v", tc.want, got)
			}
		})
	}
	if got := check(nil, nil); len(got) != criteria+1 {
		t.Fatalf("no reports must fail, got %v", got)
	}
}

func TestParseGaps(t *testing.T) {
	if got, err := parseGaps("# note\n\nAC-2 CI-5\n"); err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, bad := range []string{"AC-15 CI-5", "AC-2", "E04 CI-5"} {
		if _, err := parseGaps(bad); err == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
}
