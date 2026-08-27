# Tenant network isolation

Every Tenant Namespace receives four stable policies: `tenant-default-deny`,
`tenant-allow-dns`, `tenant-allow-local`, and
`tenant-profile-connectivity`. NetworkPolicies are additive: default deny
isolates ingress and egress, while the other policies contribute the union of
allowed connections. Default-deny egress blocks DNS unless explicitly restored;
an unrestricted egress rule is never used.

DNS permits only UDP/TCP 53 to a Namespace labeled
`kubernetes.io/metadata.name=kube-system`. Local policy permits Pods in the same
Namespace. `restricted` adds nothing else. `internal` permits only
platform-managed Namespaces with matching team and environment labels.
`public-api` additionally accepts ingress from infrastructure Namespaces labeled
`platform.example.io/network-role=ingress`; Tenant RBAC cannot assign that
administrator-controlled trust label.

Public API does not create a Service, Ingress, Gateway, load balancer, or public
endpoint. No profile grants arbitrary Internet, CIDR, FQDN, or Kubernetes API
egress. Internal traffic has no guessed port restrictions because Tenant does
not describe workload ports.

Stable names let `public-api` downsize to `restricted` by patching one policy and
removing stale allowances without delete permission. The platform owns policy
specs, preserves unrelated metadata, and rejects unmanaged objects or mismatched
Tenant UIDs. Stage 8 retains policies by default and deletes them only through
UID-approved, ownership-preflighted finalization.

The object count is bounded at four per Tenant regardless of engineers, Pods,
or Services. A conceptual 1,000 namespaces yields about 4,000 baseline policies,
but this is not a performance claim.

Enforcement requires a NetworkPolicy-capable CNI. Envtest proves API objects,
selectors, ownership, and drift—not packets. The kube-system DNS assumption and
traffic behavior require Stage 19 live acceptance. NetworkPolicy also does not
replace authentication, authorization, application security, mTLS, or Secrets
management.
