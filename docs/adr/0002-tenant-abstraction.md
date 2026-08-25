# ADR-0002: Tenant abstraction and developer intent

## Status

Accepted

## Context

Directly exposing low-level Kubernetes resources makes self-service inconsistent,
complex, and difficult to govern.

## Decision

Developers declare high-level Tenant intent through governed profiles. The
platform translates it to Kubernetes details. One centrally installed Tenant CRD
defines the type; each request creates a Tenant CR.

## Consequences

The API becomes a durable product contract and must be designed carefully in
Stage 1. Flexibility is intentionally constrained by centrally managed profiles.

