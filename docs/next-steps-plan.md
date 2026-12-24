# Next-step plan

- **Status:** Accepted (2026-12-23); the decisions listed below are open unless marked approved
- **Reviewed at:** `ecb6656` (PR 79) and `598efef` (`main`)
- **Contract:** [`design.md`](design.md) v1.2 stays authoritative. Steps marked **[design]** wait for step 5.

## Summary

Milestones 1–7 are implemented and the data-safety core is sound. Before a
production release, the project needs to:

1. get `main` green and keep it green;
2. stop uninstall and restore from losing data, and show failures that are hidden today;
3. extend E2E beyond the basic lifecycle, with a real CSI driver and more than one Kubernetes version;
4. add a second replica, more workers, and alerts, then prove them with a load test;
5. settle reattachment of retained claims and leave `v1alpha1`.

Each step is meant to be one reviewable PR, except step 1; split step 22 if it
grows. Phases run in order, but step 9 can start alongside phase 1.

## Phase 0: green main

| Step | Change | Done when |
|---|---|---|
| 1 | **Owner:** require `CI gate` on `main` once CI-1 has merged. (PR 79 is merged) | A red PR cannot merge; issue 58 is closed |
| 2 | Run E2E once per PR instead of twice (CI-1, done). Lint the `e2e` build tag, 3 findings today (CI-2). Group the `k8s.io/*` and controller-runtime updates. Fix stale text (listed at the end) | CI is green and Dependabot opens one Kubernetes PR |

## CI track

The design is in [`ci-architecture.md`](ci-architecture.md), and the build
instructions are in [`ci-handoff.md`](ci-handoff.md). These items run alongside the phases; each is one PR unless noted.

| Item | Change | Done when | Relation to the steps |
|---|---|---|---|
| CI-1 | **Done.** **Merge gate.** One `ci.yml` for PRs and `main`, unique job names, and a final `CI gate` job | A PR runs each check once, and `CI gate` fails when any job fails | Needed before step 1 can finish |
| CI-2 | **Fast checks.** `-race`, lint of the `e2e` tag, envtest on 1.35–1.38, CRD compatibility, workflow lint, one pinned Go version, `govulncheck` | All block merges, and `govulncheck` is clean (46 findings today, 10 of them not fixed by a newer Go) | Part of step 2 |
| CI-3 | **E2E harness.** Everything in step 9, plus four shards, one shared image, nested time limits, and audit-log checks | All four shards run on every PR within 15 minutes | Extends step 9 |
| CI-4 | **Coverage rule.** Specs labeled by acceptance criterion; skips and uncovered criteria fail the build | The list of known gaps exists and can only shrink | After CI-3 |
| CI-5 | **Specs no step covers:** E04–E07, E12, E15, E16, E18, E19, E21, E23, E27, E29, and the refusal half of E25. Split by shard | Each passes on every supported version | With steps 10–13 |
| CI-6 | **Nightly.** All shards on every supported version, `core` on arm64, fuzzing of size validation, rescan of the last release | A failure opens or updates one issue | Extends step 14 |
| CI-7 | **Release.** Build once, test that digest, sign, install as a user would, owner approval, publish. Fix `docker-buildx`, which ignores build failures | A failed build or test publishes no version tag and no release. `crds.yaml` comes from `config/crd` and `operator.yaml` from `config/undeploy`, which already holds everything except the CRD; `make build-installer` writes these two files instead of `dist/install.yaml` | Extends step 15 |
| CI-8 | **Rollback test** to the previous release with live requests (E31) | Requests and claims are unchanged after going back | With step 23 |

**Design gaps:** ten open items, D-1 to D-3 and D-5 to D-11, are listed
in [design section 19](design.md#19-open-design-items). Start with D-1: it
lets someone who may only patch a PVC have it deleted.

## Phase 1: missing implementation

Steps 4 to 8e are worked out, with code and tests, in
[`phase-1-design.md`](phase-1-design.md), which also gives the order to merge them in.
Steps 8a to 8e were added by that design.

| Step | Change | Done when |
|---|---|---|
| 3 | **Uninstall guard.** `make uninstall` refuses while requests exist, unless forced. `make undeploy` leaves the CRD in place | It refuses when requests exist and when the cluster cannot be reached |
| 4 | **Data-loss warnings** in the README and `operational-safety.md` (see below) | Reviewed by the owner |
| 5 | **Done.** **Design v1.2:** new condition reasons for steps 6 and 7, an ADR for reattaching retained claims, and design items D-1 and D-4 | Approved |
| 6 | **[design] Report refused PVC creation** (quota, LimitRange, policy) as `Degraded=True`, reason `PVCCreateRejected`, and retry every 30 s | The reason appears once, and the PVC is created within 30 s of raising the quota |
| 7 | **[design] Report deletion progress.** `Ready=False`, reason `Deleting`, while waiting for the claim; `Degraded=True`, reason `OwnershipMismatch`, when blocked | No terminating request shows `Ready=True` |
| 8 | **JSON logs at info level** by default | Manager Pod logs are JSON |
| 8a | **Stop the retry loop** on a refused call whose message keeps changing (design PR 1). Needed before step 6 | A refused call is repeated only on the 30 s requeue |
| 8b | **[design] Freeze the deletion policy** at the moment of deletion (design PR 7) | A spec change after deletion never deletes a claim |
| 8c | **[design] Recover from failed expansions** (design PR 8) | A lower size works after any resize error on the claim, and a lasting error shows as `Degraded` |
| 8d | **[design] Refuse impossible specs** in the CRD (design PR 9) | `kubectl apply` names the bad field |
| 8e | **[design] Finish a blocked `Delete`** once the recorded claim is gone (design PR 10) | No request waits for a claim that no longer exists |

**Step 4 must say:**

- Deleting a namespace deletes its PVCs, including those set to `Retain`.
- Deleting the CRD deletes every request, and the PVCs of those set to `Delete`.
- Restore PVCs before requests. If the request comes first, the operator creates
  a new, empty claim, and the original can no longer be restored under that name.
  Even in the right order, the request reports `OwnershipMismatch` until someone
  reattaches the claim ([ADR 0002](adr/0002-reattach-retained-claims.md)).

**Watch out for:**

- Step 3: the E2E teardown removes the manager without waiting for its namespace
  to go. It must wait, or requests are stranded on their finalizers.
- Step 6: leave out terminating namespaces. Admission webhooks can refuse with
  codes other than `Forbidden` and `Invalid`; decide in step 5 which ones count.

Prototypes of steps 6 and 7, and of the check behind step 3, worked outside the
repository. All 90 controller specs passed unchanged with steps 6 and 7 applied.

## Phase 2: complete E2E

| Step | Change | Done when | Issue |
|---|---|---|---|
| 9 | **Harness.** Pinned `csi-driver-host-path` in Kind, with `Delete` and `Retain` classes. Collect logs and objects on failure. Always clean up the cluster | The expansion spec runs instead of skipping | 57 |
| 10 | **Expansion and failed-resize recovery** | Capacity converges, and a failed resize recovers with a lower target | 59 |
| 11 | **Deletion and quota.** Both policies against both reclaim policies; delete while a Pod uses the claim; quota refusal and recovery | The PV outcome is asserted in every case | 60 |
| 12 | **Restarts** during provisioning, resize, and finalization, by scaling the manager to 0 and back | No duplicate or lost claims | 61 |
| 13 | **Namespaced install.** Ship the RBAC overlay and test it | Works without cluster-wide list or watch | 75 |
| 14 | **Version matrix** nightly and before releases; newest version on each PR | Every supported version passes | 57 |
| 15 | **Release workflow.** Multi-arch image, SBOM, signature, scan, and install bundle, triggered by a tag | `v0.1.0-alpha.1` is published | – |

Recovery in step 10 looks feasible from the driver source but has not been run.
Try it first. If it fails, keep the envtest coverage and record the gap in the
release checklist.

## Phase 3: production scaling

Steady state is nearly free: 10,000 requests would use about 4% of one worker and
make no API calls. Bursts and availability are the limits, so sharding is not needed.

| Step | Change | Done when |
|---|---|---|
| 16 | **Worker concurrency flag**, default 5 | Restart specs still pass |
| 17 | **Production overlay.** 2 replicas, disruption budget, topology spread, priority class, metrics certificates, network policy, `restricted` Pod Security label | Killing the leader mid-work loses or duplicates nothing |
| 18 | **Metrics and alerts** for degraded requests, provisioning and resizing counts, and finalization failures, without object names as labels | Alert rules are tested |
| 19 | **Load test** at 1,000, 5,000, and 10,000 requests | Targets met and resource limits set from the results |

**Proposed targets:** 10,000 requests per cluster, a 1,000-request burst recorded
within 60 s, failover under 30 s, no OOM at the default limits.

Only if the load test shows a need: a longer, jittered requeue for healthy
requests, warm standby caches, and a label-filtered PVC cache.

## Phase 4: first production release

| Step | Change | Done when |
|---|---|---|
| 20 | **[design] Finish reattaching retained claims** ([ADR 0002](adr/0002-reattach-retained-claims.md)): restore the `managed` label, remove `orphaned-from`, publish an Event, add a runbook and an E2E spec. Required for `v0.1.0` | A reattached claim is labeled as managed again, and the runbook passes in E2E |
| 21 | **`v1beta1`** as the storage version, after step 20 so the schema settles once | Existing alpha objects work unchanged, with no conversion webhook |
| 22 | **Packaging and runbooks.** Helm chart, base images pinned by digest, and runbooks for stuck finalizers, missing or mismatched claims, uninstall, and restore | Each runbook has been followed once on a test cluster |
| 23 | **Upgrade test** from the alpha with live requests, then the release checklist | `v0.1.0` is tagged; issues 62 and 65 are closed |

**Optional, any time:** report a missing StorageClass while a claim is `Pending`;
add a reason column to `kubectl get`; aggregate tenant roles into `edit` and
`view`; ship a sample StorageClass policy.

## Decisions needed

| Decision | Before | Recommendation |
|---|---|---|
| Support reattaching retained claims? | Step 5 | **Approved 2026-12-24:** yes, by hand only, and required for `v0.1.0` |
| Which Kubernetes versions? | Step 14 | **Approved 2026-12-24:** 1.35–1.38 |
| Protect the identity markers with an admission policy? | Step 5 | **Approved 2026-12-24** (design item D-1) |
| Where are images published? | CI-7 | GitHub Container Registry, amd64 and arm64 |
| Are the scale targets right? | Step 19 | Confirm or replace them; they are proposals |
| Release `v0.1.0` as `v1beta1`? | Step 21 | Yes, while there are no consumers |
| Support OpenShift? | Step 22 | Defer until there is a cluster to test on |

## Main risks

- **Reattachment weakens the "never adopt" rule.** It gets its own ADR and is never automatic.
- **Condition reasons are API contract.** Agree the names in step 5 before coding.
- **Local results may not hold on a real cluster.** The targets stay unproven until step 19.

Out of scope, as in design section 16: snapshots, StorageClass migration, and sharding.

## Appendix A: evidence

Measured with the real reconciler against a local envtest API server, which has
no storage or namespace controllers. Read timings as relative.

| Check | Result |
|---|---|
| Unit and envtest suites | Pass; controller coverage 91.6% |
| PR 79 E2E in CI | 7 of 8 specs passed; expansion skipped |
| PVC refused by quota | Today: empty status, no Events. Prototype: reason shown, PVC created 20 s after raising the quota |
| `Delete` while the claim is protected | Today: `Ready=True`. Prototype: `Ready=False`, reason `Deleting` |
| CRD deleted, manager running | `Delete` claim is deleted; `Retain` claim is kept and detached |
| CRD deleted, manager gone | Claims untouched; CRD stuck `Terminating` |
| Request recreated after `Retain` | Stays in `OwnershipMismatch` |
| Request restored before its PVC | A new claim takes the name; restoring the original fails with `AlreadyExists` |
| Alpha and beta served with one schema | Alpha objects read correctly as beta; `pvcUID` stays immutable |
| 500 new requests | 1 worker: 8.2 s. 10 workers: 3.2 s |
| 500 idle requests | 0.11 ms per reconcile, 0 API calls |
| 5,000 PVCs, 500 managed | 10.9 MiB cached today; 1.3 MiB filtered, at 2–3 extra API calls per pass for unlabeled or conflicting claims |

Not tested: namespace deletion (standard Kubernetes behavior) and failed-resize
recovery on a real driver.

## Appendix B: stale text for step 2

- `storagerequest_controller.go:93` says the controller does not delete any PVC. It does.
- `README.md` says no license is selected and milestone 8 is not started. Both are wrong.
- `deployment-hardening.md` and `config/manager/manager.yaml` say the cache holds every *managed* PVC. It holds *every* PVC in scope.
- `testing-strategy.md` says failed-resize recovery needs a driver that can reproduce it. Step 9 installs one that should.
- Issue 56 can be closed: the envtest suites already install the generated CRD.
