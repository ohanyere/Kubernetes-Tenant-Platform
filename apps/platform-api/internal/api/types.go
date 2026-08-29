package api

import "time"

type TenantIntent struct {
	Team            string `json:"team"`
	Environment     string `json:"environment"`
	ResourceProfile string `json:"resourceProfile"`
	NetworkProfile  string `json:"networkProfile"`
	AccessProfile   string `json:"accessProfile"`
	DeletionPolicy  string `json:"deletionPolicy"`
}
type Capability struct {
	Type               string    `json:"type"`
	State              string    `json:"state"`
	Reason             string    `json:"reason"`
	Explanation        string    `json:"explanation"`
	ObservedGeneration int64     `json:"observedGeneration,omitempty"`
	LastTransitionAt   time.Time `json:"lastTransitionAt"`
}
type TenantSummary struct {
	TenantIntent
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Phase     string    `json:"phase"`
	Ready     bool      `json:"ready"`
	Attention string    `json:"attention,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}
type TenantDetail struct {
	TenantSummary
	UID                 string       `json:"uid"`
	NamespaceName       string       `json:"namespaceName,omitempty"`
	Generation          int64        `json:"generation"`
	ObservedGeneration  int64        `json:"observedGeneration"`
	Capabilities        []Capability `json:"capabilities"`
	ManagedCapabilities []string     `json:"managedCapabilities"`
}
type ListRequest struct {
	Search, Team, Environment                                 string
	Phases, ResourceProfiles, NetworkProfiles, AccessProfiles []string
	Cursor                                                    string
	PageSize                                                  int
	SortField, SortDirection                                  string
}
type ListResponse struct {
	Items  []TenantSummary `json:"items"`
	Page   Page            `json:"page"`
	Facets Facets          `json:"facets"`
}
type Page struct {
	NextCursor     string `json:"nextCursor,omitempty"`
	PreviousCursor string `json:"previousCursor,omitempty"`
	Total          int    `json:"total"`
	PageSize       int    `json:"pageSize"`
}
type Facets struct {
	Teams        []string `json:"teams"`
	Environments []string `json:"environments"`
}
type CreateRequest struct {
	Intent TenantIntent `json:"intent"`
}
type UpdateRequest struct {
	Changes struct {
		ResourceProfile *string `json:"resourceProfile,omitempty"`
		NetworkProfile  *string `json:"networkProfile,omitempty"`
		AccessProfile   *string `json:"accessProfile,omitempty"`
		DeletionPolicy  *string `json:"deletionPolicy,omitempty"`
	} `json:"changes"`
	ExpectedGeneration      int64  `json:"expectedGeneration"`
	ExpectedDesiredRevision string `json:"expectedDesiredRevision"`
}
type DeleteRequest struct {
	ExpectedUID             string `json:"expectedUid"`
	ExpectedDesiredRevision string `json:"expectedDesiredRevision"`
	Policy                  string `json:"policy"`
	ExactInstanceApproval   *struct {
		TenantUID    string `json:"tenantUid"`
		Confirmation string `json:"confirmation"`
	} `json:"exactInstanceApproval,omitempty"`
}
type Accepted struct {
	Accepted bool   `json:"accepted"`
	Message  string `json:"message"`
}
type ChangeState string

const (
	ChangeProposed      ChangeState = "proposed"
	ChangeAwaitingMerge ChangeState = "awaiting-merge"
	ChangeMerged        ChangeState = "merged"
	ChangeRejected      ChangeState = "rejected"
	ChangeSynchronizing ChangeState = "synchronizing"
	ChangeReconciled    ChangeState = "reconciled"
	ChangeFailed        ChangeState = "failed"
)

type TenantChange struct {
	ID              string      `json:"id"`
	TenantID        string      `json:"tenantId"`
	Operation       string      `json:"operation"`
	State           ChangeState `json:"state"`
	Message         string      `json:"message"`
	URL             string      `json:"url,omitempty"`
	CommitSHA       string      `json:"commitSha,omitempty"`
	DesiredRevision string      `json:"desiredRevision,omitempty"`
	SubmittedAt     time.Time   `json:"submittedAt"`
}

type MutationResponse struct {
	Accepted bool          `json:"accepted"`
	Change   TenantChange  `json:"change"`
	Tenant   *TenantDetail `json:"tenant,omitempty"`
}
type ProfileDefinition struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Summary        string `json:"summary"`
	Detail         string `json:"detail"`
	Limitations    string `json:"limitations"`
	RecommendedFor string `json:"recommendedFor"`
}
type ProfileCatalog struct {
	Resource []ProfileDefinition `json:"resource"`
	Network  []ProfileDefinition `json:"network"`
	Access   []ProfileDefinition `json:"access"`
}

type ActivityRecord struct {
	ID                    string    `json:"id"`
	TenantID              string    `json:"tenantId"`
	TenantName            string    `json:"tenantName"`
	Category              string    `json:"category"`
	EventType             string    `json:"eventType"`
	Summary               string    `json:"summary"`
	Detail                string    `json:"detail"`
	OccurredAt            time.Time `json:"occurredAt"`
	Actor                 string    `json:"actor"`
	ActorID               string    `json:"actorId,omitempty"`
	RequestID             string    `json:"requestId,omitempty"`
	OperationID           string    `json:"operationId,omitempty"`
	GitOpsChangeReference string    `json:"gitopsChangeReference,omitempty"`
	Source                string    `json:"source"`
}
type ActivityResponse struct {
	Items      []ActivityRecord `json:"items"`
	NextCursor string           `json:"nextCursor,omitempty"`
}
type ActivityRequest struct {
	TenantName, Team, Environment, Category, EventType, Cursor string
	From, To                                                   time.Time
	PageSize                                                   int
}
