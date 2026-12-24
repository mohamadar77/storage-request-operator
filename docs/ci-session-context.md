# Session context for the next agent

Snapshot of 2026-12-24. Read this first, then follow [`ci-handoff.md`](ci-handoff.md) step by step.

## State

| Item | State |
|---|---|
| Design ([`ci-architecture.md`](ci-architecture.md)) | Merged in PR 90 |
| Uninstall guard, needed by handoff PR 3 | Merged in PR 89 |
| Handoff and this page | PR 91; tracked in issue 92 |
| Marker policy (D-1) | Approved by the owner, not shipped |
| Handoff PRs 1 to 12 | None started on `main` |

**Next:** handoff PR 1. The owner has not yet said to start it.

## Reference code

Branch `spike/ci-harness`, not for merge. Three commits matter:

| Commit | Contains | Confidence |
|---|---|---|
| `09c1238` | Everything the handoff tells you to copy | Ran green in CI |
| `5fa7f0d` | The code below, on top of `main` with PR 89 | Ran green in CI once: all five shards, coverage, and `CI gate` ([run](https://github.com/mohamadar77/storage-request-operator/actions/runs/51455146159)) |
| `fdbf6de` | A fix to the fuzz test only | Fuzzed locally for 30 s, no failure |

| File in `5fa7f0d` | Use it in | Design |
|---|---|---|
| `test/e2e/e2e_suite_test.go` | PR 3 | Deploys the operator once in `BeforeSuite`, removes it in `AfterSuite`. No cert-manager |
| `test/e2e/helpers_test.go` | PR 3 | `newNamespace` gives each spec its own namespace and deletes it while the operator still runs, because only the operator removes finalizers. `ReportAfterEach` saves logs and objects to `E2E_OUT` |
| `test/e2e/ownership_test.go` | PR 6 | E05. Pattern for `core` specs |
| `test/e2e/resize_test.go` | PR 7 | E14. Pattern for `storage` specs |
| `test/e2e/disruption_test.go` | PRs 8 and 10 | E21 and E23. Creates 60 requests in the background and kills a process once the first claim exists. E21 also fails if all claims already existed |
| `config/policy/`, `config/default/kustomization.yaml`, `test/e2e/policy_test.go` | PR 5 | The policy as part of the install, and its spec |
| `api/v1alpha1/validation_fuzz_test.go` | PR 10 | Fuzz test; take it from `fdbf6de` |

To write another spec: make a namespace with `newNamespace`, apply manifests,
wait with `eventually` or `eventuallyReady`, and set one shard label plus the
`AC-n` labels. The steps and expected values are in the handoff's tables.

## Known problems

- **`ParseQuantity` in Kubernetes hangs on some sizes**, such as `1e2148483647`. The time goes there, before our validation runs, so it is not a bug in `validation.go`. The CRD rule limits exponents to two digits. The fuzz test skips longer ones; keep that skip.
- Linting `5fa7f0d` with the `e2e` tag still reports the word `get` repeated (`goconst`) and one overlong line in `e2e_test.go`. That line is inside a raw string, so it cannot simply be split.
- `nightly.yml` and `release.yml` are not written. The handoff specifies their jobs, permissions, and pinned actions.

## Rules the owner set

- Branch, commit, push, open a PR, review it, then tell the owner. Only the owner merges.
- Sign off commits, use the author of the existing commits, and add no `Co-Authored-By` line.
- Review fixes for a merged PR go into a new PR.
- E2E runs only on a disposable Kind cluster.
