import type {
  ActivityRecord,
  CreateTenantRequest,
  DeleteTenantRequest,
  ListTenantsRequest,
  ListTenantsResponse,
  PlatformHealth,
  ProfileCatalog,
  TenantDetail,
  TenantMutationResponse,
  UpdateTenantRequest,
  ViewerCapabilities,
} from "@/domain/platform";
export interface PlatformClient {
  getViewer(): Promise<ViewerCapabilities>;
  listTenants(request: ListTenantsRequest): Promise<ListTenantsResponse>;
  getTenant(tenantId: string): Promise<TenantDetail>;
  createTenant(request: CreateTenantRequest): Promise<TenantMutationResponse>;
  updateTenant(request: UpdateTenantRequest): Promise<TenantMutationResponse>;
  deleteTenant(request: DeleteTenantRequest): Promise<TenantMutationResponse>;
  listActivity(request: {
    tenantId?: string;
    cursor?: string;
    pageSize: number;
  }): Promise<{ items: ActivityRecord[]; nextCursor?: string }>;
  getProfiles(): Promise<ProfileCatalog>;
  getPlatformHealth(): Promise<PlatformHealth>;
}

export class PlatformApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
    public readonly requestId?: string,
    public readonly fieldErrors?: { field: string; message: string }[],
  ) {
    super(message);
  }
}
