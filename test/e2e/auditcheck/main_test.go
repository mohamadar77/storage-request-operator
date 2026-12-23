package main

import (
	"fmt"
	"strings"
	"testing"
)

// line renders one audit event at second sec.
func line(sec int, user, verb, res, code, req, resp, extra string) string {
	return fmt.Sprintf(`{"stage":"ResponseComplete","verb":%q,"user":{"username":%q},`+
		`"objectRef":{"resource":%q,"namespace":"ns","name":"a"},"responseStatus":{"code":%s},`+
		`"requestObject":%s,"responseObject":%s,"requestReceivedTimestamp":"2026-01-01T00:00:%02d.000000Z",`+
		`"stageTimestamp":"2026-01-01T00:00:%02d.500000Z","annotations":{%s}}`,
		verb, user, res, code, req, resp, sec, sec, extra)
}

const (
	sr     = `{"metadata":{"uid":"u1"}}`
	srFin  = `{"metadata":{"uid":"u1","finalizers":["storage.base-domain.io/finalizer"]}}`
	srDel  = `{"metadata":{"uid":"u1"},"status":{"finalizationPolicy":"Delete"}}`
	srKeep = `{"metadata":{"uid":"u1"},"status":{"finalizationPolicy":"Retain"}}`
	pvc    = `{"metadata":{"uid":"p1","annotations":{"storage.base-domain.io/request-uid":"u1"}},` +
		`"status":{"capacity":{"storage":"1Gi"}}}`
	foreign = `{"metadata":{"uid":"p9"},"status":{"capacity":{"storage":"1Gi"}}}`
	grow    = `{"spec":{"resources":{"requests":{"storage":"2Gi"}}}}`
	shrink  = `{"spec":{"resources":{"requests":{"storage":"1024Mi"}}}}`
	precond = `{"preconditions":{"uid":"p1"}}`
)

func TestCheck(t *testing.T) {
	user := "alice"
	start := []string{
		line(1, user, "create", requests, "201", "{}", sr, ""),
		line(2, operator, "patch", requests, "200", "{}", srFin, ""),
		line(3, operator, "create", pvcs, "201", "{}", pvc, ""),
	}
	for name, tc := range map[string]struct {
		events []string
		rule   string // empty: no violation expected
	}{
		"normal life": {append(start,
			line(4, operator, "patch", pvcs, "200", grow, pvc, ""),
			line(5, operator, "patch", requests, "200", "{}", srDel, ""),
			line(6, operator, "delete", pvcs, "200", precond, pvc, "")), ""},
		"no finalizer":  {[]string{start[0], start[2]}, "R1"},
		"second claim":  {append(start, line(4, operator, "create", pvcs, "201", "{}", pvc, "")), "R2"},
		"foreign claim": {append(start, line(4, operator, "patch", pvcs, "200", "{}", foreign, "")), "R3"},
		"to capacity":   {append(start, line(4, operator, "patch", pvcs, "200", shrink, pvc, "")), "R4"},
		"no precondition": {append(start, line(4, operator, "patch", requests, "200", "{}", srDel, ""),
			line(5, operator, "delete", pvcs, "200", "{}", pvc, "")), "R5"},
		"delete a retained claim": {append(start, line(4, operator, "patch", requests, "200", "{}", srKeep, ""),
			line(5, operator, "delete", pvcs, "200", precond, pvc, "")), "R5"},
		"reads a secret": {append(start, line(4, operator, "get", "secrets", "200", "{}", "{}", "")), "R6"},
		"denied by RBAC": {append(start, line(4, operator, "list", "leases", "403", "{}", "{}",
			`"authorization.k8s.io/decision":"forbid"`)), "R6"},
		"denied only while RBAC was cold": {append(start, line(4, operator, "list", "leases", "403", "{}", "{}",
			`"authorization.k8s.io/decision":"forbid"`), line(5, operator, "list", "leases", "200", "{}", "{}", "")), ""},
		"someone else may do anything": {append(start, line(4, user, "delete", pvcs, "200", "{}", pvc, "")), ""},
	} {
		t.Run(name, func(t *testing.T) {
			events, err := read(strings.NewReader(strings.Join(tc.events, "\n")))
			if err != nil {
				t.Fatal(err)
			}
			got, _ := check(events)
			if tc.rule == "" && len(got) != 0 {
				t.Fatalf("unexpected violations: %v", got)
			}
			if tc.rule != "" && (len(got) != 1 || !strings.HasPrefix(got[0], tc.rule+" ")) {
				t.Fatalf("want one %s violation, got %v", tc.rule, got)
			}
		})
	}
}
