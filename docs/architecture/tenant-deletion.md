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

## Finalization algorithm

Normal reconciliation installs the single
`platform.example.io/tenant-protection` finalizer idempotently before relying on
lifecycle protection. Kubernetes metadata patch permission is limited to the
Tenant resource; controller tests protect spec from mutation.

Approved finalization first reads every deterministic resource: Namespace,
ResourceQuota, LimitRange, Role, RoleBinding, and four NetworkPolicies. Every
resource that exists must carry the platform marker, Tenant name, and current
Tenant UID. One conflict or API read failure blocks all deletion, preventing
partial cleanup before discovery of an unrelated object.

After preflight, namespaced children are deleted first. A later reconciliation
verifies their absence before requesting Namespace deletion. The finalizer
remains until the Namespace is absent, then it is removed. Missing resources are
successful progress, making every step restart-safe and idempotent.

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
