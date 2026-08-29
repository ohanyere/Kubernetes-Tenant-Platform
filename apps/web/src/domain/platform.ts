import { z } from "zod";

export const resourceProfiles = ["small", "medium", "large"] as const;
export const networkProfiles = [
  "restricted",
  "internal",
  "public-api",
] as const;
export const accessProfiles = [
  "read-only",
  "standard",
  "elevated-operations",
] as const;
export const deletionPolicies = ["retain", "delete"] as const;
export const tenantPhases = [
  "Pending",
  "Provisioning",
  "Ready",
  "Degraded",
  "Terminating",
] as const;
export const tenantEnvironments = [
  "development",
  "staging",
  "production",
] as const;
export const capabilityTypes = [
  "NamespaceReady",
  "CapacityReady",
  "AccessReady",
  "NetworkReady",
  "Ready",
] as const;
export type ResourceProfile = (typeof resourceProfiles)[number];
export type NetworkProfile = (typeof networkProfiles)[number];
export type AccessProfile = (typeof accessProfiles)[number];
export type DeletionPolicy = (typeof deletionPolicies)[number];
export type TenantPhase = (typeof tenantPhases)[number];
export type CapabilityType = (typeof capabilityTypes)[number];
export type CapabilityState = "True" | "False" | "Unknown";

export const tenantIntentSchema = z.object({
  team: z.string().trim().min(2, "Choose a team").max(63),
  environment: z.enum(tenantEnvironments, {
    error: "Choose development, staging, or production",
  }),
  resourceProfile: z.enum(resourceProfiles),
  networkProfile: z.enum(networkProfiles),
  accessProfile: z.enum(accessProfiles),
  deletionPolicy: z.enum(deletionPolicies),
});
export type TenantIntent = z.infer<typeof tenantIntentSchema>;
export interface CapabilityReadiness {
  type: CapabilityType;
  state: CapabilityState;
  reason: string;
  explanation: string;
  lastTransitionAt: string;
}
export interface TenantSummary extends TenantIntent {
  id: string;
  name: string;
  scope?: { placementLabel?: string };
  phase: TenantPhase;
  ready: boolean;
  attention?: string;
  updatedAt: string;
}
export interface TenantDetail extends TenantSummary {
  uid: string;
  namespaceName?: string;
  generation: number;
  observedGeneration: number;
  capabilities: CapabilityReadiness[];
  managedCapabilities: string[];
}
export type TenantSortField =
  "name" | "team" | "environment" | "phase" | "updatedAt";
export interface ListTenantsRequest {
  search?: string;
  team?: string;
  environment?: string;
  phases?: TenantPhase[];
  resourceProfiles?: ResourceProfile[];
  networkProfiles?: NetworkProfile[];
  accessProfiles?: AccessProfile[];
  cursor?: string;
  pageSize: number;
  sort: { field: TenantSortField; direction: "asc" | "desc" };
}
export interface ListTenantsResponse {
  items: TenantSummary[];
  page: {
    nextCursor?: string;
    previousCursor?: string;
    total: number;
    pageSize: number;
  };
  facets: { teams: string[]; environments: string[] };
}
export interface ActivityRecord {
  id: string;
  tenantId: string;
  tenantName: string;
  category: "audit" | "gitops" | "lifecycle";
  eventType: string;
  summary: string;
  detail: string;
  occurredAt: string;
  actor?: string;
  actorId?: string;
  requestId?: string;
  operationId?: string;
  gitopsChangeReference?: string;
  source: string;
}
export interface ActivityRequest {
  tenantId?: string;
  team?: string;
  environment?: string;
  category?: ActivityRecord["category"];
  eventType?: string;
  from?: string;
  to?: string;
  cursor?: string;
  pageSize: number;
}
export interface PlatformHealth {
  status: "Healthy" | "Impaired";
  reconciliationSuccessPercent: number;
  failuresLastHour: number;
  ownershipConflicts: number;
  mutationsLastHour: number;
  queueDepth: number;
  controllerAvailable: boolean;
  eventStoreAvailable: boolean;
  updatedAt: string;
}
export type UserRole = "developer" | "team-lead" | "platform-admin";
export interface ViewerCapabilities {
  role: UserRole;
  displayName: string;
  teams: string[];
  canCreateTenant: boolean;
  canEditTenant: boolean;
  canDeleteTenant: boolean;
  canViewAdvanced: boolean;
  canViewAudit: boolean;
  canViewPlatformHealth: boolean;
}
export interface CreateTenantRequest {
  intent: TenantIntent;
}
export type GitOpsChangeState =
  | "proposed"
  | "awaiting-merge"
  | "merged"
  | "rejected"
  | "synchronizing"
  | "reconciled"
  | "failed";
export interface TenantChange {
  id: string;
  tenantId: string;
  operation: "create" | "update" | "delete";
  state: GitOpsChangeState;
  message: string;
  url?: string;
  commitSha?: string;
  desiredRevision?: string;
  submittedAt: string;
}
export interface TenantMutationResponse {
  accepted: boolean;
  change: TenantChange;
  tenant?: TenantDetail;
}
export interface UpdateTenantRequest {
  tenantId: string;
  changes: Partial<
    Pick<
      TenantIntent,
      "resourceProfile" | "networkProfile" | "accessProfile" | "deletionPolicy"
    >
  >;
  expectedGeneration: number;
  expectedDesiredRevision?: string;
}
export interface DeleteTenantRequest {
  tenantId: string;
  expectedUid: string;
  expectedDesiredRevision?: string;
  policy: DeletionPolicy;
  exactInstanceApproval?: { tenantUid: string; confirmation: string };
}
export interface ProfileDefinition {
  id: string;
  title: string;
  summary: string;
  detail: string;
  limitations: string;
  recommendedFor: string;
}
export interface ProfileCatalog {
  resource: ProfileDefinition[];
  network: ProfileDefinition[];
  access: ProfileDefinition[];
}
