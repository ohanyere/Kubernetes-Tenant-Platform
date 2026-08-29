# ADR-0007: Use Lease-based leader election for controller-manager HA

## Status

Accepted

## Context

Multiple operator replicas improve process and webhook availability, but
simultaneous Tenant reconciliation would create unnecessary races and weaken
the single-active-controller operating model.

## Decision

Run three manager replicas against one stable namespaced Kubernetes Lease.
Use controller-runtime's v0.23.3 default 15s/10s/2s election timings and keep
release-on-cancel disabled. Controller-runtime gates controller runnables while
allowing follower webhooks, probes, caches, and metrics servers to run.

## Alternatives

- A single replica has no election complexity but no warm process redundancy.
- Active-active reconciliation relies only on idempotency and increases race
  frequency without an availability benefit for this controller.
- ConfigMap locks require broader legacy RBAC and are not the dependency default.
- Aggressive timing reduces nominal takeover delay but raises false leader-loss
  risk during ordinary API latency.

## Consequences

Only one manager reconciles under normal Lease guarantees, while all ready pods
can serve admission. Failover is bounded by Lease behavior rather than an
application-specific protocol. Kubernetes API availability remains required,
and repository configuration alone does not prove node or zone availability.
