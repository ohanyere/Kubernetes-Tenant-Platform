# ADR-0003: Team/environment default tenancy model

## Status

Accepted

## Context

Possible boundaries are team/environment (`payments-production`),
service/environment (`payment-api-production`), or a hybrid.

## Decision

Use a hybrid model with team/environment as the default. Applications owned by a
team share the appropriate Tenant; workloads may request dedicated isolation
when justified.

## Consequences

The model follows organizational ownership instead of equating every repository
with a namespace. Stage 1 must keep room for workload association without making
service-level isolation the default.

