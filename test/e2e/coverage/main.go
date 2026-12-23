// Command coverage checks that every acceptance criterion has a passing E2E
// spec, using the Ginkgo JSON reports of all shards.
//
// Usage: coverage <known-gaps.txt> <report.json>...
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/onsi/ginkgo/v2/types"
)

// criteria is the number of behavioral acceptance criteria in design 12.4.
const criteria = 14

var criterion = regexp.MustCompile(`^AC-([1-9]|1[0-4])$`)

// check returns every reason the build must fail.
func check(gaps []string, reports []types.Report) (problems []string) {
	passed := map[string]bool{}
	ran := 0
	for _, report := range reports {
		for _, spec := range report.SpecReports {
			if !spec.LeafNodeType.Is(types.NodeTypeIt) {
				continue
			}
			switch {
			case spec.State.Is(types.SpecStatePassed):
				ran++
				for _, label := range spec.Labels() {
					if strings.HasPrefix(label, "AC-") && !criterion.MatchString(label) {
						problems = append(problems, fmt.Sprintf("unknown criterion %s on %q", label, spec.FullText()))
					}
					passed[label] = true
				}
			// A spec left out by a label filter is skipped with no message; a
			// call to Skip() always carries one.
			case spec.State.Is(types.SpecStatePending), spec.State.Is(types.SpecStateSkipped) && spec.Failure.Message != "":
				problems = append(problems, fmt.Sprintf("skipped: %q", spec.FullText()))
			case spec.State.Is(types.SpecStateFailureStates):
				problems = append(problems, fmt.Sprintf("failed: %q", spec.FullText()))
			}
		}
	}
	if ran == 0 {
		problems = append(problems, "no spec passed; the reports are missing or empty")
	}
	for i := 1; i <= criteria; i++ {
		ac := fmt.Sprintf("AC-%d", i)
		known := slices.Contains(gaps, ac)
		if !passed[ac] && !known {
			problems = append(problems, ac+" has no passing spec")
		}
		if passed[ac] && known {
			problems = append(problems, ac+" is covered now; remove it from the known gaps")
		}
	}
	return problems
}

func parseGaps(text string) (gaps []string, err error) {
	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if len(fields) != 2 || !criterion.MatchString(fields[0]) {
			return nil, fmt.Errorf("bad line %q, want \"AC-n <plan item>\"", strings.TrimSpace(line))
		}
		gaps = append(gaps, fields[0])
	}
	return gaps, nil
}

func run(args []string) ([]string, error) {
	if len(args) < 2 {
		return nil, fmt.Errorf("usage: coverage <known-gaps.txt> <report.json>")
	}
	text, err := os.ReadFile(args[0])
	if err != nil {
		return nil, err
	}
	gaps, err := parseGaps(string(text))
	if err != nil {
		return nil, err
	}
	var all []types.Report
	for _, name := range args[1:] {
		data, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		var reports []types.Report
		if err := json.Unmarshal(data, &reports); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		all = append(all, reports...)
	}
	return check(gaps, all), nil
}

func main() {
	problems, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, p := range problems {
		fmt.Println(p)
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
	fmt.Println("every criterion is covered or a known gap")
}
