# Tenant controller

## API contract and operational meaning

The Tenant CRD and Go API types define what a Tenant is. The controller defines
what that desired state means operationally. Stage 1 taught the Kubernetes API
to store and validate `platform.example.io/v1alpha1` Tenant resources. Stage 2
adds a process that watches them. Stage 3 added Namespace reconciliation and
Stage 4 adds centrally governed ResourceQuota and LimitRange convergence.

Stage 2 was deliberately observation-only. Stage 3 adds Namespace convergence
while still writing no Tenant status, annotations, finalizers, owner references,
or Kubernetes Events. See [Namespace reconciliation](namespace-reconciliation.md)
for its ownership and deletion-safety contract.

## Watch and queue model

```text
Developer or API applies Tenant
              |
              v
Kubernetes API server
              |
              v
controller-runtime cache/watch
              |
              v
rate-limited work queue
              |
              v
TenantReconciler.Reconcile()
```

The controller is event driven; it does not poll healthy Tenants. A reconcile
request contains object identity, not an authoritative copy of the watch event.
For the cluster-scoped Tenant `payments-production`, that identity is:

```text
Namespace: ""
Name:      "payments-production"
```

The reconciler fetches the current object because it may have changed or been
deleted between event creation and queue processing. It never invents a
namespace for the cluster-scoped request.

## Reconcile contract

Each invocation performs one bounded attempt:

```text
event -> queue -> request -> read desired object -> compare -> converge
```

When a Tenant exists, the controller records bounded structured fields (`tenant`,
`team`, `environment`, `resourceProfile`, `networkProfile`, and
`accessProfile`), converges its derived Namespace, and returns with no forced
requeue.

`NotFound` is also success. A queued object may be deleted before its current
state is fetched, and retrying an object that no longer exists is unnecessary.
Other API errors are returned so controller-runtime can apply its rate-limited
queue retry and backoff. The reconciler contains no manual retry loop. The only
bounded `RequeueAfter` is the asynchronous wait for an approved Namespace to
finish terminating.

## Level-based reconciliation

A Kubernetes controller is a level-based convergence loop, not an action
handler. The wrong model is “a Created event means run CreateNamespace once.”
The useful model is “this Tenant currently declares this desired state; observe
reality and make it converge.” Reconcile may execute repeatedly because events
are duplicated, coalesced, or reordered; it is never a one-time provisioning
workflow. The controller can therefore recover from drift, retries, manager
restarts, duplicate events, and event reordering. Stage 3 first applies this
model to Namespace existence and platform-owned metadata.

Stage 9 requires a fully converged request to perform zero writes. See
[Reconciliation hardening](reconciliation-hardening.md) for cached and strong
read boundaries, race handling, partial progress, and termination precedence.

Stage 13 runs three manager processes behind one Lease. Controller-runtime starts
this controller only on the elected manager; followers continue serving the
webhook and process endpoints. Leader transitions reuse this unchanged,
idempotent reconciliation contract. See [Operator high availability](operator-high-availability.md).
# GitOps boundary

The controller is intentionally unaware of GitHub, Pull Requests, repository
paths, and Argo CD. It consumes Tenant CRs and remains the sole owner of generated
Namespace, capacity, access, security, and network objects. Git and Argo own only
delivery of Tenant.spec; Kubernetes status remains controller/runtime output.
