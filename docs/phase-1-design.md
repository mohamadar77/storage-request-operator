# Phase 1: detailed plan and low-level design

- **Status:** All [ten decisions](#decisions) approved on 2026-12-24, for the design only. Do not implement them until the owner says so
- **Covers:** steps 4 to 8 of the [next-step plan](next-steps-plan.md), the rest of phase 1, and five decisions from the architecture review of `a9be88a`
- **Contract:** [`design.md`](design.md) v1.1 stays authoritative until PR 3 below is approved
- **Baseline:** `main` at `a9be88a`. Line numbers refer to that commit

The production code on this page is complete and tested: it was copied from this
page into a scratch copy, one PR at a time, and each PR builds on its own. The
results are under [Evidence](#evidence). Tests are described, not printed.

## Summary

Ten small pull requests finish phase 1. After them, a refused claim, a failing
expansion, a blocked deletion, and a waiting deletion are all visible in the
request's status. Today none of them is. A late change to the deletion policy can
also no longer delete data.

| PR | Plan step | Change | Needs | Production code |
|---|---|---|---|---|
| [1](#pr-1-stop-the-retry-loop) | New | **Bug fix:** stop a retry loop that exists on `main` | – | 30 lines |
| [2](#pr-2-data-loss-warnings) | 4 | Data-loss warnings | Your review of the wording | Docs only |
| [3](#pr-3-design-v12) | 5 | Design v1.2 and ADR 0002 | Your review of the design text. The [decisions](#decisions) are approved | Docs only |
| [4](#pr-4-report-refused-creation) | 6 | Report refused PVC creation | PRs 1 and 3 | 55 lines |
| [5](#pr-5-report-deletion-progress) | 7 | Report deletion progress | PR 4 | 75 lines |
| [6](#pr-6-json-logs) | 8 | JSON logs | – | 15 lines |
| [7](#pr-7-freeze-the-deletion-policy) | New | **Data safety:** fix the deletion policy at the moment of deletion | PR 3 | 35 lines and one policy |
| [8](#pr-8-recover-from-failed-expansions) | New | Show lasting expansion errors, and let users back out | PR 3 | 55 lines |
| [9](#pr-9-refuse-impossible-specs) | New | Refuse specs that can never work | PR 3 | 15 lines and the CRD |
| [10](#pr-10-finish-a-blocked-deletion) | New | Finish a `Delete` whose claim is already gone | PR 3 | 10 lines |

PRs 1, 2, 3, and 6 do not depend on each other and can be open at the same time.
Merge PR 7 right after PR 3, because it prevents data loss. It comes late on this
page only so that the other PRs keep their numbers. PRs 8, 9, and 10 do not depend on
each other. Only PR 9 changes the CRD schema, and no PR changes the operator's
permissions.

### Found while designing

1. **`main` can call the API server in a tight loop.** If an admission webhook
   refuses a resize with a message that differs each time (a counter, a request
   ID), the operator retried 1,006 times in 10 seconds. Step 6 as first planned
   would have added a second loop. PR 1 fixes the cause before that.
2. **Reattaching a retained claim already works.** Setting the claim's
   `request-uid` annotation to the new request's UID is enough; no new API is
   needed. This makes step 20 much smaller. See [ADR 0002](#adr-0002).
3. **A refused PVC deletion is as invisible as a refused creation.** The plan
   covers only creation. PR 5 handles both with the same code.
4. **Kubernetes does not report every failed expansion on the claim.** After an
   unclear answer from the storage driver, such as `ResourceExhausted`, the error
   appears only in the claim's Events, and a lower size has no effect until the
   driver gives a clear answer. The operator cannot change that. See
   [PR 8](#which-errors-count).

## Decisions

All ten belong to PR 3. PRs 1, 2, and 6 can start without them.

| # | Decision | Result | Without it |
|---|---|---|---|
| 1 | Add the reasons `PVCCreateRejected` and `Deleting`, and document `InvalidSpec` and `ResizeRejected` (design item D-4) | **Approved 2026-12-24** | PRs 4 and 5 stop |
| 2 | Also add `PVCDeleteRejected` for refused deletions | **Approved 2026-12-24.** It is one `case` in PR 5 | Leave out that `case`, its constant, and its spec |
| 3 | Protect the identity markers with an admission policy (design item D-1) | **Approved 2026-12-24.** It adds one cluster-wide policy to every install | A user who may only patch a PVC can still have it deleted |
| 4 | Reattach retained claims by setting `request-uid`, never automatically | **Approved 2026-12-24,** and required for `v0.1.0` | Restored and retained claims stay unmanaged |
| 5 | Fix the deletion policy at the moment of deletion, with a check in the operator and an admission policy ([PR 7](#pr-7-freeze-the-deletion-policy)) | **Approved 2026-12-24,** including its cost: any spec change the operator had not seen [keeps the claim](#watch-out-for-3), even under `Delete`. The Event is named `DeletePolicyNotApplied` | A claim that was `Retain` when its request was deleted can still be deleted |
| 6 | Publish the CRD and the operator as [two files](#text-for-section-11) (design item D-3) | **Approved 2026-12-24.** Installing takes two steps | Deleting the install file deletes every request, and the PVCs of those set to `Delete` |
| 7 | Allow a lower size after any expansion error that Kubernetes reports on the claim, never at or below the actual capacity, and show a lasting error as `Degraded` ([PR 8](#pr-8-recover-from-failed-expansions)) | **Approved 2026-12-24.** An error counts as lasting after [10 minutes](#why-10-minutes) | A user whose expansion keeps failing sees only `Resizing` and cannot go back |
| 8 | Refuse malformed class names, and `ReadWriteOncePod` together with another mode, in the CRD ([PR 9](#pr-9-refuse-impossible-specs)) | **Approved 2026-12-24** | Such a request is accepted, and its claim is refused forever |
| 9 | Finish a `Delete` once the recorded claim is provably gone, and leave a new claim with that name alone ([PR 10](#pr-10-finish-a-blocked-deletion)) | **Approved 2026-12-24.** A request that never recorded a claim [stays blocked](#watch-out-for-6) | Such a request stays until someone removes its finalizer by hand |
| 10 | Support Kubernetes 1.35 to 1.38 instead of 1.29+ (design item D-7) | **Approved 2026-12-24.** Clusters on 1.34 or older are not supported | The policies in decisions 3 and 5, and all of decision 8, do not work on 1.29 |

Decision 3 only approves the policy. The policy itself ships in the CI track,
which already has a tested version (`config/policy/pvc-markers.yaml` on the branch
`spike/ci-harness`). Do not build a second one here.

Decision 6 is the same: the files ship with the release workflow (CI-7), which
already plans `crds.yaml` and `operator.yaml`. PR 3 only writes the rule down.

Decision 10 settles the version range. Both admission policies need Kubernetes 1.30 or
later, and so does decision 8, for
[requests that already exist](#requests-that-already-exist). Lowering a failed resize
is on by default only since 1.32.

## Status after phase 1

New or changed rows are in bold. "Requeue" is the wait until the next attempt.

| Situation | `Ready` | `Degraded` | Event | Requeue |
|---|---|---|---|---|
| **Creation refused** by quota, LimitRange, policy, webhook, or RBAC | `False/PVCCreateRejected` | `True/PVCCreateRejected` | One Warning | 30 s |
| Creation failed for another reason (server error, conflict, throttling) | Unchanged | Unchanged | None | Backoff |
| Creation refused because the namespace is terminating | Unchanged | Unchanged | None | Backoff |
| **Deletion seen**, either policy | `False/Deleting` | Unchanged | None | 1 s |
| **Deletion seen, `Delete`, and a spec change the operator had not seen** | `False/Deleting` | Unchanged | One Warning, `DeletePolicyNotApplied`. Continues as `Retain` | 1 s |
| **`Delete`: claim still terminating** | `False/Deleting` | `False/AsExpected` | `PVCDeletionRequested`, once | 30 s |
| **`Delete`: ownership not proven** | `False/OwnershipMismatch` | `True/OwnershipMismatch` | One Warning (today: one every 30 s) | 30 s |
| **`Delete`: deletion refused** | `False/PVCDeleteRejected` | `True/PVCDeleteRejected` | One Warning | 30 s |
| **`Delete`: recorded claim gone, and its name reused** | Request is gone | – | One Warning, `OwnershipMismatch` | – |
| **Expansion error reported on the claim** for less than 10 minutes | `False/Resizing` | `False/AsExpected` | `PVCResizing`, once | 30 s |
| **Expansion error reported on the claim** for longer | `False/Resizing` | `True/ResizeFailed` | One Warning | 30 s |

A Warning is sent when the `Degraded` reason changes, which `recordTransitions`
already does. If the request already reported `OwnershipMismatch` before it was
deleted, no second Warning follows; the message changes instead.

## PR 1: stop the retry loop

**Branch:** `fix/refusal-retry-loop`

**Cause.** The controller reacts to every update of a `StorageRequest`, including
its own status writes. When a refusal message changes, this happens without pause:

```text
patch PVC -> refused, "request 41" -> write status -> update event -> reconcile
          -> refused, "request 42" -> write status -> ...
```

With a fixed message the second write changes nothing, so the loop ends. That is
why no existing test caught it.

**Fix.** Ignore updates that changed only the text of a condition. The 30-second
requeue still retries.

**`internal/controller/storagerequest_controller.go`**, before `requestForPVC` (line 519):

```go
// requestPredicate drops updates that changed only the text of a condition.
// The controller's own status write triggers the next reconcile. If that write
// only carries a new message from the API server, reacting to it would repeat a
// refused call without any pause, because the next refusal can read differently
// again. The fallback requeue still retries.
func requestPredicate() predicate.Predicate {
	return predicate.Funcs{UpdateFunc: func(e event.UpdateEvent) bool {
		before, okBefore := e.ObjectOld.(*storagev1alpha1.StorageRequest)
		after, okAfter := e.ObjectNew.(*storagev1alpha1.StorageRequest)
		if !okBefore || !okAfter || before.ResourceVersion == after.ResourceVersion {
			return true // a periodic resync, not a change
		}
		return !equality.Semantic.DeepEqual(withoutConditionText(before), withoutConditionText(after))
	}}
}

// withoutConditionText returns a copy without condition messages and without the
// metadata that every write changes.
func withoutConditionText(sr *storagev1alpha1.StorageRequest) *storagev1alpha1.StorageRequest {
	out := sr.DeepCopy()
	out.ResourceVersion, out.ManagedFields = "", nil
	for i := range out.Status.Conditions {
		out.Status.Conditions[i].Message = ""
	}
	return out
}
```

In `SetupWithManager` (line 533):

```go
		For(&storagev1alpha1.StorageRequest{}, builder.WithPredicates(requestPredicate())).
```

Update the comment above `SetupWithManager`, which says that request events are
not filtered.

**Why not `GenerationChangedPredicate`?** It would drop finalizer updates and the
first status write. The controller relies on both to trigger the next step.

**Tests**

| Where | Spec | Checks |
|---|---|---|
| `refusal_test.go` (new) | Table `requestPredicate` | Drops a new message. Passes a new reason, a recorded PVC UID, a finalizer change, a deletion, a spec change, and a resync |
| `manager_test.go` | Retries a refused resize on the fallback interval even when every refusal reads differently | At most 2 attempts within 2 s. This proves that the predicate is connected; the table alone does not |

For the second spec, give `startManager` an optional `wrap func(client.Client) client.Client`,
and pass a client that refuses PVC patches with a counter in the message. Create a
StorageClass that allows expansion, bind the claim by hand as the other specs do,
and raise the size. PR 4 adds the same refusal for `Create`.

**Done when:** the manager spec fails without the `For(...)` change (6 attempts in the
trial) and passes with it.

## PR 2: data-loss warnings

**Branch:** `docs/data-loss-warnings`

**`README.md`**, a new section right after the project status note:

```markdown
## Before you use it: how data can be lost

`onDelete: Retain` protects a claim only when its `StorageRequest` is deleted. It is not a backup.

| Action | Result |
|---|---|
| Delete a namespace | Every PVC in it is deleted, including those set to `Retain` |
| Delete the CRD, or a manifest that contains it | Every `StorageRequest` in the cluster is deleted, and so are the PVCs of those set to `Delete` |
| Restore a `StorageRequest` before its PVC | The operator creates a new, empty claim. The original can no longer be restored under that name |

Details and recovery: [`docs/operational-safety.md`](docs/operational-safety.md#deleting-a-namespace).
```

**`docs/operational-safety.md`**, two new sections before "Removing the operator".
That section already covers the CRD, so do not repeat it.

```markdown
## Deleting a namespace

Kubernetes deletes everything in a namespace, whatever the `onDelete` policy says.
`Retain` cannot prevent this. Before you delete a namespace, list its claims with
`kubectl get pvc -n <namespace>` and back up what you need. What happens to the
volume behind a deleted claim depends on the PersistentVolume's reclaim policy.

## Restoring from a backup

Restore PVCs first, then `StorageRequest` objects.

- **PVC first:** the data is safe. The restored request has a new UID, so it
  reports `OwnershipMismatch` and leaves the claim alone. Workloads can use the
  claim, but resizing it through the request does not work.
- **Request first:** the operator creates a new, empty claim under the same name,
  and the original can no longer be restored there. To recover:
  1. Stop the workloads that use the empty claim.
  2. Make sure the request is set to `onDelete: Retain`, then delete the request.
  3. Delete the empty claim.
  4. Restore the PVC, then the request.
```

**Done when:** you have reviewed the wording. Add a line to `CHANGELOG.md`.

## PR 3: design v1.2

**Branch:** `docs/design-v1.2`. Docs only. Merging it approves the design of PRs 4, 5, and 7 to 10.

### Changes to `design.md`

| Section | Change |
|---|---|
| Header | Version 1.2 and the new date |
| 4.4 | Add: "`Ready=False`, reason `Deleting`, from the first reconcile that sees the deletion until the request is gone. A blocked deletion reports the reason that blocks it instead." |
| 4.5, rules | `storageClassName`: add "and a valid DNS subdomain name of at most 253 characters". `accessModes`: add "`ReadWriteOncePod` must be the only mode" |
| 4.5, reason list | Add `InvalidSpec`, `ResizeRejected`, `PVCCreateRejected`, `PVCDeleteRejected`, `Deleting` |
| 4.5, end | Add the [refusal rule](#text-for-section-45) |
| 5.1 | Replace the end of the last sentence with: "namespace RBAC and the marker policy (section 10.2) must prevent unauthorized users from forging or modifying managed PVC metadata" |
| 5.3 | Replace the last paragraph with: "The operator never adopts a claim on its own. An authorized person can reattach one by setting its `request-uid` to the UID of a same-name request that has not recorded a PVC; rule 1 then applies. See ADR 0002." |
| 6.4, rules 3 and 4 | Replace rule 3, and "no explicit terminal failure" in rule 4, with the [recovery rule](#text-for-section-64) |
| 6.4, reporting | Add the [reporting rule](#text-for-section-64) after "A terminal controller/node resize failure sets …" |
| 7.2 | Add the [completion rule](#text-for-section-72) before "If the PVC exists but ownership cannot be proven", and change that to "If ownership cannot be proven for any other reason" |
| 7.2 | Replace "set an event/log indicating `OwnershipMismatch`" with "report `Ready=False` and `Degraded=True`, reason `OwnershipMismatch`". Add the same for a refused deletion with `PVCDeleteRejected` |
| 7.4, last item | Replace everything after the first sentence with the [freeze rule](#text-for-section-74) |
| 8 | Add the [seven rows](#rows-for-section-8) below. In "User decreases requested size", change "failed-resize" to "failed-expansion" |
| 9.4 | Add the events `PVCCreateRejected`, `PVCDeleteRejected`, `ResizeRejected`, `OwnershipMismatch`, `DeletePolicyNotApplied` |
| 10.2 | Add: "Install the marker policy, which lets only principals that may patch `storagerequests/status` change the `request-uid` annotation or the `managed` label, and the freeze policy, which refuses spec changes to a deleted `StorageRequest`" |
| 11 | Add the [packaging rule](#text-for-section-11) |
| 17, "Can users change `onDelete`?" | Add: "The operator applies `Delete` only when it can tell that this was the value at deletion time (section 7.4)" |
| Header, 4.5, and 17 | Change every "1.29+" to "1.35 to 1.38". An OpenShift release needs a bundled Kubernetes in that range |
| 19 | Remove D-4. Keep D-1 with "Decided: yes. Open until the policy ships", D-3 with "Decided: two files. Open until CI-7 ships them", and D-7 with "Decided: 1.35 to 1.38. Open until CI tests every version" |

#### Text for section 4.5

> A request to the API server counts as **refused** when it returns 400, 403, 413,
> or 422. Repeating it helps only after someone changes a quota, policy, or role.
> The operator reports a refusal as a condition and retries every 30 seconds.
> Every other error is transient and is retried with backoff. A refusal caused by
> a terminating namespace is not reported.

#### Text for section 6.4

Rule 3:

> **Requested size smaller than the PVC request:** permit this only as recovery from
> a failed expansion. The PVC must report either an infeasible resize
> (`ControllerResizeInfeasible` or `NodeResizeInfeasible` in
> `status.allocatedResourceStatuses["storage"]`, or their older names ending in
> `Failed`) or a resize error (condition `ControllerResizeError` or
> `NodeResizeError`). A `ControllerResizeError` no longer counts once the node step
> has started. The PVC must have an observed actual capacity, the new request must be
> strictly greater than it, and the StorageClass must still allow expansion. Patch
> only the PVC request to the lower target; this changes the pending target, not the
> actual volume size.

In rule 4, "no explicit terminal failure" becomes "no reported failure".

Reporting:

> A resize error that Kubernetes still retries keeps `Ready=False`, reason
> `Resizing`. When the request has been resizing for 10 minutes and the PVC still
> reports the error, also set `Degraded=True`, reason `ResizeFailed`. An error that
> Kubernetes does not report on the PVC cannot be shown.

#### Text for section 7.2

> If `status.pvcUID` is set and the PVC with that name has a different UID, the
> recorded PVC is gone. Send the Warning `OwnershipMismatch`, leave the other PVC
> untouched, and complete finalization. Both objects must have been read from the API
> server, not from a cache.

#### Text for section 7.4

> The first finalization reconcile records the policy in the immutable field
> `status.finalizationPolicy`, and every later one uses the recorded value. `Delete`
> is recorded only if the spec did not change since the operator last observed it.
> Deleting a request raises `metadata.generation` by exactly one, so a larger step
> reveals a change. The operator then records `Retain` and sends the Warning
> `DeletePolicyNotApplied`, because a claim that was kept can still be deleted, but
> not the reverse. An admission policy also refuses spec changes once deletion is
> requested.

#### Text for section 11

> The CRD and the operator are published as two files, `crds.yaml` and
> `operator.yaml`. Install and upgrade the CRD first. Removing the operator means
> deleting only `operator.yaml`, which leaves every request and its PVC in place,
> except in the operator's own namespace, which the file contains. Deleting
> `crds.yaml` deletes every request, and the PVCs of those set to `Delete`.

#### Rows for section 8

| Scenario | Required behavior |
|---|---|
| PVC creation refused | `Ready=False`, `Degraded=True`, reason `PVCCreateRejected`; retry every 30 s |
| PVC resize refused | `Degraded=True`, reason `ResizeRejected`; leave the claim unchanged |
| PVC deletion refused | `Ready=False`, `Degraded=True`, reason `PVCDeleteRejected`; keep the finalizer and retry every 30 s |
| Request deleted with `Delete`, after a spec change the operator had not seen | Record `Retain`; Warning `DeletePolicyNotApplied`; leave the claim in place |
| Spec fails defensive validation | `Ready=False`, `Degraded=True`, reason `InvalidSpec`; create and change nothing |
| Resize error that Kubernetes still retries | `Ready=False`, reason `Resizing`; after 10 minutes also `Degraded=True`, reason `ResizeFailed`; allow a lower target above the actual capacity |
| Request deleted with `Delete`, the recorded PVC is gone, and its name is reused | Warning `OwnershipMismatch`; leave the other PVC untouched; complete finalization |

### ADR 0002

New file `docs/adr/0002-reattach-retained-claims.md`:

```markdown
# ADR 0002: Reattach a retained claim by setting its request UID

- **Status:** Accepted
- **Date:** 2026-12-24

## Context

A retained claim keeps the UID of the deleted request, and a claim restored from a
backup keeps the UID of the original one. A new request with the same name has a
new UID, so it reports `OwnershipMismatch`. The data is safe, but the claim can no
longer be resized or deleted through a request.

## Decision

An authorized person reattaches the claim by setting its
`storage.base-domain.io/request-uid` annotation to the new request's UID. The
operator then treats it like a claim it created before a restart (design section
5.3, rule 1): it checks the UID, records the PVC UID, and manages the claim again.

- The operator never does this on its own.
- The marker policy limits it to principals that may patch
  `storagerequests/status`. The tenant roles we ship cannot.
- It works only if the request has not recorded another PVC. A request that
  already created its own claim must be deleted first.
- All other checks still apply. A different StorageClass, access mode, or volume
  mode is reported as `ImmutableFieldChange`, and a smaller size as
  `ShrinkNotSupported`. The claim is not changed.
- From then on, the new request's `onDelete` policy applies to the claim.

## Consequences

- No new API field, marker, or permission.
- Step 20 only has to finish the job: restore the `managed` label, remove
  `orphaned-from`, publish an Event, and add a runbook and an E2E spec.
- `orphaned-from` stays informational. The marker policy does not protect it, so
  no decision may ever depend on it.
- Without the marker policy, anyone who may patch a PVC can reattach it.

## Alternatives rejected

- **Automatic, by name:** a request could take over data it was never meant to have.
- **A separate approval annotation:** a second marker to protect and validate,
  written by the same person, with no added safety.
- **A field in the request's spec:** a tenant could then claim retained data
  without anyone's approval.
```

The command for the runbook in step 20:

```bash
kubectl annotate pvc app-data -n demo --overwrite "storage.base-domain.io/request-uid=$(kubectl get storagerequest app-data -n demo -o jsonpath='{.metadata.uid}')"
```

### Other files

- Change "v1.1" to "v1.2" in `README.md`, `CONTRIBUTING.md`,
  `.github/pull_request_template.md`, in `docs/`: `api.md`, `architecture.md`,
  `ci-architecture.md`, `development.md`, `implementation-plan.md`,
  `next-steps-plan.md`, `operational-safety.md`, and `testing-strategy.md`, and in
  the comments at `storagerequest_types.go:29` and `storagerequest_controller.go:73`. Leave
  `CHANGELOG.md` and ADR 0001 alone; they describe the past.
- `next-steps-plan.md`: add PR 1 as a step, and reduce step 20 to what ADR 0002 leaves.
- Change "1.29+" to "1.35 to 1.38" in `README.md`, `docs/api.md`, `docs/development.md`,
  and `docs/release-checklist.md`. `docs/implementation-plan.md` describes the past.
- `FILE-INDEX.md`: add ADR 0002.
- `next-steps-plan.md`: add PRs 7 to 10 as steps. In CI-7, say that `crds.yaml` comes from
  `config/crd` and `operator.yaml` from `config/undeploy`, which already holds
  everything except the CRD, and that `make build-installer` writes these two files
  instead of `dist/install.yaml`. `AGENTS.md` (lines 256 to 267) then has to follow.

**Done when:** you approve it, and `grep -rn 'v1\.1'` finds only history.

## PR 4: report refused creation

**Branch:** `feat/report-refused-creation`

**Today:** the status stays empty (`status: {}`), no Event is sent, and the wait
between attempts grows to about 17 minutes. Only the operator's log says why.

### Code

**`api/v1alpha1/storagerequest_types.go`**, before `ReasonAsExpected`:

```go
	// ReasonPVCCreateRejected: the API server refused to create the PVC (for
	// example a ResourceQuota, LimitRange, admission policy, or webhook). No
	// claim exists; creation is retried.
	ReasonPVCCreateRejected = "PVCCreateRejected"
```

**`internal/controller/storagerequest_controller.go`**

1. Add imports `errors` and `net/http`, and a constant after `maxEventNote` (line 69):

   ```go
   // maxRefusalDetail bounds the API server's explanation inside a condition
   // message, whose own limit is 32768 bytes.
   const maxRefusalDetail = 2048
   ```

2. In `reconcileAbsentPVC`, before `case err != nil` (line 241):

   ```go
   	case isRefused(err):
   		return r.reportCreateRejected(ctx, sr, err)
   ```

3. Before `reportMissing` (line 393):

   ```go
   // reportCreateRejected reports that the API server refused to create the PVC and
   // schedules the next attempt. No event announces that a quota was raised or a
   // policy changed, so creation is retried on the fallback interval instead of
   // backing off for ever longer.
   func (r *StorageRequestReconciler) reportCreateRejected(
   	ctx context.Context, sr *storagev1alpha1.StorageRequest, refusal error,
   ) (ctrl.Result, error) {
   	detail := storage.Truncate(refusal.Error(), maxRefusalDetail)
   	logf.FromContext(ctx).Info("Kubernetes refused to create the PersistentVolumeClaim", "detail", detail)
   	err := r.patchStatus(ctx, sr, func(status *storagev1alpha1.StorageRequestStatus) {
   		conditions.ClearClaim(status)
   		conditions.SetProblem(status, sr.Generation, storagev1alpha1.ReasonPVCCreateRejected, fmt.Sprintf(
   			"Kubernetes refused to create PersistentVolumeClaim %s; retrying every %s: %s",
   			sr.Name, fallbackRequeue, detail))
   	})
   	if err != nil {
   		return ctrl.Result{}, fmt.Errorf("reporting refused PersistentVolumeClaim creation in status: %w", err)
   	}
   	return ctrl.Result{RequeueAfter: fallbackRequeue}, nil
   }

   // isRefused reports whether the API server refused a request on purpose, so
   // that repeating it only helps after someone changes a quota, policy, or role.
   //
   // It decides by HTTP status code, not by reason: a webhook that denies without
   // a code gets 400 and no reason at all. Server errors (including an unreachable
   // webhook), throttling, conflicts, and expired credentials are not refusals.
   // Neither is a terminating namespace, whose requests are about to be deleted.
   func isRefused(err error) bool {
   	var status apierrors.APIStatus
   	if !errors.As(err, &status) || apierrors.HasStatusCause(err, corev1.NamespaceTerminatingCause) {
   		return false
   	}
   	switch status.Status().Code {
   	case http.StatusBadRequest, http.StatusForbidden,
   		http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
   		return true
   	}
   	return false
   }
   ```

4. In `reconcileClaimSpec` (line 371), use the same rule for resizes. Today a
   webhook that refuses without a code is not reported there:

   ```go
   			if isRefused(err) {
   ```

### What counts as refused

| Source | Code | Refused? |
|---|---|---|
| ResourceQuota, LimitRange, RBAC | 403 | Yes |
| `ValidatingAdmissionPolicy` | 422 by default | Yes |
| Webhook that sets no code | 400 | Yes |
| Webhook that cannot be reached | 500 | No, backoff |
| Webhook that refuses with a 5xx code | 5xx | No. It looks like an outage |
| Terminating namespace | 403 with cause `NamespaceTerminating` | No |

### Tests

| Where | Spec | Checks |
|---|---|---|
| `refusal_test.go` | Table `isRefused` | 12 cases: every row above, a wrapped error, 401, 409, 413, 429, a network error, and `nil` |
| `storagerequest_controller_test.go`, new context "refused creation" | Reports PVCCreateRejected once for a LimitRange and creates the PVC after it is lifted | Real admission. Both conditions, the message, one Warning, no PVC. Then the PVC exists and `Degraded=False` |
| Same | Returns a server error for backoff and reports nothing | An error is returned, with no conditions and no Events |
| Same | Reports nothing while the namespace is terminating | The reason never appears |
| `manager_test.go` | Retries a refused creation on the fallback interval even when every refusal reads differently | At most 2 attempts within 2 s |

Use a LimitRange, not a ResourceQuota. envtest runs no quota controller, so a
quota is ignored until the test fills in its status by hand. The quota case is
E2E scenario E11 in step 11.

### Watch out for

- **A missing operator permission looks the same.** It is also a 403. The message
  names the service account, so it stays recognizable. Right after an install,
  RBAC can need a moment, and the first claim may then take up to 30 s longer.
- **Many refused requests cost worker time.** One attempt took about 10 ms in
  envtest. 1,000 refused requests would use about a third of the single worker.
  Include this case in the load test (step 19).

**Docs:** `api.md` (reasons and events), `CHANGELOG.md`.

**Done when:** the reason appears once, and the PVC is created within 30 s of
lifting the limit.

## PR 5: report deletion progress

**Branch:** `feat/report-deletion-progress`

**Today:** a request that waits for a claim in use still shows `Ready=True`,
reason `Bound`. A blocked deletion shows nothing in status and sends the same
Warning every 30 s.

### Order of steps

```text
1. First reconcile: record finalizationPolicy AND Ready=False/Deleting, in one write
2. No claim             -> remove the finalizer
3. Retain               -> detach the claim, remove the finalizer (unchanged)
4. Delete, not proven   -> report OwnershipMismatch, wait 30 s
5. Delete, terminating  -> report Deleting, wait 30 s
6. Delete: delete the claim with a UID precondition
     accepted -> Event, report Deleting, wait 1 s
     refused  -> report PVCDeleteRejected, wait 30 s
     conflict -> read again after 1 s (unchanged)
```

**Write the status after the delete call, never before it.** The first prototype
did it before. Every retry then switched from `PVCDeleteRejected` to `Deleting`
and back, and sent a new Warning each time.

### Code

**`api/v1alpha1/storagerequest_types.go`**, after `ReasonPVCCreateRejected`:

```go
	// ReasonDeleting: the request is being deleted and its finalization has not
	// completed yet.
	ReasonDeleting = "Deleting"
	// ReasonPVCDeleteRejected: the API server refused to delete the managed PVC
	// (for example an admission policy or webhook). Deletion is retried.
	ReasonPVCDeleteRejected = "PVCDeleteRejected"
```

**`internal/conditions/conditions.go`**, at the end:

```go
// SetDeleting reports that the request is being deleted: Ready=False, reason
// Deleting. Degraded is left as it was, because starting a deletion neither
// solves nor causes a problem.
func SetDeleting(status *storagev1alpha1.StorageRequestStatus, generation int64, message string) {
	meta.SetStatusCondition(&status.Conditions, metav1.Condition{
		Type:               storagev1alpha1.ConditionReady,
		Status:             metav1.ConditionFalse,
		Reason:             storagev1alpha1.ReasonDeleting,
		Message:            message,
		ObservedGeneration: generation,
	})
}
```

**`internal/controller/finalize.go`** (new imports: `time`, `metav1`, `internal/conditions`)

1. In `finalize`, replace the write of the policy (lines 81 to 85). It is still
   one write, still recorded before anything is detached or deleted:

   ```go
   		err := r.patchStatus(ctx, sr, func(status *storagev1alpha1.StorageRequestStatus) {
   			status.FinalizationPolicy = policy
   			conditions.SetDeleting(status, sr.Generation, fmt.Sprintf(
   				"The StorageRequest is being deleted with onDelete=%s.", policy))
   		})
   		if err != nil {
   			return ctrl.Result{}, fmt.Errorf("recording the finalization policy: %w", err)
   		}
   ```

2. In `finalizeDelete`, change four exits:

   | Exit | Line | New code |
   |---|---|---|
   | Not proven | 178–179 | `return r.reportFinalizationBlocked(ctx, sr, storagev1alpha1.ReasonOwnershipMismatch, "Deletion is blocked and nothing was deleted: "+mismatch)` |
   | Already terminating | 186 | `return r.reportWaitingForDeletion(ctx, sr, pvc, fallbackRequeue)` |
   | Deletion accepted | 209 | `return r.reportWaitingForDeletion(ctx, sr, pvc, staleCacheRequeue)` |
   | Deletion refused | New, before `case err != nil` at 202 | See below |

   ```go
   	case isRefused(err):
   		return r.reportFinalizationBlocked(ctx, sr, storagev1alpha1.ReasonPVCDeleteRejected, fmt.Sprintf(
   			"Kubernetes refused to delete PersistentVolumeClaim %s; retrying every %s: %s",
   			pvc.Name, fallbackRequeue, storage.Truncate(err.Error(), maxRefusalDetail)))
   ```

3. Add before `removeFinalizer` (line 212):

   ```go
   // reportWaitingForDeletion reports that the claim's deletion was requested and
   // is not finished. It runs only after Kubernetes accepted the deletion, so a
   // refused deletion never alternates between two states.
   func (r *StorageRequestReconciler) reportWaitingForDeletion(
   	ctx context.Context, sr *storagev1alpha1.StorageRequest, pvc *corev1.PersistentVolumeClaim,
   	requeue time.Duration,
   ) (ctrl.Result, error) {
   	err := r.patchStatus(ctx, sr, func(status *storagev1alpha1.StorageRequestStatus) {
   		conditions.ProjectClaim(status, pvc)
   		conditions.SetHealth(status, sr.Generation, conditions.Health{
   			ReadyStatus: metav1.ConditionFalse, ReadyReason: storagev1alpha1.ReasonDeleting,
   			ReadyMessage: fmt.Sprintf("Waiting for PersistentVolumeClaim %s to be deleted. "+
   				"Kubernetes keeps it while a Pod uses it.", pvc.Name),
   		})
   	})
   	if err != nil {
   		return ctrl.Result{}, fmt.Errorf("reporting deletion progress in status: %w", err)
   	}
   	return ctrl.Result{RequeueAfter: requeue}, nil
   }

   // reportFinalizationBlocked reports why a Delete finalization cannot finish and
   // keeps the finalizer. patchStatus publishes the Warning Event once, when the
   // reason first appears, instead of on every retry.
   func (r *StorageRequestReconciler) reportFinalizationBlocked(
   	ctx context.Context, sr *storagev1alpha1.StorageRequest, reason, message string,
   ) (ctrl.Result, error) {
   	err := r.patchStatus(ctx, sr, func(status *storagev1alpha1.StorageRequestStatus) {
   		conditions.ClearClaim(status)
   		conditions.SetProblem(status, sr.Generation, reason, message)
   	})
   	if err != nil {
   		return ctrl.Result{}, fmt.Errorf("reporting blocked finalization in status: %w", err)
   	}
   	return ctrl.Result{RequeueAfter: fallbackRequeue}, nil
   }
   ```

**`storagerequest_controller.go:93`** is wrong since milestone 6. Replace it with:

```go
// Finalization (finalize.go) is the only path that deletes a PVC.
```

### Tests

In `storagerequest_controller_test.go`, context "finalization / Delete":

| Spec | Checks |
|---|---|
| Never shows Ready=True while it waits for a claim in use | A `Ready=True` request is `False/Deleting` after the first reconcile and stays so. One Event |
| Reports a blocked deletion once and finishes after ownership is repaired | `OwnershipMismatch` on both conditions and one Warning after two reconciles. After the repair, the request is gone |
| Reports PVCDeleteRejected once when Kubernetes refuses the deletion | Two refusals with different messages. One Warning, the finalizer stays, the claim is untouched |

The existing finalization specs must pass **unchanged**. They prove that this PR
changes only what is reported, not what is deleted.

### Watch out for

- **Keep the order in `finalize`.** The policy is recorded in one reconcile and
  acted on in the next. Do not merge the two.
- **A short gap remains.** Until the operator sees the deletion, the request still
  shows its old status. If the operator is down, that lasts until it is back.
- **`Retain` can still get stuck silently** if Kubernetes refuses to detach the
  claim. The request then shows `Deleting`, and the reason is only in the log.
  This would need its own reason, so it is left out here.

**Docs:** `api.md`, the "Delete" part of `operational-safety.md`, `CHANGELOG.md`.

**Done when:** no request whose deletion the operator has seen shows `Ready=True`.

## PR 6: JSON logs

**Branch:** `feat/json-logs`

**Today:** the manager runs its logger in development mode: console format, debug
level, stack traces on warnings.

Turning that off is not quite enough. Go's own HTTP server writes failed TLS
handshakes as plain text, for example when a scraper speaks HTTP to the metrics
port. One extra line routes that output too. client-go needs nothing:
controller-runtime already passes it the logger.

### Code

**`cmd/main.go`** (new imports: `log/slog`, `github.com/go-logr/logr`), before `main`:

```go
// setupLogging installs the process-wide logger: JSON at info level unless the
// --zap-* flags say otherwise. Go's HTTP servers report failed TLS handshakes
// through the standard library's logger, so its output is routed there too.
func setupLogging(opts *zap.Options) logr.Logger {
	logger := zap.New(zap.UseFlagOptions(opts))
	ctrl.SetLogger(logger)
	slog.SetDefault(slog.New(logr.ToSlogHandler(logger.WithName("go"))))
	return logger
}
```

In `main`, replace the logger setup:

```go
	opts := zap.Options{}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	setupLogging(&opts)
```

**`Makefile`**, target `run`, so that local output stays readable:

```make
	go run ./cmd/main.go --zap-devel
```

Then run `go mod tidy`. It moves `go-logr/logr` from the indirect to the direct
dependencies, at the same version.

### Tests

`cmd/main_test.go`, `TestSetupLogging`, with a buffer as `DestWriter`. Log one info
line, one debug line, and one line through the standard `log` package.

| Case | Checks |
|---|---|
| JSON by default | Two lines, both valid JSON. The debug line is dropped |
| Console with `--zap-devel` | Three lines, none of them JSON |

Check the returned logger, not `ctrl.Log`, which keeps the first logger it is given.

### Watch out for

- **Bursts are sampled.** In production mode, only the first 100 identical messages
  per second are written, then every 100th. 1,000 at once gave 109 lines. Count
  claims with metrics or Events, not log lines. `--zap-log-level=2` turns it off.
- **The E2E check for "Serving metrics server"** (`e2e_test.go:210`) still works,
  because the message is part of the JSON line.
- **Anyone who parses the current console format** must switch. Say so in `CHANGELOG.md`.

**Docs:** a short "Logs" section in `deployment-hardening.md` with the default and
the flags, and the `make run` change in `development.md`.

**Done when:** every line the manager writes is JSON. A Go panic is the exception.

## PR 7: freeze the deletion policy

**Branch:** `fix/freeze-deletion-policy`

**Today:** the operator records `onDelete` in its first reconcile after the
deletion, not at the deletion. A change in between wins:

```text
Git says onDelete: Delete, the operator is down
-> an administrator sets Retain and deletes the request
-> GitOps restores Delete
-> the operator starts, records Delete, and deletes the claim
```

Design section 17 promises the opposite: "The value at deletion time is
authoritative." Normally the gap lasts milliseconds. While the operator is down, it
lasts until the operator is back.

**Fix.** Two layers, because each covers what the other cannot:

| Layer | What it does | What it cannot do |
|---|---|---|
| Check in the operator | Compares generations, and uses `Retain` if the spec changed unseen | Tell whether the change came before or after the deletion |
| Admission policy | Refuses the change, and tells whoever made it | Protect a cluster where it is not installed, for example after `make undeploy` |

### Code

**`api/v1alpha1/storagerequest_types.go`**, after `EventPVCDeletionRequested`:

```go
	// EventDeletePolicyNotApplied: onDelete=Delete could not be confirmed as the
	// policy at deletion time, so the managed PVC is not deleted.
	EventDeletePolicyNotApplied = "DeletePolicyNotApplied"
```

**`internal/controller/finalize.go`**

1. In `finalize`, replace the lines that choose the policy (77 to 80):

   ```go
   		policy, unseenChange := deletionPolicy(sr)
   ```

2. After the status write has succeeded, before the log line (86):

   ```go
   		if unseenChange {
   			r.finalizeEvent(sr, corev1.EventTypeWarning, storagev1alpha1.EventDeletePolicyNotApplied, fmt.Sprintf(
   				"PersistentVolumeClaim %s is not deleted: the spec changed shortly before or after the deletion "+
   					"of the request, so onDelete=Delete could not be confirmed as the policy at that time", sr.Name))
   		}
   ```

3. Before `finalizeRetain` (line 116):

   ```go
   // deletionPolicy returns the onDelete policy to freeze, and whether Delete was
   // set aside because the spec changed without the operator seeing it.
   //
   // Deleting a request raises its generation by exactly one. A larger step since
   // the last observed generation means that the spec also changed, and nothing
   // shows whether that was before or after the deletion. Delete is then not
   // applied: a claim that was kept can still be deleted, but not the reverse.
   func deletionPolicy(sr *storagev1alpha1.StorageRequest) (storagev1alpha1.OnDeletePolicy, bool) {
   	if sr.Spec.Lifecycle.OnDelete != storagev1alpha1.OnDeleteDelete {
   		return storagev1alpha1.OnDeleteRetain, false
   	}
   	// A request starts at generation 1, which stands in for a request that was
   	// deleted before its first status write.
   	if sr.Generation != max(sr.Status.ObservedGeneration, 1)+1 {
   		return storagev1alpha1.OnDeleteRetain, true
   	}
   	return storagev1alpha1.OnDeleteDelete, false
   }
   ```

PR 5 replaces the lines between steps 1 and 2. The two PRs fit together in either order.

**`config/policy/deletion-freeze.yaml`** (new):

```yaml
# Design section 7.4: the onDelete policy is fixed once deletion is requested.
# Finalizer and status writes stay allowed, because they do not change the spec.
apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingAdmissionPolicy
metadata:
  name: deletion-freeze
spec:
  failurePolicy: Fail
  matchConstraints:
    resourceRules:
    - apiGroups: ["storage.base-domain.io"]
      apiVersions: ["*"]
      operations: ["UPDATE"]
      resources: ["storagerequests"]
  validations:
  - expression: "!has(oldObject.metadata.deletionTimestamp) || object.spec == oldObject.spec"
    message: "the spec cannot change after the StorageRequest was deleted"
    reason: Forbidden
---
apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingAdmissionPolicyBinding
metadata:
  name: deletion-freeze
spec:
  policyName: deletion-freeze
  validationActions: [Deny]
```

List it in `config/policy/kustomization.yaml`, and `../policy` in
`config/default/kustomization.yaml`. The marker policy uses the same two files, so
whoever merges second only adds a line.

**Why not remember the last `onDelete` the operator saw, and compare that?** In the
example above it saw `Delete` before and sees `Delete` now, so it would delete the claim.

### Tests

In `storagerequest_controller_test.go`, context "finalization / Delete". Each case
starts from a request the operator has already observed:

| Case | Claim | Warning |
|---|---|---|
| `Delete`, unchanged | Deleted | No |
| `Retain`, unchanged | Kept | No |
| `Retain`, set to `Delete` after the deletion | Kept | One |
| `Delete`, then `Retain`, deleted, `Delete` restored (the example above) | Kept | One |
| `Delete`, set to `Retain` after the deletion | Kept | No |
| Set to `Delete`, observed, deleted | Deleted | No |
| Set to `Delete`, not observed, deleted | Kept | One |
| `Delete` throughout, size changed, not observed, deleted | Kept | One |

For the admission policy, one integration spec loads the YAML file:

- An active request can still change `onDelete`.
- After the deletion, that change is `Forbidden` in both directions.
- A label change is still allowed, and both policies still finish.

Repeat the refusal in the `install` shard of the E2E suite.

### Watch out for

- **`Delete` can turn into `Retain`.** If the spec changes and the request is
  deleted before the operator has seen the change, the claim is kept. This applies
  to every spec field, not only `onDelete`. The Warning says so, and deleting the
  claim by hand finishes the job.
- **`onDelete: Retain` in Git is still the safe setup.** GitOps that restores
  `Delete` *before* the deletion is an ordinary change, and it is applied.
- **GitOps tools report an error** while a request is being deleted and Git still
  wants a different spec. That is intended, and it ends with the request.
- **An older operator ignores the check.** The admission policy still applies.

**Docs:** `api.md` (events), the "Delete" part of `operational-safety.md`, `CHANGELOG.md`.

**Done when:** a change after the deletion never deletes a claim, with and without
the admission policy, including when the operator was down.

## PR 8: recover from failed expansions

**Branch:** `fix/recover-failed-expansion`

**Today:** the operator treats only an *infeasible* expansion as failed. Kubernetes
uses that for three driver errors. After any other error, the request shows
`Resizing` and `Degraded=False` for as long as the driver keeps failing, and a lower
size is refused with `ResizeRecoveryRejected`. Kubernetes itself accepts that size.

**Fix.** Accept a lower size as soon as the claim reports a resize error, and report
an error that lasts.

### Which errors count

| Driver's answer | What the claim shows | Lower size |
|---|---|---|
| `InvalidArgument`, `OutOfRange`, `NotFound` | Infeasible status and an error | Allowed today |
| Any other clear failure, such as `Internal` or `FailedPrecondition` | An error; Kubernetes keeps retrying | **New: allowed.** The resizer uses it on its next attempt |
| Unclear: `ResourceExhausted`, `Unavailable`, `DeadlineExceeded`, `Aborted`, `Canceled` | Only `Resizing`. The error is in the claim's Events | Still refused |

The last row stays refused because a lower size would not help. The volume may still
be growing, so the resizer repeats the *old* size until the driver gives a clear
answer. A driver may return `ResourceExhausted` when its backend is full. Someone then has
to free space first.

This comes from the source of `external-resizer`, versions 1.14 to 2.3, and of the
kubelet, version 1.37.

### Why 10 minutes

The resizer waits 1 second after the first failure and doubles that up to 5 minutes,
so 10 minutes cover about ten attempts. A shorter time raises alerts for errors that
fix themselves. The time is a constant, not a setting.

It runs from the moment the request became `Ready=False`. The claim cannot tell,
because every retry renews the time of its error.

### Code

**`internal/storage/resize.go`**, before `resizeConditionDetails` (line 101):

```go
// ResizeErrorReported reports whether the PVC carries an error for the expansion
// step that is still open. Kubernetes keeps retrying after such an error. A
// controller error stays on the claim until the whole expansion has finished, so
// it is outdated once the node step has started.
func ResizeErrorReported(pvc *corev1.PersistentVolumeClaim) bool {
	allocated := pvc.Status.AllocatedResourceStatuses[corev1.ResourceStorage]
	nodeStep := allocated == corev1.PersistentVolumeClaimNodeResizePending ||
		allocated == corev1.PersistentVolumeClaimNodeResizeInProgress
	for _, c := range pvc.Status.Conditions {
		if c.Status != corev1.ConditionTrue {
			continue
		}
		if c.Type == corev1.PersistentVolumeClaimNodeResizeError ||
			(c.Type == corev1.PersistentVolumeClaimControllerResizeError && !nodeStep) {
			return true
		}
	}
	return false
}
```

In `PlanResize`, change the third case (line 231) and its message:

```go
	case state != ResizeFailed && !ResizeErrorReported(pvc):
		detail := "no resize work"
		if evidence != "" {
			detail = evidence
		}
		return reject(storagev1alpha1.ReasonResizeRecoveryRejected,
			"The requested size %s lowers the pending resize target, which is allowed only after Kubernetes "+
				"reports a resize error on the claim; it reports %s", requested.String(), detail)
```

**`internal/conditions/conditions.go`** (new import: `time`), before `Health` (line 33):

```go
// ResizeErrorGrace is how long an expansion may keep failing before Degraded
// reports it. The resizer retries after 1 s and doubles the wait up to 5 min, so
// this covers about ten attempts.
const ResizeErrorGrace = 10 * time.Minute
```

In `AssessClaim`, before `h.Resize = resize` (line 137):

```go
	if resize == storage.ResizeInProgress && storage.ResizeErrorReported(pvc) &&
		resizingFor(sr) >= ResizeErrorGrace {
		h.DegradedReason = storagev1alpha1.ReasonResizeFailed
		h.DegradedMessage = fmt.Sprintf(
			"Expanding PersistentVolumeClaim %s keeps failing and is still retried: %s. "+
				"To give up, lower the size to a value above the actual capacity %s",
			pvc.Name, evidence, capacity.String())
	}
```

After `AssessClaim`:

```go
// resizingFor returns how long the request has reported Ready=False while it
// waits for a resize. The PVC cannot answer this: Kubernetes renews the time of
// a resize error on every retry.
func resizingFor(sr *storagev1alpha1.StorageRequest) time.Duration {
	ready := meta.FindStatusCondition(sr.Status.Conditions, storagev1alpha1.ConditionReady)
	if ready == nil || ready.Status != metav1.ConditionFalse || ready.Reason != storagev1alpha1.ReasonResizing {
		return 0
	}
	return time.Since(ready.LastTransitionTime.Time)
}
```

Three comments say that recovery needs a terminal failure: the ones on `PlanResize`,
`ReasonResizeFailed`, and `ReasonResizeRecoveryRejected`. Update them.

### Tests

| Where | Spec | Checks |
|---|---|---|
| `resize_test.go` | Eight more rows in `TestPlanResize` | A controller or node error allows a lower size above the capacity, and nothing at or below it. The class must still allow expansion. No recovery for a cleared error, an outdated controller error, or an attempt without an error |
| `conditions_test.go` | Lasting errors | `Degraded` after 11 minutes, not after 9. Never for a slow resize without an error, or while a claim waits for a Pod |
| `storagerequest_controller_test.go` | Recovers from a resize error that Kubernetes keeps retrying | One Warning over three retries with different messages. The actual capacity is refused as a size, a higher one is applied, and the request becomes `Ready` |

### Watch out for

- **The volume still never shrinks.** The operator checks the actual capacity, the
  patch fails if the claim changed in between, and Kubernetes checks again.
- **A lower size after a node error does not undo the expansion.** The volume has
  already grown at that point. The request becomes `Ready` with more capacity than
  it asks for once the node step succeeds.
- **The 10 minutes can start early.** If the request was already not `Ready` for
  another reason, that time counts too. `Degraded` then appears sooner.
- **An unclear error stays hidden** behind `Resizing`. The metric for resizing
  requests in step 18 is the place to alert on that.

**Docs:** `README.md` and `operational-safety.md` ("terminal failed-resize recovery"),
`api.md` (`size`, `ResizeFailed`), the state diagram in `architecture.md`, `CHANGELOG.md`.

**Done when:** a request whose expansion fails with `Internal` shows the error after
about 10 minutes and works again after the size is lowered.

## PR 9: refuse impossible specs

**Branch:** `feat/refuse-impossible-specs`

**Today:** the CRD accepts two kinds of spec that Kubernetes never accepts for a claim:
a malformed `storageClassName`, and `ReadWriteOncePod` together with another mode.
PR 4 makes the refusal visible. This PR stops the request at `kubectl apply`.

### Code

**`api/v1alpha1/storagerequest_types.go`**, two more markers on `StorageClassName` (line 181):

```go
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`
```

One on `AccessModes` (line 191):

```go
	// +kubebuilder:validation:XValidation:rule="!self.exists(m, m == 'ReadWriteOncePod') || self.size() == 1",message="ReadWriteOncePod cannot be combined with other access modes"
```

**`api/v1alpha1/validation.go`** (new import: `k8s.io/apimachinery/pkg/util/validation`),
before the check of `accessModes` (line 95):

```go
	if storage.StorageClassName != nil && *storage.StorageClassName != "" {
		for _, msg := range validation.IsDNS1123Subdomain(*storage.StorageClassName) {
			allErrs = append(allErrs, field.Invalid(fldPath.Child("storageClassName"), *storage.StorageClassName, msg))
		}
	}
```

Before the check of `volumeMode` (line 110):

```go
	if _, pod := seen[corev1.ReadWriteOncePod]; pod && len(seen) > 1 {
		allErrs = append(allErrs, field.Forbidden(amPath, "ReadWriteOncePod cannot be combined with other access modes"))
	}
```

Then run `make manifests generate` and commit the new CRD.

### Requests that already exist

Kubernetes accepts an update to an object that breaks a new rule, as long as the
broken field itself does not change. This is on by default since 1.30. Such a request
reports `InvalidSpec`, its other fields can be edited, and it can be deleted. No claim
is affected, because Kubernetes never accepted one for such a spec.

On 1.29, Kubernetes would refuse every update of such a request, including the removal
of its finalizer, so it could not be deleted. Decision 10 drops 1.29, so PR 3 has to
merge first.

### Tests

| Where | Spec | Checks |
|---|---|---|
| `test/integration/api_test.go` | 18 class names and mode lists | The CRD, the Go check, and the validation of a real PVC agree on every one |
| Integration, with its own API server | Existing requests survive the new CRD | Created under the old CRD, then: status is written, another field is edited, and the request is deleted |

### Watch out for

- **This is a breaking schema change**, and the CRD check in CI-2 exists to stop
  those. Merge this PR first, or record the exception.
- **A class that does not exist is still accepted.** It may be created later.

**Docs:** `api.md`, `CHANGELOG.md`.

**Done when:** `kubectl apply` refuses both kinds of spec and names the field.

## PR 10: finish a blocked deletion

**Branch:** `fix/finish-blocked-deletion`

**Today:** if the recorded claim is gone and another claim has its name, a request with
`onDelete: Delete` waits forever. Nothing is left to delete, but the finalizer stays
until someone removes it by hand. This happens when a claim is recreated or restored
from a backup.

**Fix.** A name holds one claim at a time, and Kubernetes never reuses a UID. If the
claim with that name has another UID than the recorded one, the recorded claim is gone.

### Code

**`internal/controller/finalize.go`**, in `finalizeDelete`, before `if !proven` (line 173):

```go
	if recorded := sr.Status.PVCUID; recorded != "" && recorded != pvc.UID {
		// Both objects were just read live. A name holds one claim at a time and a
		// UID is never reused, so the recorded claim is gone and Delete is
		// complete. The claim that has the name now is not ours to touch.
		log.Info("Recorded PersistentVolumeClaim was already gone; left the claim that reuses its name untouched",
			"recordedUID", recorded, "pvcUID", pvc.UID)
		r.finalizeEvent(sr, corev1.EventTypeWarning, storagev1alpha1.ReasonOwnershipMismatch, mismatch)
		return r.removeFinalizer(ctx, sr)
	}
```

In the order of steps in PR 5, this comes before step 4.

### Tests

In `storagerequest_controller_test.go`, context "finalization / Delete":

| Spec | Checks |
|---|---|
| Finishes when the recorded claim is gone and its name was reused | With an unrelated claim, and with one that carries this request's UID as a restored backup does. The request is gone, the claim is unchanged, and there is one Warning |
| Stays blocked while the recorded claim exists but is not provably ours | Same UID, changed annotation: finalizer and claim stay |
| Stays blocked when no claim was ever recorded | The finalizer stays |

One existing spec changes, "never deletes a same-name replacement with a different
UID". It still checks that the claim is untouched, but now expects the request to be gone.

### Watch out for

- **Read both objects from the API server,** as `finalize` does today. A cache could
  still show an older claim, and the operator would give up its own claim.
- **A request that never recorded a claim stays blocked.** Finishing would be safe for
  the data here too, but it is not decided. An administrator has to remove the
  finalizer or the other claim.
- **A restored claim keeps its markers.** It carries the UID of a request that no
  longer exists. ADR 0002 covers how to reattach it.

**Docs:** the "Delete" part of `operational-safety.md`, `CHANGELOG.md`.

**Done when:** no request waits for a claim that no longer exists.

## For every PR

1. Branch from a fresh `main`. Commit with `-s` and without a `Co-Authored-By` line.
2. Run `make manifests generate`. It must change nothing, except the CRD in PR 9.
3. Run `make lint-fix` and `make test`. On a newer local Go, prefix lint with
   `GOTOOLCHAIN=go1.26.0`.
4. Remove the fix and check that a new test fails.
5. Mark the step in `next-steps-plan.md`.

**Overlap with the CI track.** Whoever merges second resolves these files:

| File | This plan | CI track |
|---|---|---|
| `go.mod` | PR 6 | CI-2 |
| `Makefile` | PR 6 (`run`) | CI-2 and CI-3 (`test`, `test-e2e`) |
| `design.md`, sections 10 and 19 | PR 3 | The marker policy |
| `config/policy/kustomization.yaml`, `config/default/kustomization.yaml` | PR 7 | The marker policy |
| The CRD | PR 9 | CI-2 (`crdify`) |

**Rollback.** Reverting any PR is safe. For active requests, an older operator
rewrites the conditions on its next reconcile. For requests being deleted it leaves
the last condition in place, which changes nothing about the deletion. PRs 5
and 7 keep the meaning of `finalizationPolicy`, so either version can finish a
deletion that the other one started. After reverting PR 8, a size that was already
lowered stays lowered.

## Evidence

Run on 2026-12-24 in a scratch copy of `main` with all code above applied, against
a real API server (envtest 1.37). Nothing was changed in this repository.

| Check | Result |
|---|---|
| Existing controller specs, unchanged | 90 of 90 pass |
| All suites with the new tests | Pass. Controller coverage 92.0%, up from 91.6% |
| Lint | 0 issues |
| `make manifests generate` | No change to the CRD, RBAC, or generated code |
| Seven fixes removed one at a time | A new test failed each time |

**Refused calls in 10 seconds, with a real denying webhook**

| Refused call | Message | `main` | With this design |
|---|---|---|---|
| Resize | Always the same | 2 | 2 |
| Resize | Different each time | **1,006** | 2 |
| Create | Different each time | **972** (step 6 without PR 1) | 2 |
| Create | Always the same | – | 2 |
| Delete | Same or different | – | 2 |

**Other results**

| Question | Result |
|---|---|
| Which refusals are reported? | Quota, LimitRange, admission policy, and a webhook without a code, each with one Warning. A webhook with code 500 and a terminating namespace are not |
| Does the claim appear after the limit is lifted? | Yes, on the next attempt |
| Does reattaching work? | Yes. Same claim, new UID recorded, `Ready=True`. The `managed` label stays missing and `orphaned-from` stays, which step 20 fixes |
| Does the marker policy stop a tenant? | Yes, for a tenant with full rights on PVCs and requests: `request-uid` and the `managed` label are refused, other annotations are allowed. The operator can still create and retain |
| Are all log lines JSON? | Yes: 20 of 20, including lost leader election after the API server was stopped and a failed TLS handshake |

**PR 7**, tested on 2026-12-24 by the architecture review, both on plain `main` and
on top of PRs 1, 4, 5, and 6:

| Check | Result |
|---|---|
| All controller specs | Pass in both setups |
| The eight cases and the admission policy file | Pass in both setups |
| The check removed | Four of the eight cases fail |
| Lint, and generated CRD and RBAC | 0 issues, no change |
| Kustomize with both admission policies | Names and references get the same prefix |
| `config/undeploy` and `config/crd` as two files | The first holds no CRD, the second nothing else |

**PRs 8, 9, and 10**, tested on 2026-12-24 by the architecture review, each alone on
plain `main` and all together on top of PRs 1, 4, 5, 6, and 7:

| Check | Result |
|---|---|
| Unit, integration, and controller suites | Pass in both setups, with the one changed spec in PR 10 |
| Ten rules removed one at a time | A new test failed each time |
| Requests that already exist, under the stricter CRD | Status, edits, and deletion work |
| Lint | 0 issues |
| `make manifests generate` | Only the CRD changes, in PR 9 |

**All code together on every supported version**, tested on 2026-12-24 with envtest:

| Check | 1.35 | 1.36 | 1.37 | 1.38 |
|---|---|---|---|---|
| Controller and integration suites | Pass | Pass | Pass | Pass |
| PR 7: the eight cases and the admission policy | Pass | Pass | Pass | Pass |
| PR 9: requests that already exist | Pass | Pass | Pass | Pass |

**Not tested**

- PR 8 with a real storage driver. The tests write the claim's status themselves, the
  way the resizer's source does. Step 10 should add a driver that returns `Internal`.
- Anything on a real cluster with a CSI driver. The E2E scenarios for these
  changes are E10 and E11 in step 11.
- The counts of refused calls above, on versions other than 1.37.
- The freeze policy, and removing only `operator.yaml`, on a real cluster. The E2E
  spec for `make undeploy` deletes the same set of objects and passes.
- The recovery steps in PR 2 as one sequence. Each step was tested on its own.
