# Reconciliation hardening

The Tenant controller is a level-based convergence loop, not a provisioning
workflow executed once. Every request reads current intent and actual state,
then changes only managed fields that differ. A fully converged Tenant therefore
causes zero Kubernetes writes, including zero status and finalizer writes.

This matters at enterprise scale. With thousands of Tenants, harmless watch
events would create substantial API-server load if each request rewrote status
and several children. Stage 9 establishes zero writes as a test invariant; it
does not claim a measured throughput result.

## Read and race model

Normal convergence uses the controller-runtime cached client. Cached reads and
child watches provide scalable, event-driven recovery without a periodic global
requeue. The workqueue coalesces duplicate keys, so the controller adds no custom
debouncing. Healthy reconciliation returns without `RequeueAfter`.

Destructive deletion is different. Its all-or-nothing preflight reads every
deterministic child through the manager's uncached `APIReader`. A stale cache
could otherwise report that an object still belongs to a Tenant after an
administrator changed or replaced it. Tests may supply the same fake client as
both client and reader because fake clients have no cache boundary.

Create follows get, create, and—on `AlreadyExists`—refetch plus ownership
validation. `AlreadyExists` is never success by itself. Patch or update
`Conflict`, a child disappearing before patch, and transient API-server failures
are returned to controller-runtime; there are no nested retries, sleeps, or
background goroutines.

Deletion uses the fresh objects obtained by preflight. Every delete carries the
observed object UID as a Kubernetes delete precondition when a UID is available.
This protects a same-name replacement from deletion based only on its name.
Preflight cannot form a multi-object transaction, so races still surface as API
errors and retry from a completely new preflight.

## Ownership and recovery

One helper classifies Namespace, ResourceQuota, LimitRange, Role, RoleBinding,
and NetworkPolicy identity:

- `Owned`: manager marker, Tenant name, and Tenant UID all match.
- `Unmanaged`: all required platform ownership markers are absent.
- `Conflict`: platform-looking metadata is incomplete or points elsewhere.

Neither unmanaged nor conflicting objects are adopted. Status maps the typed
error to `OwnershipConflict`; deletion reports `DeletionBlocked` while retaining
the underlying error. Tenant and every managed child kind are watched. The
mapper requires the platform manager marker and a Tenant name, while strong
ownership validation still happens in Reconcile.

Permanent conflicts return an error after a semantic status update, using the
standard rate-limited queue rather than a forced or hot requeue. This also
recovers if an actor corrects state without producing a usable managed-child
mapping event.

## Restart and partial progress

No lifecycle step exists only in memory. After restart, work is inferred from
the Tenant, deletion timestamp, finalizer, UID approval, ownership metadata,
status, and children. Correct resources remain untouched while a missing or
drifted later resource converges, including partial capacity, access, and network
profile transitions.

Deletion is selected immediately after fetching the Tenant, before normal
provisioning. Retain and delete finalization never recreate missing children.
Approved deletion preflights the complete set, deletes namespaced children,
deletes the Namespace last, waits for Namespace absence with a bounded
`RequeueAfter`, and only then removes the finalizer. Repeated approval waits and
blocked status reports become write-free after semantic status convergence.

Finalizer metadata and status use separate authorization. Finalizer updates
modify only `metadata.finalizers` on the fetched Tenant and use the narrow
`tenants/finalizers` rule. Status uses `Status().Patch`. Tests snapshot the spec
so reconciliation cannot silently change user intent.

Operational outcomes remain small: transient infrastructure failures return an
error; ownership conflicts report Degraded and return an error; approval waits
report Terminating and return success; Namespace termination uses a bounded
requeue; converged work returns success without forced requeue.
