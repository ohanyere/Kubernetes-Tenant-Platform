# Namespace reconciliation

## Derived identity

A Tenant is cluster-scoped because it represents platform intent above any one
Namespace. Stage 3 deterministically maps `Tenant/<name>` to
`Namespace/<name>`; developers do not choose a second implementation name and
the Tenant API gains no `spec.namespace` field. A future status stage may expose
the result, but Stage 3 does not write Tenant status.

The controller creates each Namespace with these platform-owned labels:

- `app.kubernetes.io/managed-by: kubernetes-tenant-platform`
- `platform.example.io/tenant: <Tenant name>`
- `platform.example.io/team: <Tenant owner team>`
- `platform.example.io/environment: <Tenant environment>`

It also records `platform.example.io/tenant-uid: <Tenant UID>` as an annotation.
The manager marker, Tenant name, and immutable Tenant UID are ownership
identity. Team and environment are descriptive metadata that the controller
repairs when they drift. The UID prevents a newly created Tenant that reuses an
old name from silently taking over the old Tenant's Namespace.

An existing Namespace without matching ownership identity is a conflict. The
controller does not adopt it, overwrite its markers, or delete it. Silent
adoption could subject unrelated workloads and data to future quota, access,
network, and deletion policies. Stage 7 can later report this as a
`NamespaceReady=False` condition with reason `OwnershipConflict`.

## Convergence and metadata

For a missing Namespace, the controller creates it and lets Kubernetes assign
UID, resource version, timestamps, and status. An `AlreadyExists` create race is
resolved by fetching the winner and applying the same ownership checks.

For a matching Namespace, a merge patch repairs only the team and environment
labels. Unrelated labels and annotations remain intact. No patch is sent when
those values already match, so repeated reconciliation does not churn resource
versions. A terminating Namespace is reported as an error; the controller does
not recreate it early or interfere with namespace finalizers.

The explicit Namespace watch maps an event back to a cluster-scoped Tenant
request only when both the expected manager marker and Tenant-name label exist.
Full UID validation still occurs during reconciliation. This watch repairs
metadata drift and recreates a manually deleted managed Namespace while its
Tenant exists.

## Logical ownership without garbage collection

The Tenant logically owns its Namespace, but Stage 3 deliberately sets no
Kubernetes owner reference. Namespace deletion is destructive, and an owner
reference could let garbage collection delete it automatically with the Tenant.
The lifecycle is intentionally asymmetric:

```text
Tenant exists + Namespace missing -> create Namespace
Tenant deletion + retain -> leave Namespace untouched
Tenant deletion + delete + current UID approval -> guarded cleanup, Namespace last
```

Stage 8 permits Namespace deletion only for `deletionPolicy: delete` with
current-UID approval, after a complete ownership preflight and after managed
children are absent. Retain remains the default. See
[Guarded Tenant deletion](tenant-deletion.md).

At Stage 3 the Namespace also has no platform ResourceQuota, LimitRange,
tenant-specific ServiceAccount or RBAC, or NetworkPolicy. Those capabilities
belong to later stages, so Namespace existence must not be described as full
Tenant readiness.
