# Platform API frontend contract

## Boundary

```text
App Router page/component
        ↓
application query functions
        ↓
PlatformClient interface
        ↓
MockPlatformClient (Stage 12.5)
        ↓ future replacement
Go Platform API client
```

`PlatformClient` is the only data/command boundary used by portal workflows. The mock adapter owns deterministic seed data and mutation simulation; pages do not import mock arrays. A future HTTP adapter can replace it without changing route or component contracts. Zod validates Tenant intent at runtime before a create request. Server responses should receive equivalent response-schema validation when the HTTP adapter arrives.

## Requests and responses

`ListTenantsRequest` carries search; team, environment, phase, resource, network, and access filters; opaque cursor; bounded page size; and explicit sort. `ListTenantsResponse` carries only the requested page, next/previous cursors, total and page-size metadata, plus permitted filter facets. Cursors must remain opaque to the UI even though the mock uses numeric offsets.

Create carries the six current Tenant intent fields. Update permits only resource, network, and access profile intent and includes an expected generation. The UI explains reducing capacity, connectivity, or permissions; it does not invent backend admission guarantees.

Delete carries the Tenant ID, expected UID, selected retain/delete policy, and for destructive cleanup an exact-instance approval envelope. This models the Stage 8/10 safety outcome without exposing the approval annotation as normal developer UX. The mock explicitly says that it performed no Kubernetes write.

Tenant detail returns developer intent, phase, readiness capabilities, managed-capability descriptions, generation metadata, and an optional future placement presentation object. Readiness conditions preserve bounded controller reasons but replace raw condition JSON and Kubernetes errors with explanation and action guidance.

Activity records have stable type, summary, detail, actor, occurrence time, Tenant identity, and source provenance. All Stage 12.5 records say `mock`; Stage 17 can populate the same contract.

Platform health is an aggregate server-shaped response for reconciliation success, bounded failures, ownership conflicts, successful mutations, queue pressure, and controller availability. A future server may query Stage 12 metrics. Browser code must not query Prometheus, and no health field introduces Tenant, team, namespace, UID, user, or request cardinality.

## Authorization and placement

`ViewerCapabilities` carries role context, scoped teams, and discrete create, edit, delete, advanced-detail, and platform-health permissions. Components condition behavior on capabilities rather than assuming administration. This is not OIDC or production authorization; the API must enforce every operation.

Tenant routes are `/tenants/{tenantId}`, with placement represented only as optional presentation scope. Future multi-cluster metadata therefore does not require CRD fields, cluster selectors in forms, or a route rewrite.
