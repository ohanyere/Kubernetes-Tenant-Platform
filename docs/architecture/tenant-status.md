# Tenant status contract

`Tenant.status` is the controller-owned answer to “did the control plane
reconcile this Tenant's desired state?” Developers submit `spec`; they never
submit status through the self-service interface.

## Generations and stale status

`status.observedGeneration` is the latest Tenant generation the controller
attempted, whether that attempt succeeded or failed. Every condition also
carries that generation. If `metadata.generation` is newer than either value,
the observation is stale. A UI should show “Reconciling latest changes” even
when an older `Ready=True` remains visible. Child drift does not change the
Tenant generation; child watches still repair drift and report that generation.

## Capability conditions

Status contains exactly five stable conditions, in this order:

- `NamespaceReady`: the Tenant-owned Namespace exists and is reconciled.
- `CapacityReady`: `ResourceQuota/tenant-capacity` and
  `LimitRange/tenant-defaults` are reconciled.
- `AccessReady`: `Role/tenant-access` and
  `RoleBinding/tenant-team-access` are reconciled.
- `NetworkReady`: all four platform NetworkPolicies are reconciled.
- `Ready`: every preceding capability is `True` for the observed generation.

These are platform capabilities, not one condition per child object. The set
remains bounded at five conditions even across thousands of Tenants, limiting
object size, watch traffic, and status writes. Kubernetes resources and logs
provide lower-level detail.

`True` means the capability converged. `False` means it was evaluated and
failed, including an ownership conflict. `Unknown` means an earlier dependency
prevented evaluation. Reconciliation follows Namespace, Capacity, Access, then
Network; a failure marks that capability `False`, later capabilities `Unknown`,
and aggregate `Ready=False`.

Reasons are bounded: `Reconciled`, `OwnershipConflict`, `ReconcileError`,
`DependencyNotReady`, `ComponentsReady`, and `ComponentsNotReady`. Messages do
not expose raw errors. `LastTransitionTime` changes when condition status
changes, not on an unchanged reconciliation. Conditions are current state, not
an append-only history.

## Phase and recovery

`Ready` is used only when aggregate `Ready=True`. A current-generation failure
produces `Degraded`; controller-runtime still retries, and success transitions
the failed capability and aggregate condition to `True`. `Pending` is the
unobserved initial state. `Provisioning` is reserved for future non-error
asynchronous convergence and is not faked with an extra write. `Terminating`
reports Stage 8's guarded retain, approval-blocked, preflight-blocked, or
destructive lifecycle. See [Guarded Tenant deletion](tenant-deletion.md).

`status.namespace` is set only after Namespace ownership succeeds. It remains
empty when an unrelated Namespace blocks reconciliation.

## Consumers and operational signals

A future detail view can present Namespace, Capacity, Access, and Networking
readiness plus desired and observed generations. The Platform API must translate
`Tenant.status`; it must not list children and recreate readiness logic.

Status is not monitoring or audit history. Future metrics report operator
latency, retries, and health. Future events and audit facilities record history.
Status remains a small current-state contract patched only when it changes.
