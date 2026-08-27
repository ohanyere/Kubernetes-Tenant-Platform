# Guarded Tenant deletion

Tenant deletion is a destructive control-plane operation. Stage 8 uses two
independent safeguards: `spec.deletionPolicy` and approval bound to the current
Tenant UID.

## Policy and approval

`deletionPolicy` is mutable and accepts `retain` or `delete`. Its API-server
default is `retain`. An omitted Git manifest, accidental API deletion, or user
mistake must not silently destroy a Namespace in a platform serving thousands
of engineers.

Retain removes the protection finalizer and deliberately leaves the Namespace
and all managed resources in place. Their ownership annotations keep the
deleted Tenant UID. A later Tenant with the same name therefore encounters an
ownership conflict and cannot silently adopt retained infrastructure.

Delete additionally requires:

```yaml
platform.example.io/deletion-approved-uid: "<current Tenant metadata.uid>"
```

A boolean is insufficient. UID binding prevents approval for a deleted object
from authorizing a new Tenant that reuses its name. Missing and mismatched
approval both block deletion without a rate-limited reconciliation error. An
annotation change triggers another reconciliation.

The controlled workflow is: select `delete`, review consequences, write the
current UID approval, and only then request deletion. UI and Platform API
support remain future work.

## Delete admission gate

A validating admission webhook now fails fast on Tenant DELETE requests. Retain
deletion is admitted without approval. Delete policy is admitted only when the
approval annotation exactly matches the persisted Tenant UID; missing, empty,
stale, and wrong-UID approvals are rejected before `deletionTimestamp` is set.

```text
write UID approval -> DELETE request -> validating webhook -> deletionTimestamp
-> finalizer -> fresh ownership preflight -> UID-protected cleanup
```

This webhook only admits or rejects the API request. It performs no cleanup and
makes no API calls. The controller repeats the same approval check as an
authoritative defense, then preserves the Stage 9 fresh-read preflight,
Namespace-last ordering, and UID delete preconditions.

## Finalization algorithm

Normal reconciliation installs the single
`platform.example.io/tenant-protection` finalizer idempotently before relying on
lifecycle protection. Kubernetes metadata patch permission is limited to the
Tenant resource; controller tests protect spec from mutation.

Approved finalization first reads every deterministic resource through the
manager's uncached API reader: Namespace,
ResourceQuota, LimitRange, Role, RoleBinding, and four NetworkPolicies. Every
resource that exists must carry the platform marker, Tenant name, and current
Tenant UID. One conflict or API read failure blocks all deletion, preventing
partial cleanup before discovery of an unrelated object.

The fresh objects from preflight are also used for deletion. Delete requests
carry their observed UID as a precondition, so an object removed and recreated
under the same name is not intentionally deleted as the preflight object.
Preconditions are not a cross-resource transaction: a race returns an API error
and the next attempt performs the complete fresh preflight again.

After preflight, namespaced children are deleted first. A later reconciliation
verifies their absence before requesting Namespace deletion. The finalizer
remains until the Namespace is absent, then it is removed. Missing resources are
successful progress, making every step restart-safe and idempotent.

The deletion path runs immediately after the Tenant read and before normal
convergence. Consequently neither retain nor destructive finalization recreates
a missing child. Namespace termination is the only lifecycle polling case and
uses a bounded requeue.

Finalizer changes use update authorization on the narrow
`tenants/finalizers` resource. Root Tenant access remains read-only and status
continues to use its separate patch permission. The controller changes only the
finalizer list during a finalizer update and never changes Tenant spec.

## Status

During deletion, phase is `Terminating` and the existing `Ready` condition is
false; no sixth condition is added. Reasons are `DeletionApprovalRequired`,
`DeletionInProgress`, `ResourcesRetained`, and `DeletionBlocked`. Existing
component conditions remain bounded observations of the last convergence.

## Known boundary

A controller-added finalizer cannot protect a Tenant created and deleted before
the controller observes it. Future admission or the governed Platform API must
close that race. Stage 8 adds no webhook, force-delete path, Events, snapshots,
backups, workload draining, or automatic adoption.
