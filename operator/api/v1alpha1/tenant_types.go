/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TenantEnvironment identifies the lifecycle and security context of a Tenant.
// +kubebuilder:validation:Enum=development;staging;production
type TenantEnvironment string

const (
	TenantEnvironmentDevelopment TenantEnvironment = "development"
	TenantEnvironmentStaging     TenantEnvironment = "staging"
	TenantEnvironmentProduction  TenantEnvironment = "production"
)

// Tenant condition types are stable, capability-oriented API contract names.
const (
	ConditionNamespaceReady = "NamespaceReady"
	ConditionCapacityReady  = "CapacityReady"
	ConditionAccessReady    = "AccessReady"
	ConditionNetworkReady   = "NetworkReady"
	ConditionReady          = "Ready"
)

// ResourceProfile selects a centrally managed capacity policy without exposing
// concrete CPU, memory, quota, or limit values.
// +kubebuilder:validation:Enum=small;medium;large
type ResourceProfile string

const (
	ResourceProfileSmall  ResourceProfile = "small"
	ResourceProfileMedium ResourceProfile = "medium"
	ResourceProfileLarge  ResourceProfile = "large"
)

// NetworkProfile selects a centrally managed connectivity policy.
// +kubebuilder:validation:Enum=restricted;internal;public-api
type NetworkProfile string

const (
	NetworkProfileRestricted NetworkProfile = "restricted"
	NetworkProfileInternal   NetworkProfile = "internal"
	NetworkProfilePublicAPI  NetworkProfile = "public-api"
)

// AccessProfile selects the intended access level. Future platform identity
// policy will translate it into concrete Kubernetes RBAC.
// +kubebuilder:validation:Enum=standard;read-only;elevated-operations
type AccessProfile string

const (
	AccessProfileStandard           AccessProfile = "standard"
	AccessProfileReadOnly           AccessProfile = "read-only"
	AccessProfileElevatedOperations AccessProfile = "elevated-operations"
)

// TenantDeletionPolicy controls whether managed resources are retained or
// destroyed after a Tenant is deleted.
// +kubebuilder:validation:Enum=retain;delete
type TenantDeletionPolicy string

const (
	TenantDeletionPolicyRetain TenantDeletionPolicy = "retain"
	TenantDeletionPolicyDelete TenantDeletionPolicy = "delete"
)

// TenantPhase summarizes controller-owned lifecycle state. Conditions provide
// detailed facts and remain the primary machine-readable health model.
// +kubebuilder:validation:Enum=Pending;Provisioning;Ready;Degraded;Terminating
type TenantPhase string

const (
	TenantPhasePending      TenantPhase = "Pending"
	TenantPhaseProvisioning TenantPhase = "Provisioning"
	TenantPhaseReady        TenantPhase = "Ready"
	TenantPhaseDegraded     TenantPhase = "Degraded"
	TenantPhaseTerminating  TenantPhase = "Terminating"
)

// TenantOwner identifies the organization responsible for a Tenant.
type TenantOwner struct {
	// Team is the canonical lowercase organizational owner identifier. Ownership
	// is immutable because it anchors future policy, audit, and cost attribution.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="team is immutable"
	Team string `json:"team"`
}

// TenantSpec defines high-level tenancy intent. Concrete Namespace, quota,
// networking, and RBAC resources are platform implementation details.
type TenantSpec struct {
	// Owner identifies the team responsible for the Tenant.
	Owner TenantOwner `json:"owner"`

	// Environment identifies the Tenant's lifecycle and security context. It is
	// immutable because changing it would redefine the Tenant's identity.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="environment is immutable"
	Environment TenantEnvironment `json:"environment"`

	// ResourceProfile selects a mutable, centrally managed capacity class.
	// +kubebuilder:default=small
	ResourceProfile ResourceProfile `json:"resourceProfile,omitempty"`

	// NetworkProfile selects a mutable connectivity policy. Restricted is the
	// fail-closed default; no NetworkPolicy is created in this API stage.
	// +kubebuilder:default=restricted
	NetworkProfile NetworkProfile `json:"networkProfile,omitempty"`

	// AccessProfile selects a mutable access policy without embedding users,
	// groups, service accounts, or RoleBinding subjects.
	// +kubebuilder:default=standard
	AccessProfile AccessProfile `json:"accessProfile,omitempty"`

	// DeletionPolicy controls the fate of managed resources when this Tenant is
	// deleted. Retain is the fail-safe default; destructive deletion also requires
	// a UID-bound approval annotation.
	// +kubebuilder:default=retain
	DeletionPolicy TenantDeletionPolicy `json:"deletionPolicy,omitempty"`
}

// TenantStatus contains controller-owned observations.
type TenantStatus struct {
	// ObservedGeneration is the most recent metadata.generation processed by the
	// controller. A lower value means the current spec has not yet been observed.
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Phase is a concise lifecycle summary. Consumers should inspect Conditions
	// for detailed readiness and failure information.
	Phase TenantPhase `json:"phase,omitempty"`

	// Namespace is the concrete Kubernetes Namespace associated with the Tenant.
	// It is output rather than user-configurable intent.
	Namespace string `json:"namespace,omitempty"`

	// Conditions report bounded platform-capability facts: NamespaceReady,
	// CapacityReady, AccessReady, NetworkReady, and Ready.
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:path=tenants,singular=tenant,shortName=tnt,scope=Cluster
// +kubebuilder:printcolumn:name="Team",type=string,JSONPath=`.spec.owner.team`
// +kubebuilder:printcolumn:name="Environment",type=string,JSONPath=`.spec.environment`
// +kubebuilder:printcolumn:name="Profile",type=string,JSONPath=`.spec.resourceProfile`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Namespace",type=string,JSONPath=`.status.namespace`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// Tenant is a cluster-scoped tenancy boundary. A future controller will derive
// a Namespace and governed policies from its high-level intent.
type Tenant struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of Tenant
	// +required
	Spec TenantSpec `json:"spec"`

	// status defines the observed state of Tenant
	// +optional
	Status TenantStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// TenantList contains a list of Tenant resources.
type TenantList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Tenant `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Tenant{}, &TenantList{})
}
