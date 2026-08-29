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
  ["Ready", "All managed capabilities are ready"],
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

const activitySeeds = [
  ["payments-production", "lifecycle", "tenant.degraded", "Tenant degraded", "Networking ownership conflict protected the existing resource."],
  ["payments-production", "lifecycle", "tenant.capability.changed", "Network readiness changed", "NetworkReady became False with reason OwnershipConflict."],
  ["legacy-production", "audit", "tenant.delete.requested", "Tenant retirement requested", "Retain deletion was requested; managed infrastructure remains."],
  ["risk-production", "gitops", "gitops.change.awaiting_merge", "Destructive change awaiting approval", "Desired-state removal has not merged and runtime cleanup has not started."],
  ["search-production", "audit", "tenant.update.requested", "Tenant change requested", "Standard team access replaced read-only access."],
  ["checkout-development", "lifecycle", "tenant.ready", "Tenant ready", "All managed capabilities are ready."],
  ["checkout-development", "lifecycle", "tenant.capability.changed", "Network ready", "NetworkReady became True."],
  ["checkout-development", "lifecycle", "tenant.observed", "Tenant observed", "The runtime observed the merged desired generation."],
  ["checkout-development", "gitops", "gitops.change.merged", "GitOps change merged", "The approved desired-state change merged."],
  ["checkout-development", "gitops", "gitops.change.awaiting_merge", "GitOps change awaiting merge", "The proposed change is waiting for review."],
  ["checkout-development", "gitops", "gitops.change.proposed", "GitOps change proposed", "A reviewable desired-state change was created."],
  ["checkout-development", "audit", "tenant.create.requested", "Tenant requested", "Avery Morgan requested this Tenant."],
  ["catalog-staging", "lifecycle", "tenant.degraded", "Capacity reconciliation delayed", "The platform will retry without unsafe replacement."],
] as const;

export const mockActivity: ActivityRecord[] = activitySeeds.map(([tenantId, category, eventType, summary, detail], index) => ({
  id: `activity-${index}`,
  tenantId,
  tenantName: tenantId,
  category,
  eventType,
  summary,
  detail,
  occurredAt: new Date(Date.parse(now) - index * 2_700_000).toISOString(),
  actor: category === "audit" ? "Avery Morgan" : category === "gitops" ? "GitOps observer" : "Tenant lifecycle observer",
  operationId: `demo-operation-${Math.floor(index / 4) + 1}`,
  source: category === "audit" ? "platform-api" : category === "gitops" ? "git-provider" : "tenant-controller",
}));
