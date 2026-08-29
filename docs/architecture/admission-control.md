# Admission control

Stage 10 adds one narrow validating webhook for destructive Tenant DELETE. It
does not move declarative API rules into Go.

| Invariant | Enforcement |
| --- | --- |
| Required Tenant fields | CRD OpenAPI schema |
| Team naming format | CRD OpenAPI schema |
| Environment and profile enums | CRD OpenAPI schema |
| Resource, network, access, and deletion defaults | CRD defaults |
| Team and environment immutability | CEL transition validation |
| Destructive deletion UID approval | Validating DELETE webhook and controller finalization check |
| Organizational authorization to approve | Future enterprise authorization |

OpenAPI, CEL, and CRD defaults remain preferred because the API server enforces
them without a synchronous external dependency. A webhook adds TLS, availability,
failure-mode, and upgrade responsibilities. There is therefore no mutating
webhook and no CREATE or UPDATE admission rule; API-server defaults remain
`small`, `restricted`, `standard`, and `retain`.

## Narrow request contract

The single `ValidatingWebhookConfiguration` matches only DELETE of
`platform.example.io/v1alpha1` `tenants`. It uses `failurePolicy: Fail`,
`sideEffects: None`, `timeoutSeconds: 5`, `admissionReviewVersions: [v1]`, and
`matchPolicy: Equivalent`. Its conventional path is
`/validate-platform-example-io-v1alpha1-tenant`.

Retain policy is admitted. Delete policy requires a non-empty Tenant UID and an
approval annotation equal to that exact UID. Unknown policy values fail closed.
The validator only inspects the supplied old object, mutates nothing, and has no
Kubernetes client or external lookup. It does not inspect admission username or
call an identity provider.

The controller independently uses the same pure approval helper. Admission can
be absent or misconfigured in development, so it never replaces finalizer
approval, strong ownership preflight, or UID-protected deletes.

## TLS and availability

The manager's controller-runtime webhook server exposes HTTPS on port 9443
through a cluster-internal ClusterIP Service on port 443. A cert-manager Issuer
and Certificate provision the serving Secret and inject its CA into the webhook
configuration. Stage 10 installs neither cert-manager nor custom certificate
rotation; a working cert-manager installation and valid TLS material are runtime
prerequisites.

Because only DELETE matches, webhook outage fails Tenant deletion closed without
blocking Tenant creation, profile changes, or normal reconciliation. Stage 13
runs three managers; controller-runtime serves webhooks on leaders and followers,
and the shared Service and certificate identity cover every ready replica. This
is static availability design, not a live zero-downtime claim.

ValidatingAdmissionPolicy was considered but is not added in parallel. The
current design keeps declarative validation in CRD/CEL and expresses the shared
typed lifecycle approval contract in one Go validating webhook, avoiding two
admission implementations with subtly different behavior.
