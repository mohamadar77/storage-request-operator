// Command auditcheck reads a Kubernetes audit log and fails if the operator
// broke one of its safety rules at any moment, even if the end state is right.
//
// Usage: auditcheck <audit.log>
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
)

const (
	operator   = "system:serviceaccount:storage-request-operator-system:storage-request-operator-controller-manager"
	finalizer  = "storage.base-domain.io/finalizer"
	requestUID = "storage.base-domain.io/request-uid"
	pvcs       = "persistentvolumeclaims"
	requests   = "storagerequests"
)

type object struct {
	Metadata struct {
		UID         string            `json:"uid"`
		Annotations map[string]string `json:"annotations"`
		Finalizers  []string          `json:"finalizers"`
	} `json:"metadata"`
	Spec struct {
		Resources struct {
			Requests map[string]resource.Quantity `json:"requests"`
		} `json:"resources"`
	} `json:"spec"`
	Status struct {
		FinalizationPolicy string                       `json:"finalizationPolicy"`
		Capacity           map[string]resource.Quantity `json:"capacity"`
	} `json:"status"`
	Preconditions struct {
		UID string `json:"uid"`
	} `json:"preconditions"`
}

type event struct {
	Stage string `json:"stage"`
	Verb  string `json:"verb"`
	User  struct {
		Username string `json:"username"`
	} `json:"user"`
	ObjectRef struct {
		Resource, Subresource, Namespace, Name string
	} `json:"objectRef"`
	ResponseStatus struct {
		Code int `json:"code"`
	} `json:"responseStatus"`
	RequestObject  json.RawMessage   `json:"requestObject"`
	ResponseObject json.RawMessage   `json:"responseObject"`
	Received       time.Time         `json:"requestReceivedTimestamp"`
	Done           time.Time         `json:"stageTimestamp"`
	Annotations    map[string]string `json:"annotations"`
}

func (e event) ok() bool { return e.ResponseStatus.Code >= 200 && e.ResponseStatus.Code < 300 }

type request struct {
	uid, policy string
	finalizedAt time.Time // when the finalizer was first seen persisted
}

func parse(raw json.RawMessage) (o object) {
	_ = json.Unmarshal(raw, &o) // Status responses and empty bodies leave o empty
	return o
}

// observe records what the event says about the request with this name.
func observe(current map[string]*request, key string, e event) {
	res := parse(e.ResponseObject)
	if e.ObjectRef.Resource != requests || !e.ok() || res.Metadata.UID == "" {
		return
	}
	r := current[key]
	if r == nil || r.uid != res.Metadata.UID {
		r = &request{uid: res.Metadata.UID}
		current[key] = r
	}
	if r.finalizedAt.IsZero() && slices.Contains(res.Metadata.Finalizers, finalizer) {
		r.finalizedAt = e.Done
	}
	if res.Status.FinalizationPolicy != "" {
		r.policy = res.Status.FinalizationPolicy
	}
}

// claimWrite checks one successful write by the operator to the claim of r.
// creates counts the claims made so far by request UID.
func claimWrite(e event, r request, creates map[string]int, fail func(rule, format string, args ...any)) {
	res := parse(e.ResponseObject)
	uid := res.Metadata.Annotations[requestUID]
	switch e.Verb {
	case "create":
		creates[uid]++
		if uid == "" || uid != r.uid {
			fail("R3", "created for request UID %q, but the request is %q", uid, r.uid)
		}
		if r.finalizedAt.IsZero() || !r.finalizedAt.Before(e.Received) {
			fail("R1", "created before the finalizer was persisted")
		}
		if creates[uid] > 1 {
			fail("R2", "created %d claims for request UID %s", creates[uid], uid)
		}
	case "patch", "update":
		if uid == "" || uid != r.uid {
			fail("R3", "changed a claim that does not carry this request's UID")
		}
		if want, sets := parse(e.RequestObject).Spec.Resources.Requests["storage"]; sets {
			if have, known := res.Status.Capacity["storage"]; !known || want.Cmp(have) <= 0 {
				fail("R4", "asked for %s with actual capacity %s", want.String(), have.String())
			}
		}
	case "delete":
		if parse(e.RequestObject).Preconditions.UID == "" {
			fail("R5", "deleted without a UID precondition")
		}
		if r.policy != "Delete" {
			fail("R5", "deleted although the recorded policy is %q", r.policy)
		}
	case "deletecollection":
		fail("R5", "used deletecollection")
	}
}

// check returns the broken rules and the number of PVCs the operator created.
func check(events []event) (violations []string, created int) {
	slices.SortStableFunc(events, func(a, b event) int { return a.Done.Compare(b.Done) })
	current := map[string]*request{} // by namespace/name
	creates := map[string]int{}
	denied, allowed := map[string]bool{}, map[string]bool{} // by verb and resource
	for _, e := range events {
		if e.Stage != "ResponseComplete" {
			continue
		}
		ref := e.ObjectRef
		key := ref.Namespace + "/" + ref.Name
		observe(current, key, e)
		if e.User.Username != operator {
			continue
		}
		fail := func(rule, format string, args ...any) {
			violations = append(violations, fmt.Sprintf("%s %s %s %s: %s", rule, e.Done.Format(time.RFC3339Nano),
				e.Verb, key, fmt.Sprintf(format, args...)))
		}
		// The API server refuses valid calls for a moment while its RBAC cache is
		// cold (right after install or its own restart). Only a call that is never
		// allowed shows a missing permission.
		call := e.Verb + " " + ref.Resource + "/" + ref.Subresource
		if e.Annotations["authorization.k8s.io/decision"] == "forbid" {
			denied[call] = true
		} else {
			allowed[call] = true
		}
		switch ref.Resource {
		case "persistentvolumes", "pods", "nodes", "secrets", "volumeattachments":
			fail("R6", "touched %s", ref.Resource)
		case pvcs:
			if !e.ok() {
				continue
			}
			var r request
			if known := current[key]; known != nil {
				r = *known
			}
			claimWrite(e, r, creates, fail)
		}
	}
	for _, call := range slices.Sorted(maps.Keys(denied)) {
		if !allowed[call] {
			violations = append(violations, "R6 RBAC always denied "+call)
		}
	}
	for _, n := range creates {
		created += n
	}
	return violations, created
}

func read(in io.Reader) ([]event, error) {
	var events []event
	lines := bufio.NewScanner(in)
	lines.Buffer(nil, 16<<20)
	for lines.Scan() {
		var e event
		if err := json.Unmarshal(lines.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("line %d: %w", len(events)+1, err)
		}
		events = append(events, e)
	}
	return events, lines.Err()
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: auditcheck <audit.log>")
		os.Exit(2)
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	events, err := read(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	violations, created := check(events)
	fmt.Printf("%d events, %d claims created by the operator, %d violations\n", len(events), created, len(violations))
	for _, v := range violations {
		fmt.Println(v)
	}
	// No creates means the log missed the operator, so nothing was proven.
	if len(violations) > 0 || created == 0 {
		os.Exit(1)
	}
}
