# ADR-0009: Persist audit and lifecycle events outside the Tenant CRD

## Status

Accepted

## Context

Kubernetes status answers current state but cannot provide durable, product-level
actor and transition history. Kubernetes Events expire; Git history covers only
desired changes; and Tenant.status must remain bounded runtime state.

## Decision

Use PostgreSQL behind an EventStore interface for versioned, append-oriented
audit, GitOps, and lifecycle events. Platform API mutations fail closed before
side effects if required audit persistence fails. A separate cache observer
records deduplicated lifecycle transitions and checkpoints; the controller never
accesses the database. History is not a source of desired or current Tenant
truth.

## Consequences

PostgreSQL becomes a production mutation dependency and cross-system outcomes
cannot be atomic. Deterministic idempotency and database uniqueness repair
partial outcomes. Lifecycle observation may lag during outages but cannot block
controller reconciliation. Operational work must later define retention,
archival, privacy, partition maintenance, backup, and recovery without implying
compliance or WORM guarantees.
