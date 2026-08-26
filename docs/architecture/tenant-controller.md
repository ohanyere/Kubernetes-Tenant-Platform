# Tenant controller

## API contract and operational meaning

The Tenant CRD and Go API types define what a Tenant is. The controller defines
what that desired state means operationally. Stage 1 taught the Kubernetes API
to store and validate `platform.example.io/v1alpha1` Tenant resources. Stage 2
adds a process that watches them. Stage 3 will add the first concrete outcome:
Namespace reconciliation.

Stage 2 is deliberately observation-only. It creates no child resources, writes
no status, annotations, or finalizers, and emits no Kubernetes Events. Repeated
reconciliation is therefore naturally idempotent and cannot falsely report a
Tenant as ready before anything has been provisioned.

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

The controller is event driven; it does not poll every few seconds. A reconcile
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

The compare and converge steps are intentionally empty in Stage 2. When a
Tenant exists, the controller records bounded structured fields (`tenant`,
`team`, `environment`, `resourceProfile`, `networkProfile`, and
`accessProfile`) and returns success with no forced requeue.

`NotFound` is also success. A queued object may be deleted before its current
state is fetched, and retrying an object that no longer exists is unnecessary.
Other API errors are returned so controller-runtime can apply its rate-limited
queue retry and backoff. The reconciler contains no manual retry loop and no
periodic `RequeueAfter`.

## Level-based reconciliation

A Kubernetes controller is a level-based convergence loop, not an action
handler. The wrong model is “a Created event means run CreateNamespace once.”
The useful model is “this Tenant currently declares this desired state; observe
reality and make it converge.” Later stages can therefore recover from drift,
retries, manager restarts, duplicate events, and event reordering. Stage 2
establishes this loop without prematurely implementing those resources.
