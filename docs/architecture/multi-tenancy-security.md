# Multi-tenancy security

The platform provides namespace-based organizational multi-tenancy with layered
Kubernetes controls. It does not claim hostile kernel-level isolation.

Control-plane isolation comes from explicit team-group Roles. Every profile
excludes Secrets, Namespace and policy mutation, cluster-scoped resources,
wildcards, and bind/escalate/impersonate. `pods/portforward` in standard and
elevated profiles and `pods/exec` in elevated operations remain powerful
API-mediated permissions, scoped to the bound Tenant Namespace. NetworkPolicy
does not govern these API subresources; RBAC does.

Data-plane controls compose:

- ResourceQuota and LimitRange mitigate major compute noisy-neighbor risks.
- Default-deny ingress/egress, DNS-only infrastructure access, same-Namespace
  traffic, same-team/same-environment internal traffic, and trusted public
  ingress constrain network paths.
- Restricted Pod Security Admission at v1.35 constrains workload privilege.

Internal network selectors trust operator-owned `managed-by`, team, and
environment Namespace labels. Public API ingress additionally trusts
`platform.example.io/network-role=ingress`, which only platform administration
may place on infrastructure Namespaces. Tenant users cannot mutate Namespace or
NetworkPolicy. Shared DNS may still reveal Service names across namespaces even
when subsequent connectivity is denied, and live CNI behavior remains a Stage
19 acceptance requirement.

Quota currently covers CPU/memory requests, CPU/memory limits, and Pods. It does
not yet bound every ConfigMap, Service, Job, or Ingress count. Values for those
future DoS controls require scale evidence rather than invention here.

Guarded deletion composes retain-by-default policy, exact UID approval, a
DELETE-only validating webhook, controller defense in depth, fresh ownership
preflight, UID delete preconditions, and Namespace-last cleanup. The webhook
still makes no API calls and controller RBAC is unchanged.

The operator itself runs non-root with RuntimeDefault seccomp, all capabilities
dropped, privilege escalation disabled, and a read-only root filesystem. It has
no host namespace or hostPath access. Its API ServiceAccount token remains
required. The read-only webhook certificate Secret mount is compatible with the
read-only root filesystem. Image signing, SBOM, and vulnerability gating remain
future supply-chain work.

Workload ServiceAccounts are intentionally not created because the Tenant API
does not model applications. Least-privilege accounts, token audiences,
automount, and workload-to-cloud identity remain future work. Similarly,
access-profile selection and production exec/destruction approval are not yet
enterprise environment-aware authorization.

Stage 19 should exercise RBAC through impersonation: a Payments developer can
operate allowed Payments resources but cannot patch the Namespace, read Secrets,
change RoleBinding or NetworkPolicy, or access Inventory. It should also execute
the documented PSA and NetworkPolicy acceptance matrices. Stronger isolation
may later require dedicated nodes, sandboxed runtimes, virtual control planes,
or separate clusters.
