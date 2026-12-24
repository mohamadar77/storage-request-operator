# CI and release architecture

- **Status:** Merged design (2026-12-23), tried out on Kind clusters, not built yet
- **How to build it:** [`ci-handoff.md`](ci-handoff.md)
- **Reviewed at:** `4ba8152` (`main`)
- **Contract:** [`design.md`](design.md) v1.1 stays authoritative. This page decides how we prove it
- **Work items:** the CI track in [`next-steps-plan.md`](next-steps-plan.md#ci-track)

"AC-n" means the nth acceptance criterion in design section 12.4.

## Summary

1. **One required check.** A single `ci.yml` ends in a job named `CI gate`, and `main` requires only that.
2. **Full E2E on every PR**, split into four shards that each get their own Kind cluster and a real CSI driver.
3. **Coverage is measured by acceptance criterion, not by lines.** A criterion without a passing spec fails the build, and so does a skipped spec.
4. **The API server's audit log is checked after every shard**, so safety rules are tested against what the operator did, not only against the end state.
5. **Releases ship the exact image that was tested.** Build once, test by digest, then sign and publish that digest.

## Where CI stands today

| Finding | Evidence | Effect |
|---|---|---|
| All three jobs are named `Run on Ubuntu` | PR 86 lists six checks with that one name | GitHub cannot tell them apart, so none can be reliably required |
| `main` requires no checks | Branch protection has an empty check list | A red PR can merge |
| Expansion has never run in CI | "Ran 7 of 8 Specs", 1 skipped, on a green run | A green build hides an untested feature |
| 9 of the 14 behavioral criteria have no passing E2E spec | [Coverage table](#e2e-coverage) | AC-2, 3, 4, 6, 8, 9, 12, 13, and 14 rest on envtest alone |
| The suite runs under Go's default 10-minute limit | Failed runs end in `panic: test timed out after 10m0s` | A larger suite would be killed, and cleanup never runs |
| CI tests a different Go than it ships | `go.mod` gives CI Go 1.26.0; the image uses the floating `golang:1.26` | `govulncheck` reports 46 reachable vulnerabilities on 1.26.0 and 10 on 1.26.12 |
| The image is rebuilt inside the suite | 122 s of a 5-minute job | Four shards would pay it four times |
| `make docker-buildx` ignores a failed build | The recipe line starts with `-` | A release job using it would pass without pushing an image |
| The `kind` binary is installed without a checksum | `test-e2e.yml` | An altered download would run in CI |

The 10 vulnerabilities left on Go 1.26.12 are in `golang.org/x/net`, gRPC, and
OpenTelemetry, all indirect dependencies.

## Pipeline

```mermaid
flowchart LR
    subgraph PR["ci.yml: pull request, push to main"]
        changes --> verify & unit["unit ×4 versions"] & vuln & image
        image --> e2e["e2e ×4 shards"]
        e2e --> report["coverage report"]
        verify & unit & vuln & report --> gate["CI gate"]
    end
    subgraph Night["nightly.yml"]
        matrix["shards × versions, arm64, fuzz, rescan"] --> issue["tracking issue on failure"]
    end
    subgraph Rel["release.yml: tag v*"]
        preflight --> build["build candidate"] --> full["full matrix on that digest"]
        full --> sign --> user["install as a user would"] --> approve["owner approval"] --> publish
    end
```

| Workflow | Runs on | Purpose |
|---|---|---|
| `ci.yml` | Pull requests, pushes to `main` | Decide whether a change may merge |
| `e2e.yml` | Called by the other workflows, or by hand | The only definition of an E2E run: shard, Kubernetes version, image |
| `nightly.yml` | Schedule, or by hand | Every supported version, arm64, fuzzing, and a rescan of the last release |
| `scale.yml` | Weekly, or by hand | Load and soak tests (plan step 19) |
| `release.yml` | Tag `v*` | Build, prove, sign, and publish |

Workflows only call `make` targets, so any job can be reproduced locally, for
example with `make test-e2e SHARD=storage K8S_VERSION=1.37`.

### Pull request jobs

| Job | Blocks on |
|---|---|
| `changes` | Nothing. It marks Markdown-only changes, which skip everything except `verify`. Anything unrecognized counts as code |
| `verify` | Stale generated files, `go mod tidy`, lint including the `e2e` build tag, `actionlint`, `shellcheck`, every Kustomize overlay rendering, and breaking CRD changes (`crdify`) |
| `unit` | Unit and envtest suites with `-race`, on Kubernetes 1.35, 1.36, 1.37, and 1.38 |
| `vuln` | `govulncheck` findings the code can reach, and vulnerable or badly licensed new dependencies |
| `image` | The image building once. Later jobs reuse it |
| `e2e` | Any failed or skipped spec in any of the four shards, on the newest version Kind supports |
| `report` | An acceptance criterion with no passing spec |
| `CI gate` | Any job above not succeeding |

- GitHub counts a skipped job as passing. `CI gate` therefore always runs, and accepts a skip only for a Markdown-only change.
- A new push cancels the older run of the same PR, never a run on `main`.
- **Target:** 15 minutes from push to result. Each shard gets at most 10.
- A PR uses about 14 jobs, against a limit of 20 at once on the free plan. Grouping Dependabot updates (plan step 2) matters more once this lands.
- A merge queue would help but is only offered to organization-owned repositories. Keep "require branches to be up to date" on instead.

### Version coverage

| | Pull request | Nightly and release |
|---|---|---|
| envtest | 1.35, 1.36, 1.37, 1.38 | Same |
| Kind | 1.37 | 1.35, 1.36, 1.37 |
| Architecture | amd64 | amd64, plus the `core` shard on arm64 |

**Rule:** support the minor versions Kubernetes itself supports. Today that is
1.35 to 1.38; 1.34 no longer gets patches. Kubernetes 1.38 came out on 2026-12-16
and Kind has no pinned image for it yet, so it is covered by envtest until then.

### Release

1. **Preflight.** The tag is on `main`, the changelog has a section for it, and the CRD does not break the last release.
2. **Build** a candidate for amd64 and arm64, with provenance and an SBOM. The Makefile also lists s390x and ppc64le, which no job here can test, so they are not shipped.
3. **Test** that digest with the full matrix. A stale or disabled nightly therefore cannot let a release through.
4. **Sign** the digest. Signing comes after testing, so a signature means "tested".
5. **Install as a user would,** from the published files on a clean cluster, and verify the signature first.
6. **Approve.** The owner approves in a protected `release` environment.
7. **Publish.** The version tag is added to the same digest. Nothing is rebuilt.

## E2E design

### Shards

| Shard | Covers | Why it is separate |
|---|---|---|
| `core` | Lifecycle, conflicts, status, deletion | Fast, and safe to share a cluster |
| `storage` | Expansion, recovery, reclaim policies, volume modes | Needs driver-specific classes and failure injection |
| `disruption` | Restarts, crashes, failover, API server outage | Breaks the operator for every other spec |
| `install` | Install, uninstall, upgrade, permissions, metrics | Adds and removes the CRD and operator |

### Cluster

- `kind` is installed as a pinned Go module, like the other tools in the Makefile, so its checksum is verified.
- Node, driver, and fixture images are pinned by digest and loaded before the specs start.
- **CSI driver:** `csi-driver-host-path`. Its manifests are copied into the repository, because the upstream script downloads RBAC files while it runs.
- **StorageClasses:** `csi-delete`, `csi-retain`, and `csi-fixed` (expansion not allowed). Kind's own class stays the default.
- **Failed resizes on demand:** the driver runs with `--max-volume-size=3Gi`. Asking for more returns `OutOfRange`, which the resizer reports as a terminal failure. That is what recovery (AC-7) needs.
- cert-manager is no longer installed. Nothing uses it yet.

### Audit-log checks

End-state checks miss a wrong action that is later corrected. Kind can record
every API request, so after each shard a small Go program reads the log and fails if:

| Rule | Protects |
|---|---|
| A PVC was created before its request had the finalizer | AC-2 |
| More than one PVC was created for one request UID | AC-1, AC-4 |
| The operator wrote to a PVC that did not carry the request's UID | AC-3 |
| A PVC resize was sent with a target at or below the actual capacity | AC-7 |
| A PVC delete had no UID precondition, or its request was set to `Retain` | AC-10, AC-11 |
| The operator touched PVs, Pods, Nodes, or Secrets, or was always denied something by RBAC | AC-14 |

A single refusal is not a failure: right after an install or an API server
restart, valid calls are refused for a moment. Only a call that is never allowed
shows a missing permission.

This matters most in the `disruption` shard, where it checks every step taken
during a crash and not only where things ended up.

### Rules for specs

- **Labels.** Every spec carries its criteria, for example `Label("storage", "AC-6")`. The `report` job reads the results of all shards.
- **Known gaps are listed in a file** with the plan step that closes each one. The list may only shrink.
- **No skips.** A spec that calls `Skip` fails the build. Specs left out by a shard filter do not count; Ginkgo reports the two differently.
- **No automatic retries.** An intermittent failure in a data-safety spec is treated as a bug. Nightly repeats the `disruption` shard three times to find them.
- **Time limits nest:** Ginkgo 20 minutes, `go test` 25, the job 30. Ginkgo stops first, so logs are still collected.
- **On failure,** keep the audit log, operator logs, Events, and all requests, PVCs, and PVs for 14 days. The cluster is always deleted.

## E2E coverage

| ID | Spec | Proves | Today | Work item |
|---|---|---|---|---|
| | **core** | | | |
| E01 | Create, bind, `Ready=True`, status filled in | AC-1, AC-5 | In CI | – |
| E02 | Marker file survives Pod replacement | §12.3 item 3 | In CI | – |
| E03 | Ordinary shrink refused | AC-7 | In CI | – |
| E04 | Changed class, access mode, or volume mode refused; same claim kept | AC-9 | Missing | CI-5 |
| E05 | Same-name foreign claim left alone; request recovers when it goes | AC-3 | Missing | CI-5 |
| E06 | Claim deleted or replaced behind the operator: reported, never recreated or adopted | AC-3, AC-4 | Missing | CI-5 |
| E07 | `Pending` reported; a default class assigned later is accepted | AC-5 | Missing | CI-5 |
| E08 | `Retain` keeps and detaches the claim | AC-10 | In CI | – |
| E09 | `Delete` removes the claim | AC-11 | In CI | – |
| E10 | `Delete` waits while a Pod uses the claim | AC-11 | Missing | Step 11 |
| E11 | Quota refusal reported, then recovers | Step 6 | Missing | Step 11 |
| E12 | The shipped sample becomes `Ready` | – | Missing | CI-5 |
| | **storage** | | | |
| E13 | Expansion converges; not `Ready` until it does | AC-6, AC-8 | Always skipped | Step 10 |
| E14 | Failed expansion recovers with a lower target | AC-7 | Missing | Step 10 |
| E15 | Class that forbids expansion is respected | AC-6 | Missing | CI-5 |
| E16 | Growth requested before binding is applied after it | AC-6 | Missing | CI-5 |
| E17 | Both deletion policies against both reclaim policies | AC-12 | Missing | Step 11 |
| E18 | `Block` volume | D-9 | Missing | CI-5 |
| E19 | `ReadWriteOncePod` | D-9 | Missing | CI-5 |
| | **disruption** | | | |
| E20 | Operator stopped during provisioning, resize, and finalization | AC-13 | Missing | Step 12 |
| E21 | Operator killed repeatedly during a burst of requests | AC-2, AC-13 | Missing | CI-5 |
| E22 | Leader killed with two replicas | AC-13 | Missing | Step 17 |
| E23 | API server restarted mid-work (nightly only) | AC-13 | Missing | CI-5 |
| | **install** | | | |
| E24 | Runs under `restricted` Pod Security | – | In CI | – |
| E25 | Metrics served to an authorized caller, refused to others | – | Refusal missing | CI-5 |
| E26 | Uninstall refuses while requests exist | Step 3 | PR 89 | Step 3 |
| E27 | Operator removed and reinstalled; existing requests resume | AC-13 | Missing | CI-5 |
| E28 | Namespaced install without cluster-wide list or watch | AC-14 | Missing | Step 13 |
| E29 | The operator's permissions match a reviewed list | AC-14 | Missing | CI-5 |
| E30 | Upgrade from the previous release with live requests | D-2 | Missing | Step 23 |
| E31 | Roll back to the previous release | D-2 | Missing | CI-8 |

"D-n" is an open design item in [design section 19](design.md#19-open-design-items-for-v12).

**What Kind cannot prove:** `ReadWriteMany` or `ReadOnlyMany` across nodes, zone
topology, a cloud provider's CSI driver, and OpenShift. Those need a real cluster.
Until one is tested, the support matrix must say "accepted, not verified".

## Supply chain and permissions

- **Every action is pinned to a full commit SHA**, as today, and the repository setting enforces it. Tags can be moved: in March 2026 attackers [replaced the tags of `trivy-action`](https://github.com/aquasecurity/trivy/security/advisories/GHSA-69fq-xp46-6x23) with malicious code.
- **Workflows start with no permissions.** Only the release build may write packages and attestations, and only the publish job may write releases.
- **PRs from forks use `pull_request`**, never `pull_request_target`, and no PR job needs a secret.
- **One Go version everywhere:** a `toolchain` line in `go.mod`, and the same version in the image, pinned by digest.
- **Tools:** `govulncheck` blocks merges because it reports only reachable code. Syft writes the SBOM and Grype scans the image, at release and nightly. Cosign signs without stored keys.
- **Target:** SLSA Build Level 2, which GitHub's artifact attestations provide.

## Repository settings (owner)

These cannot be changed by a PR. All were checked on 2026-12-23.

| Setting | Today | Change to |
|---|---|---|
| Required checks on `main` | None | `CI gate`, once CI-1 has merged |
| Private vulnerability reporting | Off, although `SECURITY.md` sends reporters there | On |
| Secret scanning and push protection | Off | On |
| Dependabot security updates | Off | On |
| CodeQL default setup | Not configured | On, for Go and Actions |
| Require actions pinned to a SHA | Off | On |
| `release` environment and `v*` tag rule | None | Owner approval; only the owner may create release tags |

## Verified, and still open

The parts that rested on reading source code have since been run on Kind 1.35,
1.36, and 1.37: failed-resize injection and recovery, the audit-log checks, and
the CSI driver on arm64 (1.37 only). A trial with two shards took 6.6 minutes.
[`ci-handoff.md`](ci-handoff.md#evidence) has the results.

Still open until the work that creates them: signing on GitHub Container Registry
(first alpha release), Kubernetes 1.38 in Kind (no image yet), and rollback (needs
two releases).
