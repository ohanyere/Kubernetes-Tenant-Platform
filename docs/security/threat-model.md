# Tenant platform threat model

## Environment and assets

The primary environment is an internal engineering organization with 1,000+
engineers and potentially hundreds of teams sharing a Kubernetes control plane.
Tenant Namespaces are organizational isolation units. Developers authenticate to
the Kubernetes API through team-group RBAC; workloads and container images may
be compromised.

The protected assets are the Kubernetes control plane, cluster-scoped policy,
other teams' workloads and configuration, platform-owned Namespace metadata,
quota, RBAC, NetworkPolicy, and destructive lifecycle controls. Security goals
are to prevent a developer from obtaining cluster-administrator capabilities or
changing another Tenant, and to constrain lateral movement from a compromised
workload.

## Trust model

High-trust actors are cluster/platform administrators, the Tenant operator, the
Kubernetes control plane, and approved infrastructure controllers. Lower-trust
actors are Tenant developers, application workloads, container images, and
application configuration.

A developer is trusted to operate explicitly allowed application resources in
their Tenant Namespace. They are not trusted to mutate Namespace security/trust
labels, ResourceQuota, LimitRange, Tenant Role or RoleBinding, NetworkPolicy,
ownership metadata, cluster RBAC, or other namespaces.

## Boundary and assumptions

This is namespace-based organizational multi-tenancy. RBAC, quota,
NetworkPolicy, Pod Security Admission, ownership validation, guarded deletion,
and narrow admission compose a layered boundary. No single control is complete.

Namespaces do not provide VM, kernel, node, separate-control-plane, or
hostile-tenant isolation. The project has no virtual control planes, dedicated
Tenant nodes, sandboxed runtimes, microVMs, or separate clusters per security
domain. Container-runtime, kernel, and node compromise are not fully solved;
future placement/runtime architecture must provide stronger boundaries where
the risk requires them.

## Important residual risks

- Shared DNS can reveal cross-namespace Service names even where traffic is denied.
- ResourceQuota does not bound counts for every API object type.
- Default application ServiceAccount token automount and workload/cloud identity remain undesigned.
- `pods/exec` and `pods/portforward` are powerful namespace-scoped API permissions.
- Access-profile selection is not yet environment-aware enterprise authorization.
- Operator image signing, SBOMs, and vulnerability gates are not implemented here.
- Live PSA, CNI, RBAC impersonation, webhook TLS, and cert-manager acceptance remain unverified.
