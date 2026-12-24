# Handoff: build the CI, E2E, and release pipeline

- **Status:** Ready to implement (2026-12-23)
- **Why and what:** [`ci-architecture.md`](ci-architecture.md) (merged in PR 90). This page is the how
- **Contract:** [`design.md`](design.md) v1.2. Nothing here changes it; its sections 10.2 and 19 already require the marker policy in PR 5
- **Newer code:** commit [`89d78d1`](https://github.com/mohamadar77/storage-request-operator/tree/89d78d1a72583e151d83c1ddf572c18b85a02665) on the same branch also has the suite setup, one example spec per shard, and the nightly and release workflows. PRs 3, 5, 10, and 11 below say what to take from it
- **Working code:** branch `spike/ci-harness`, commit [`09c1238`](https://github.com/mohamadar77/storage-request-operator/tree/09c1238a22ae902d437684169a587da8d0aef80f). It is a trial, **not for merge**: copy files from it as told below. Keep the branch until PR 11 has merged

Everything the design listed as "not verified yet" has now been run on real Kind
clusters in GitHub Actions. PRs 1, 3, and 4 were also carried out on the spike. The results are [at the end](#evidence).

## Start here

Current state, extra reference code, and known problems: [`ci-session-context.md`](ci-session-context.md).

One item is one PR off `main`. Do them in this order.

| PR | Item | Depends on | Copy from the spike |
|---|---|---|---|
| 1 | CI-1 merge gate | – | `.github/workflows/ci.yml` |
| 2 | CI-2 fast checks | PR 1 | – |
| 3 | CI-3 E2E harness | PR 1, and PR 89 merged | `test/e2e/cluster/`, `test/e2e/auditcheck/`, `e2e.yml`, and one diff |
| 4 | CI-4 coverage rule | PR 3 | `test/e2e/coverage/` |
| 5 | Marker policy (design item D-1) | PR 3 | `config/policy/pvc-markers.yaml` |
| 6–9 | CI-5 specs, one PR per shard | PR 4 | Scenarios in `hack/e2e/probe.sh` and `probe2.sh` |
| 10 | CI-6 nightly | PR 4 | From `89d78d1`: `nightly.yml` and the fuzz test |
| 11 | CI-7 release | PRs 4 and 10 | From `89d78d1`: `release.yml`, `hack/release/`, and two edits |
| 12 | CI-8 rollback test | Two published releases | – |

To copy files from the spike:

```bash
git fetch origin && git checkout 09c1238a22ae902d437684169a587da8d0aef80f -- <paths>
```

**Rules for every PR**

- Follow `AGENTS.md`. Never edit generated files.
- Commit with `-s`, using the same author as the existing commits. Do not add a `Co-Authored-By` line.
- Never push to `main`, merge, or enable auto-merge. The owner merges.
- Run E2E only on a disposable Kind cluster.
- When a PR finishes an item, mark it in the CI track of [`next-steps-plan.md`](next-steps-plan.md#ci-track).

## Decisions already made

Do not reopen these unless something below turns out to be wrong.

| Question | Answer | Why |
|---|---|---|
| Can a failed resize be forced in Kind? | Yes. `csi-driver-host-path` with `--max-volume-size=3221225472` | Asking for 5Gi gave `ControllerResizeInfeasible`, and lowering to 3Gi recovered, on 1.35, 1.36, 1.37, and arm64 |
| Does the audit log work in Kind? | Yes, with one config for all three versions | Kind converts `extraArgs` itself, if the patch has no `apiVersion` |
| Is "the operator was denied by RBAC" a safe rule? | Only as "denied and **never** allowed" | Right after an install or API server restart, valid calls are refused for a moment. The first version of the rule failed on this twice |
| Does the audit log survive a killed API server? | It did in four hard kills. Use `TERM` in the spec anyway | A hard kill can in principle lose a record and cause a false alarm |
| Does the CSI driver run on arm64? | Yes, on `ubuntu-24.04-arm` | All 28 checks passed |
| Is the 15-minute target realistic? | Yes. The trial took 6.6 minutes with today's specs; expect up to 13 with all of them | [Timings](#timings) |
| How do shards share the image? | `docker save` file as a workflow artifact | No registry or write permission is needed on PRs |
| Can `govulncheck` be clean? | Yes, without raising the `go` line | Go 1.26.12 and five module updates give 0 findings, and all suites pass |
| Which Go version? | 1.26.12, through `toolchain` in `go.mod` | `golangci-lint` v2.13.1 cannot read Go 1.27 packages |
| How is D-1 closed? | A `ValidatingAdmissionPolicy` that asks whether the user may patch `storagerequests/status` | It needs no hard-coded service account name, so it also works for renamed and namespaced installs |
| Does publishing keep the tested digest? | Yes. `docker buildx imagetools create -t` keeps it | Rehearsed against a local registry |
| Can the version matrix be trusted? | Only with `go test -count=1` | Go reused the result for 1.35 when asked to test 1.36 and 1.38, and `setup-go` shares that cache between jobs |
| Which registry? | `ghcr.io/mohamadar77/storage-request-operator`, amd64 and arm64 | It needs no extra account or secret |

## PR 1: merge gate (CI-1)

1. Copy the first version of `ci.yml`, from before the E2E job was split, and remove `spike/ci-harness` from its `push.branches`:

   ```bash
   git checkout 0cdf08341bad21941ccd27bbd56ebee11f7ec631 -- .github/workflows/ci.yml
   ```

2. Delete `lint.yml`, `test.yml`, and `test-e2e.yml`.
3. Search the docs for the old workflow names and update them.

`CI gate` needs every other job. It accepts `skipped` only when `changes` reported
a Markdown-only change, and never for `changes` or `verify`. **Every job added
later must also be added to the `needs` list of `gate`.**

**Done when:**

- the PR shows five checks: `Changes`, `Verify`, `Unit`, `E2E`, `CI gate`;
- a temporary commit that breaks a unit test turns `CI gate` red (remove it afterwards);
- a Markdown-only PR skips `Unit` and `E2E`, and `CI gate` is green.

**Then the owner** makes `CI gate` a required check on `main`. Doing it earlier
blocks every PR, because no run reports that name yet. Dependabot PRs that edit
the deleted workflows can be closed; Dependabot opens new ones.

## PR 2: fast checks (CI-2)

**Go version and vulnerabilities**

1. Add `toolchain go1.26.12` under the `go 1.26.0` line in `go.mod`. `setup-go` reads it.
2. Update the vulnerable modules, then tidy:

   ```bash
   go get golang.org/x/net@v0.65.0 google.golang.org/grpc@v1.86.0 go.opentelemetry.io/otel@v1.48.0 go.opentelemetry.io/otel/sdk@v1.48.0 go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc@v1.48.0 && go mod tidy
   ```

3. In the `Dockerfile`, set the default `BASE_IMAGE` to
   `golang:1.26.12@sha256:32e4116251cf38ec753a68834050bf4c973d3fd6678ffc02a0d932d1bcd4b0f3`
   and the runtime image to
   `gcr.io/distroless/static:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`.
   Add the `docker` ecosystem to `.github/dependabot.yml` so both stay current.

**Jobs**

| Job | Change |
|---|---|
| `unit` | Change `make test` as shown below. Matrix over `ENVTEST_K8S_VERSION`: 1.35, 1.36, 1.37, 1.38. Set `fail-fast: false` |
| `verify` | Add the four commands below. Check out with `fetch-depth: 0` |
| `vuln` (new, add to `gate`) | `go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...`. On PRs also `actions/dependency-review-action@bbc44d14a204704ccc493733616cd1e93a0321ec # v5.0.1` |

```bash
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
shellcheck hack/*.sh
bin/golangci-lint run --build-tags e2e
git show "$BASE:$CRD" > base.yaml && go run sigs.k8s.io/crdify@v0.6.0 "file://$PWD/base.yaml" "file://$PWD/$CRD"
```

`CRD` is `config/crd/bases/storage.base-domain.io_storagerequests.yaml`. `BASE`
is `github.event.pull_request.base.sha` on a PR and `github.event.before` on `main`.

In `make test`, change the `go test` part to exactly this, so that the diff in
PR 3 still applies:

```make
go test -race -count=1 $$(go list ./... | grep -v '/e2e$$') -coverprofile cover.out
```

**Watch out for:**

- Linting with the `e2e` tag reports three existing problems: an overlong line at `e2e_test.go:229`, and an outdated `// +build` line in `e2e_test.go` and `e2e_suite_test.go`. Fix them here.
- `toolchain` never downgrades a newer local Go. On Go 1.27, run lint as `GOTOOLCHAIN=go1.26.12 make lint`. Say so in `development.md`.
- Without `-count=1` the version matrix can pass without running. `TestMain` reads `KUBEBUILDER_ASSETS` before Go starts tracking it, so Go does not notice that the version changed.
- `crdify` takes `file://` paths. Its `git://` form failed here with "reference not found".
- `shellcheck` passes on a runner. Not tried on one yet: `dependency-review-action`, and `govulncheck` as a job. `actionlint` also runs `shellcheck` on workflow scripts when it is installed, so it may report more than it did locally.

**Done when:** all jobs block, `govulncheck` reports 0 findings, no
`Unit` log says `(cached)`, and removing an enum value from the CRD on a temporary
commit fails `verify`.

## PR 3: E2E harness (CI-3, plan step 9)

**Take from the spike**

1. Copy whole: `test/e2e/cluster/`, `test/e2e/auditcheck/`, and `.github/workflows/e2e.yml`.
2. Apply as a diff, because other PRs change these files too:

   ```bash
   git diff a9be88a 89d78d1a72583e151d83c1ddf572c18b85a02665 -- Makefile .gitignore test/utils/utils.go test/e2e/e2e_suite_test.go test/e2e/helpers_test.go test/e2e/e2e_test.go test/e2e/storagerequest_test.go | git apply -3
   ```

3. In `ci.yml`, replace the `e2e` job with the spike's `image` and `e2e` jobs, and add `image` to `gate`.

**What that gives you**

| Change | Reason |
|---|---|
| `make test-e2e SHARD=storage K8S_VERSION=1.36` | One shard on one version. Empty `SHARD` runs everything |
| Kind installed as a pinned Go tool | Its checksum is verified |
| E2E has its own kubeconfig, `bin/e2e.kubeconfig` | The suite runs `kubectl` against the current context, which could be a real cluster |
| `make test` skips only the package `test/e2e` (done in PR 2) | It used to skip every path containing `/e2e`, so the checkers' own tests would never run |
| `E2E_IMAGE` uses an existing image | Shards do not rebuild it |
| Shard and criterion labels on the existing specs | The expansion spec always runs, on `csi-delete` |
| Audit log and JSON report in `e2e-out/`, checked even when a spec fails | A failed run still leaves evidence, and the cluster is always deleted |

The diff also contains these, so nothing is left to write:

| Change | Where |
|---|---|
| The operator is deployed once, in `BeforeSuite`, into a namespace labeled `restricted`. `AfterSuite` removes it in the order PR 89 introduced | `e2e_suite_test.go` |
| Each spec gets its own namespace from `newNamespace`, which is deleted while the operator still runs | `helpers_test.go` |
| After a failure, the operator's logs, the Events, and all requests, PVCs, PVs, and Pods are saved to `E2E_OUT` | `helpers_test.go` |
| The cert-manager setup is gone. Nothing used it | `test/utils/utils.go` |
| The download of the Kind node image is tried three times, because Docker Hub failed once in the trial. Specs are never retried | `Makefile` |

It brings the `docker-buildx` and `release-files` targets of PR 11 along, which is
harmless. The diff was tried on `main` at `a9be88a` with PR 2's change to
`make test`: it applies and compiles. If PR 2's lint fixes conflict in
`test/e2e/`, take the version from the spike.

**Watch out for:**

- The `image` job must tag the image exactly as `E2E_IMAGE` names it.
- `utils.Run` changes the working directory, so every path passed to the suite must be absolute. A relative report path ended up in the wrong place.
- `auditcheck` fails if the operator created no PVC, because an empty log proves nothing. Add a shard to the `shards` list only once one of its specs creates a request. Start with `core` and `storage`, and add `install` if PR 89's specs are in it.
- Do not write `$(MAKE)` inside the `test-e2e` recipe. Make then runs the whole line even for `make -n`.
- `auditcheck` knows the default service account name. Change the constant if the install names change.
- The driver's snapshot parts were removed on purpose. Without the snapshot CRDs they would crash.

**Done when:** every listed shard runs on every PR, the expansion spec runs
instead of skipping, and a failing spec still leaves logs and no cluster.

## PR 4: coverage rule (CI-4)

1. Copy `test/e2e/coverage/`, including its starting list of gaps.
2. Copy the `report` job from the spike's `ci.yml`, and add it to `gate`.
3. Check the labels and gaps against this list. Only the uninstall specs from PR 89 still need a label:

   | Existing spec | Labels |
   |---|---|
   | Binds the PVC and becomes Ready | `core`, `AC-1`, `AC-5` |
   | Marker file across Pods | `core` |
   | Rejects an ordinary shrink | `core`, `AC-7` |
   | Expands a bound claim | `storage`, `AC-6`, `AC-8` |
   | Retains and detaches | `core`, `AC-10` |
   | Deletes the PVC | `core`, `AC-11` |
   | The two "Manager" specs, and PR 89's uninstall specs | `install` |

   ```text
   AC-2 CI-5
   AC-3 CI-5
   AC-4 CI-5
   AC-9 CI-5
   AC-12 step-11
   AC-13 step-12
   AC-14 CI-5
   ```

The checker fails on an uncovered criterion, a stale gap, a failed, pending, or
skipped spec, a mistyped label, and an empty report. The last one matters: Ginkgo
exits 0 when a label filter matches nothing.

**Done when:** deleting a line from the gaps file, or adding a `Skip`, fails `CI gate`.

## PR 5: marker policy (design item D-1)

**Approved by the owner on 2026-12-24.** It adds a cluster-wide object to every install.

1. Copy `config/policy/` and `test/e2e/policy_test.go` from `89d78d1`, and list `../policy` in `config/default/kustomization.yaml`. Kustomize prefixes both object names and the reference between them correctly.
2. Mark D-1 as resolved in `design.md` section 19, and describe the policy in `operational-safety.md` and the RBAC section.
3. Check that the copied spec covers this table. It uses a tenant who may patch PVCs and PVC status, but not delete PVCs or patch request status.

| Action by | Expected |
|---|---|
| Tenant sets `request-uid` with a patch | `Forbidden`, naming the policy |
| Tenant does the same through `/status` | `Forbidden`. This path is easy to miss |
| Tenant adds an unrelated annotation | Allowed |
| Administrator changes `request-uid` | Allowed, so damage can be repaired |
| Operator creates, expands, retains, and deletes | Works as before |

**Limits to document:** it covers updates only. Creating a PVC with a forged
marker stays possible, which risks only the creator's own new claim and keeps
backup restores working. A new policy needs a few seconds to take effect; the
trial waited 5.

## PRs 6–9: missing specs (CI-5)

One PR per shard. All use namespace-scoped names, `csi-delete` unless stated, and
a consumer Pod, because every class waits for the first consumer. "Seen" is what
the trial observed, so it is safe to assert.

E14, E17, and E20 belong to plan steps 10, 11, and 12. They are listed here
because the trial already worked out how to do them.

**`core`**

| ID | Labels | Steps | Seen |
|---|---|---|---|
| E04 | AC-9 | On a Ready request, change the class, then the volume mode, then the access mode, reverting each | `Degraded=True/ImmutableFieldChange` while `Ready=True`. PVC UID unchanged. Ready again after reverting |
| E05 | AC-3 | Create a PVC, then a request with the same name. Later delete the PVC | `PVCNameConflict` on both conditions, PVC UID unchanged. Ready about 25 s after the PVC is gone |
| E06 | AC-3, AC-4 | Delete the Pod and PVC of a Ready request. Then create a PVC with the same name | `PVCMissing`, and no new PVC. Then `OwnershipMismatch` |
| E07 | AC-5 | Remove the default-class annotation from `standard`. Create a request without a class. Make `csi-delete` the default | `Ready=False/Provisioning`, `Degraded=False`. Then the PVC gets the class, and the request becomes Ready |
| E12 | – | Apply `config/samples` and a Pod | Ready |

E07 changes the cluster's default class: mark it `Serial` and restore the
annotations in `DeferCleanup`. Do not lower the size in that spec, because a
decrease before binding is refused with `ShrinkNotSupported`.

**`storage`**

| ID | Labels | Steps | Seen |
|---|---|---|---|
| E14 | AC-7 | Ready at 2Gi, ask for 5Gi, then 3Gi. (E13 covers the growth from 1Gi to 2Gi.) | `Degraded=True/ResizeFailed`, `ControllerResizeInfeasible` on the PVC, capacity still 2Gi. Then capacity 3Gi and Ready |
| E15 | AC-6 | `csi-fixed`, ask for 2Gi | `ExpansionNotSupported` on both conditions, PVC still 1Gi |
| E16 | AC-6 | Without a Pod, grow from 1Gi to 2Gi. Then add the Pod | PVC stays at 1Gi with `Provisioning`. Then capacity 2Gi and Ready |
| E17 | AC-12 | All four combinations below. Delete the Pod, then the request | See the next table |
| E18 | D-9 | `volumeMode: Block`, Pod with `volumeDevices` | Ready, and `test -b` finds the device |
| E19 | D-9 | `ReadWriteOncePod` | Ready |

| Class reclaim policy | `onDelete` | PVC | PV |
|---|---|---|---|
| `Delete` | `Delete` | Gone | Gone |
| `Delete` | `Retain` | Bound | Bound |
| `Retain` | `Delete` | Gone | Released |
| `Retain` | `Retain` | Bound | Bound |

**`disruption`** (mark the whole container `Serial`)

| ID | Labels | Steps | Seen |
|---|---|---|---|
| E20 | AC-13 | Scale the operator to 0 during provisioning, resize, and finalization, then back | Not tried separately; E21 is the harder case |
| E21 | AC-2, AC-13 | Create 60 requests in the background. After 2 s, and again after 4 s, run `docker exec <node> pkill -9 -x manager` | 60 PVCs, no broken audit rule |
| E23 | AC-13 | Label it `nightly` instead of `disruption`, so PRs leave it out. The same as E21, but with `pkill -TERM -x kube-apiserver`. Retry creates that fail | All PVCs exist, no broken audit rule. The API server took up to a minute to return |

Prove that the failure hit work in progress: check that some, but not all, PVCs
existed when the process was killed, and that its process or restart count
changed. The first trial skipped this and passed without testing anything.

**`install`**

| ID | Labels | Steps | Seen |
|---|---|---|---|
| E25 | – | Port-forward the metrics Service and call it with no token, with an unprivileged token, and after binding `metrics-reader` | 401, 403, 200. The last took 30 s, because refusals are cached |
| E27 | AC-13 | Delete the operator Deployment. Grow one request and create another. Deploy again | Both converge |
| E29 | AC-14 | Read the rules of every Role and ClusterRole bound to the operator, and compare them with a reviewed file in `test/e2e/testdata/` | Not tried. Compare rules, not `kubectl auth can-i --list`, whose output also holds built-in permissions |

**Timeouts:** use 120 s for anything that waits on the operator, and 180 s for
E14 and E23. Recovery took about 40 s.

E10, E11, E22, E26, E28, and E30 belong to numbered plan steps. E10 must not
assert `Ready=False` during deletion until step 7: today it stays `True`.

**Done when:** each spec passes on 1.35, 1.36, and 1.37, and its criteria are
removed from the gaps file.

## PR 10: nightly (CI-6)

1. Copy `.github/workflows/nightly.yml` and `api/v1alpha1/validation_fuzz_test.go` from `89d78d1`.
2. Remove the `push` trigger marked "Trial only".
3. Check that E23 exists with the label `nightly`. It is in `test/e2e/disruption_test.go`.

| Job | Does |
|---|---|
| `image` | Builds amd64 and arm64, each on its own kind of runner |
| `e2e` | All five shards on 1.35, 1.36, and 1.37, and `core` on arm64. So `disruption` and `nightly` run three times each |
| `fuzz` | Fuzzes the size validation for five minutes. Keeps the input if it fails |
| `scan` | Scans the last release with Grype. Passes without scanning until a release exists |
| `notify` | On a failure on `main`, comments on the open issue titled `Nightly failed`, or creates it |

**Watch out for:** `ParseQuantity` in Kubernetes hangs on sizes such as
`1e2148483647`, before our validation runs. The fuzz test skips exponents of
three or more digits, which the CRD refuses anyway. Keep that. GitHub disables schedules after 60 days without repository
activity. Kind has no 1.38 image yet; add `KIND_NODE_1.38` when a Kind release has one.

**Done when:** a run started by hand passes, and a forced failure opens one issue and then reuses it.

## PR 11: release (CI-7, plan step 15)

1. Copy `.github/workflows/release.yml` and `hack/release/` from `89d78d1`. Do not copy `release-trial.yml`.
2. Check that the `docker-buildx` and `release-files` targets and the `PLATFORMS` line in the `Makefile` match the spike. PR 3 brought them. The old target hid failures: it exited 0 after a failed build.
3. Put `--platform=$BUILDPLATFORM` in the `Dockerfile`'s first `FROM`, so that arm64 is cross-compiled.
4. Add a `## [0.1.0-alpha.1]` section to `CHANGELOG.md`. The release notes come from it.

| Script | Does |
|---|---|
| `hack/release/preflight.sh <tag>` | Refuses a malformed tag, a tag that is not on `main`, a missing changelog section, and a breaking CRD change |
| `hack/release/notes.sh <tag>` | Prints the changelog section |
| `hack/release/try-install.sh <dir>` | Installs the release files on the current cluster and waits for the sample to be Ready |

`release.yml` runs on tags `v*`. `REPO` is `ghcr.io/mohamadar77/storage-request-operator`.

| Job | Does | Permissions beyond `contents: read` |
|---|---|---|
| `preflight` | Tag commit is on `main`, `CHANGELOG.md` has a section for the version, `crdify` against the last release (skip for the first) | – |
| `build` | `build-push-action` with `push-by-digest=true`, `provenance: mode=max`, `sbom: true`. Outputs the digest. No tag is created | `packages: write` |
| `test` | Pulls `REPO@digest` for each platform, saves it as the `image-<arch>` artifact, and calls `e2e.yml` with the nightly matrix. In the file these are two jobs, `image` and `test` | `packages: read` |
| `sign` | Grype scan, `cosign sign --yes REPO@digest`, `attest-build-provenance` with `push-to-registry: true` | `packages: write`, `id-token: write`, `attestations: write` |
| `user` | Verifies the signature, then installs the release files on a clean cluster and runs the sample | `packages: read` |
| `publish` | `environment: release`. `docker buildx imagetools create -t "$REPO:$VERSION" "$REPO@$DIGEST"`, checks that the digest is unchanged, then `gh release create` | `contents: write`, `packages: write` |

Release files are `crds.yaml` and `operator.yaml`, kept separate because of design
item D-3, and both refer to the image by digest.

Pinned actions: `docker/setup-buildx-action@f87e5991a6d7451dcb8d9637bfbc97413f497069`
(v4.4.1), `docker/build-push-action@c3c9e263c25d99ce0380d002d59b67737d91b0dc`
(v7.4.0), `docker/login-action@8aa5831fb8d48d8f76594c7ddde61ae58019f550` (v4.8.0),
`sigstore/cosign-installer@881c63bd87e38389154debd8331404ce7ca8a3ab` (v4.1.4),
`actions/attest-build-provenance@4d101475d8b20a2381f78447822ac1eab6504dd8`
(v4.2.2), `anchore/scan-action@11983a512817154c80a9db660c1a184be7513ed6` (v7.4.3).

**Watch out for:**

- A new GHCR package may start out private. The `user` job therefore copies the registry login to the Kind node, so that the cluster can pull the image.
- `create-storage-record: false` is set on purpose. The action's default needs one more permission.
- The signer that `cosign verify` expects contains the workflow's file name. Renaming `release.yml` breaks it.

**Done when:** `v0.1.0-alpha.1` is published, and a tag whose tests fail
publishes no version tag and no release.

## PR 12: rollback test (CI-8)

With two releases published: install the older one, create requests, upgrade,
create more, go back, and check that every request, PVC UID, and PV is unchanged.

## Still open

These cannot be settled before the work that creates them. None blocks PRs 1–10.

| Open | Why | What to do |
|---|---|---|
| Signing and attestation on GHCR | Testing it publishes to a public registry and a public log | `v0.1.0-alpha.1` is the test. If it fails, nothing has been published under a version tag |
| Kubernetes 1.38 in Kind | No node image exists | envtest covers 1.38 until then |
| Rollback | No release exists | PR 12 |

## Only the owner can do

- [ ] After PR 1: require `CI gate` on `main`.
- [ ] Now: turn on private vulnerability reporting, secret scanning, push protection, and Dependabot security updates.
- [x] Approve the marker policy (2026-12-24).
- [ ] Before PR 11: create the `release` environment with yourself as reviewer, and a rule that lets only you create `v*` tags.
- [ ] After the first release: check that the GHCR package is public.

## Evidence

Runs on the spike branch: [probes](https://github.com/mohamadar77/storage-request-operator/actions/runs/51444996954)
(at `0cdf083`), [PR 1](https://github.com/mohamadar77/storage-request-operator/actions/runs/51444997118),
and [PRs 3 and 4](https://github.com/mohamadar77/storage-request-operator/actions/runs/51448048413).
GitHub deletes logs after a while, so the results are repeated here.

| Run | Result |
|---|---|
| Probe 1 (policy, storage, deletion) on 1.35, 1.36, 1.37, and 1.37 arm64 | 28 of 28 checks on each |
| Probe 2 (failures in progress, other specs) on 1.35 and 1.37 | 25 of 25 checks on each |
| Existing suite on the CSI cluster | 8 of 8 specs, including expansion for the first time |
| Audit rules over all of these | 0 broken. A deliberate unsafe delete with the operator's token was caught |
| D-1 without the policy | Reproduced on all four clusters: the victim's PVC was deleted |
| PR 1 as described | `CI gate` was red when lint failed, and green after the fix |
| PRs 3 and 4 as described, without "still to write" | `core` ran 5 specs and `storage` 1, no broken audit rule, coverage and `CI gate` green |
| Unit and envtest suites with `-race`, updated modules, and Go 1.26.12 | Pass on 1.35, 1.36, 1.37, and 1.38 (1.37 without `-race`) |
| Release rehearsal | Two platforms, same digest before and after tagging |

Later runs at `89d78d1`, which has everything from PR 3 on in example form:

| Run | Result |
|---|---|
| [CI](https://github.com/mohamadar77/storage-request-operator/actions/runs/51555111718) | Green with four shards, in about 7 minutes |
| [Nightly](https://github.com/mohamadar77/storage-request-operator/actions/runs/51555111791) | All 16 E2E jobs green on 1.35, 1.36, 1.37, and arm64. Fuzzing found nothing. About 9.5 minutes |
| [Release trial](https://github.com/mohamadar77/storage-request-operator/actions/runs/51555111740) | Both platforms built, the release files installed on a clean cluster, the sample became Ready, and `docker-buildx` now fails when the build fails |
| [First nightly](https://github.com/mohamadar77/storage-request-operator/actions/runs/51553550998) | 15 of 16 green. Docker Hub refused a login while one job downloaded the node image. Hence the three tries |

### Timings

| Part | Time |
|---|---|
| Image build, amd64 | 20 s when no shipped code changed, otherwise 170–220 s |
| Cluster, driver, and operator ready | 55–80 s |
| Probe 1, including setup | 240–270 s |
| Probe 2, including setup and the nightly-only part | 445 s |
| PR 1, all jobs | About 5 minutes |
| PRs 3 and 4, all jobs | 6.6 minutes |

If the image build becomes the bottleneck, first try dropping `-a` from the
`go build` line in the `Dockerfile`.
