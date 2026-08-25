# ADR-0004: GitOps as eventual production write path

## Status

Accepted

## Context

Tenant changes need reviewable desired state and an auditable delivery path.

## Decision

The mature Platform API writes validated Tenant intent to Git; Argo CD applies
Tenant CRs. Direct `kubectl apply` is allowed only as an early development path.

## Consequences

Production changes gain review and history, at the cost of asynchronous delivery
and additional status correlation. Argo CD is not installed during Stage 0.

