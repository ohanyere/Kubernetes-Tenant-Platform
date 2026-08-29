# ADR-0010: Keep resilience injection and demo simulation outside production control paths

## Status

Accepted

## Context

The portal needs an infrastructure-free walkthrough, while resilience evidence needs deterministic dependency failures. Production must not silently change behavior or gain an externally reachable chaos control.

## Decision

Explicit `mock` mode selects an in-memory `DemoPlatformClient` at the existing product-client boundary. Default `http` mode remains the real same-origin Platform API path and fails when configuration or dependencies are unavailable. Faults are injected only through test fakes at GitProvider, EventStore, reader, observer, or HTTP transport interfaces. No demo/failure field enters the Tenant CRD, controller, webhook, or production API.

## Consequences

The same UI and contracts exercise credible simulated state without asserting that GitOps or Kubernetes ran. Production never recovers through demo memory. Offline tests are fast and repeatable, while live cluster chaos and failover evidence remain explicitly deferred to Stage 19. The trade-off is that demo mutations reset with the development process and cannot validate infrastructure behavior.
