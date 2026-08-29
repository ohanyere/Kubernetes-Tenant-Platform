import type {
  ActivityRecord,
  CapabilityReadiness,
  TenantDetail,
} from "@/domain/platform";

const now = "2026-08-28T14:00:00.000Z";
const readyCapabilities: CapabilityReadiness[] = [
  ["NamespaceReady", "Environment boundary is ready"],
  ["CapacityReady", "Capacity policy is active"],
  ["AccessReady", "Team access is active"],
  ["NetworkReady", "Connectivity policy is active"],
].map(([type, explanation]) => ({
  type: type as CapabilityReadiness["type"],
  state: "True",
  reason: "Reconciled",
  explanation,
  lastTransitionAt: now,
}));

const failures: Record<
  string,
  {
    type: CapabilityReadiness["type"];
    reason: string;
    explanation: string;
    attention: string;
  }
> = {
  "payments-production": {
    type: "NetworkReady",
    reason: "OwnershipConflict",
    explanation:
      "An existing networking resource is not managed by the platform, so it was left unchanged.",
    attention:
      "Ask Platform Support to resolve the networking ownership conflict.",
  },
  "catalog-staging": {
    type: "CapacityReady",
    reason: "ReconciliationFailed",
    explanation:
      "The platform could not apply the requested capacity policy and will retry automatically.",
    attention: "No action is needed yet; the platform is retrying.",
  },
  "identity-production": {
    type: "AccessReady",
    reason: "ReconciliationFailed",
    explanation:
      "Team access could not be updated. Existing access remains unchanged while the platform retries.",
    attention: "Contact Platform Support if this persists.",
  },
  "edge-development": {
    type: "NetworkReady",
    reason: "ReconciliationFailed",
    explanation:
      "The connectivity policy is not ready. Traffic remains restricted while the platform retries.",
    attention: "No action is needed; safe network defaults remain active.",
  },
};

const seeds = [
  [
    "checkout-development",
    "checkout",
    "development",
    "Ready",
    "small",
    "restricted",
    "standard",
    "retain",
  ],
  [
    "checkout-staging",
    "checkout",
    "staging",
    "Provisioning",
    "medium",
    "internal",
    "standard",
    "retain",
  ],
  [
    "payments-production",
    "payments",
    "production",
    "Degraded",
    "large",
    "public-api",
    "elevated-operations",
    "delete",
  ],
  [
    "catalog-staging",
    "catalog",
    "staging",
    "Degraded",
    "medium",
    "internal",
    "standard",
    "retain",
  ],
  [
    "identity-production",
    "identity",
    "production",
    "Degraded",
    "large",
    "internal",
    "read-only",
    "retain",
  ],
  [
    "edge-development",
    "edge",
    "development",
    "Degraded",
    "small",
    "public-api",
    "standard",
    "retain",
  ],
  [
    "analytics-development",
    "analytics",
    "development",
    "Pending",
    "large",
    "restricted",
    "read-only",
    "retain",
  ],
  [
    "search-production",
    "search",
    "production",
    "Ready",
    "large",
    "public-api",
    "standard",
    "delete",
  ],
  [
    "orders-staging",
    "orders",
    "staging",
    "Ready",
    "medium",
    "internal",
    "standard",
    "retain",
  ],
  [
    "legacy-production",
    "legacy",
    "production",
    "Terminating",
    "small",
    "restricted",
    "read-only",
    "retain",
  ],
  [
    "mobile-development",
    "mobile",
    "development",
    "Ready",
    "small",
    "internal",
    "standard",
    "retain",
  ],
  [
    "risk-production",
    "risk",
    "production",
    "Provisioning",
    "large",
    "internal",
    "elevated-operations",
    "delete",
  ],
] as const;

export const mockTenants: TenantDetail[] = seeds.map((seed, index) => {
  const [
    name,
    team,
    environment,
    phase,
    resourceProfile,
    networkProfile,
    accessProfile,
    deletionPolicy,
  ] = seed;
  const failure = failures[name];
  const capabilities = readyCapabilities.map((capability) =>
    failure?.type === capability.type
      ? {
          ...capability,
          state: "False" as const,
          reason: failure.reason,
          explanation: failure.explanation,
        }
      : phase === "Pending" || phase === "Provisioning"
        ? {
            ...capability,
            state: "Unknown" as const,
            reason: "Reconciling",
            explanation: `The platform is preparing ${capability.type.replace("Ready", "").toLowerCase()}.`,
          }
        : capability,
  );
  return {
    id: name,
    uid: `tenant-uid-${index + 100}`,
    name,
    team,
    environment,
    phase,
    ready: phase === "Ready",
    resourceProfile,
    networkProfile,
    accessProfile,
    deletionPolicy,
    attention:
      failure?.attention ??
      (phase === "Terminating"
        ? "Deletion approval is required before destructive cleanup can continue."
        : undefined),
    updatedAt: new Date(Date.parse(now) - index * 3_600_000).toISOString(),
    namespaceName: `tenant-${team}-${environment}`,
    generation: (index % 3) + 1,
    observedGeneration: (index % 3) + 1,
    capabilities,
    managedCapabilities: [
      "An isolated workload environment",
      "Capacity guardrails and workload defaults",
      "Team access",
      "Connectivity and isolation policies",
    ],
  };
});

export const mockActivity: ActivityRecord[] = [
  [
    "payments-production",
    "ownership-conflict",
    "Networking ownership conflict",
    "The platform protected an existing resource and did not overwrite it.",
  ],
  [
    "checkout-staging",
    "capability-ready",
    "Capacity ready",
    "The medium capacity profile is active.",
  ],
  [
    "legacy-production",
    "deletion-approval-required",
    "Deletion approval required",
    "Exact-instance approval is needed before managed resources can be removed.",
  ],
  [
    "search-production",
    "profile-changed",
    "Access profile changed",
    "Standard team access replaced read-only access.",
  ],
  [
    "checkout-development",
    "ready",
    "Tenant ready",
    "All managed capabilities are ready.",
  ],
  [
    "catalog-staging",
    "deletion-blocked",
    "Capacity reconciliation delayed",
    "The platform will retry without replacing resources it does not own.",
  ],
].map(([tenantId, type, summary, detail], index) => ({
  id: `activity-${index}`,
  tenantId,
  tenantName: tenantId,
  category:
    type === "requested" || type === "profile-changed"
      ? ("audit" as const)
      : ("lifecycle" as const),
  eventType: `tenant.${type}`,
  summary,
  detail,
  occurredAt: new Date(Date.parse(now) - index * 2_700_000).toISOString(),
  actor: index === 3 ? "Avery Morgan" : "Tenant controller",
  source: "mock",
}));
