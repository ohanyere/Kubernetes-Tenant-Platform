# ADR-0008: Use Git as the source of truth for Tenant specification

## Status

Accepted

## Context

Tenant changes need review and drift correction without developer ownership of
Kubernetes implementation details.

## Decision

Git owns `Tenant.spec`, Kubernetes owns status, Argo CD applies intent, and the
Tenant controller owns generated resources. API mutations create deterministic
branches and PRs. Three environment Applications keep topology bounded. Exact-UID
destructive approval stays ephemeral on the live object, after policy convergence
and before Git removal.

## Consequences

Delivery is asynchronous and spans Git and Kubernetes concurrency domains.
Outages delay changes, merge does not imply Ready, and retained resources block
accidental adoption. Rejected alternatives were direct production writes, one
Application per Tenant, Git-owned child resources, and runtime approval/status
in Git.
