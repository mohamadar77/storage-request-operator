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
