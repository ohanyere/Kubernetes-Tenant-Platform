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

package controller

import (
	"context"
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
	"example.invalid/kubernetes-tenant-platform/operator/internal/identity"
	"example.invalid/kubernetes-tenant-platform/operator/internal/profile"
)

const (
	managedByLabel    = "app.kubernetes.io/managed-by"
	tenantNameLabel   = "platform.example.io/tenant"
	tenantTeamLabel   = "platform.example.io/team"
	tenantEnvLabel    = "platform.example.io/environment"
	tenantUIDAnnot    = "platform.example.io/tenant-uid"
	managedByValue    = "kubernetes-tenant-platform"
	resourceQuotaName = "tenant-capacity"
	limitRangeName    = "tenant-defaults"
	tenantRoleName    = "tenant-access"
	tenantBindingName = "tenant-team-access"
	defaultDenyName   = "tenant-default-deny"
	allowDNSName      = "tenant-allow-dns"
	allowLocalName    = "tenant-allow-local"
	connectivityName  = "tenant-profile-connectivity"
)

const (
	reasonReconciled         = "Reconciled"
	reasonOwnershipConflict  = "OwnershipConflict"
	reasonReconcileError     = "ReconcileError"
	reasonDependencyNotReady = "DependencyNotReady"
	reasonComponentsReady    = "ComponentsReady"
	reasonComponentsNotReady = "ComponentsNotReady"
)

type ownershipConflictError struct{ err error }

func (e *ownershipConflictError) Error() string { return e.err.Error() }
func (e *ownershipConflictError) Unwrap() error { return e.err }

// TenantReconciler converges the Namespace derived from each Tenant.
type TenantReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=platform.example.io,resources=tenants,verbs=get;list;watch
// +kubebuilder:rbac:groups=platform.example.io,resources=tenants/status,verbs=patch
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch;create;patch
// +kubebuilder:rbac:groups="",resources=resourcequotas;limitranges,verbs=get;list;watch;create;patch
// +kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=roles;rolebindings,verbs=get;list;watch;create;patch
// +kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies,verbs=get;list;watch;create;patch

// Reconcile reads the current Tenant intent and converges its derived Namespace.
// A missing Tenant is an expected deletion race; other API failures are returned
// so controller-runtime can apply its queue retry and backoff policy.
func (r *TenantReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := logf.FromContext(ctx).WithValues("tenant", req.Name)

	var tenant platformv1alpha1.Tenant
	if err := r.Get(ctx, req.NamespacedName, &tenant); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	logger.Info("reconciling Tenant",
		"team", tenant.Spec.Owner.Team,
		"environment", tenant.Spec.Environment,
		"resourceProfile", tenant.Spec.ResourceProfile,
		"networkProfile", tenant.Spec.NetworkProfile,
		"accessProfile", tenant.Spec.AccessProfile,
	)

	before := tenant.DeepCopy()
	status := newReconcileStatus(&tenant)
	reconcileErr := r.reconcileCapabilities(ctx, &tenant, status)
	status.apply(&tenant)
	if apiequality.Semantic.DeepEqual(before.Status, tenant.Status) {
		return ctrl.Result{}, reconcileErr
	}
	if err := r.Status().Patch(ctx, &tenant, client.MergeFrom(before)); err != nil {
		return ctrl.Result{}, errors.Join(reconcileErr, fmt.Errorf("patch Tenant %q status: %w", tenant.Name, err))
	}
	return ctrl.Result{}, reconcileErr
}

func (r *TenantReconciler) reconcileCapabilities(ctx context.Context, tenant *platformv1alpha1.Tenant, status *reconcileStatus) error {
	if err := r.reconcileNamespace(ctx, tenant); err != nil {
		status.fail(platformv1alpha1.ConditionNamespaceReady, err)
		return err
	}
	status.succeed(platformv1alpha1.ConditionNamespaceReady)
	status.namespace = tenant.Name
	policy, err := profile.ResolveResourcePolicy(tenant.Spec.ResourceProfile)
	if err != nil {
		status.fail(platformv1alpha1.ConditionCapacityReady, err)
		return err
	}
	if err := r.reconcileResourceQuota(ctx, tenant, policy); err != nil {
		status.fail(platformv1alpha1.ConditionCapacityReady, err)
		return err
	}
	if err := r.reconcileLimitRange(ctx, tenant, policy); err != nil {
		status.fail(platformv1alpha1.ConditionCapacityReady, err)
		return err
	}
	status.succeed(platformv1alpha1.ConditionCapacityReady)
	accessPolicy, err := profile.ResolveAccessPolicy(tenant.Spec.AccessProfile)
	if err != nil {
		status.fail(platformv1alpha1.ConditionAccessReady, err)
		return err
	}
	if err := r.reconcileRole(ctx, tenant, accessPolicy); err != nil {
		status.fail(platformv1alpha1.ConditionAccessReady, err)
		return err
	}
	if err := r.reconcileRoleBinding(ctx, tenant); err != nil {
		status.fail(platformv1alpha1.ConditionAccessReady, err)
		return err
	}
	status.succeed(platformv1alpha1.ConditionAccessReady)
	networkPolicy, err := profile.ResolveNetworkPolicy(tenant.Spec.NetworkProfile, tenant.Spec.Owner.Team, tenant.Spec.Environment)
	if err != nil {
		status.fail(platformv1alpha1.ConditionNetworkReady, err)
		return err
	}
	for _, desired := range desiredNetworkPolicies(tenant, networkPolicy) {
		if err := r.reconcileNetworkPolicy(ctx, tenant, desired); err != nil {
			status.fail(platformv1alpha1.ConditionNetworkReady, err)
			return err
		}
	}
	status.succeed(platformv1alpha1.ConditionNetworkReady)
	status.ready()
	return nil
}

type reconcileStatus struct {
	tenant     *platformv1alpha1.Tenant
	conditions map[string]metav1.Condition
	namespace  string
	failed     bool
}

var conditionOrder = []string{
	platformv1alpha1.ConditionNamespaceReady,
	platformv1alpha1.ConditionCapacityReady,
	platformv1alpha1.ConditionAccessReady,
	platformv1alpha1.ConditionNetworkReady,
	platformv1alpha1.ConditionReady,
}

func newReconcileStatus(tenant *platformv1alpha1.Tenant) *reconcileStatus {
	s := &reconcileStatus{tenant: tenant, conditions: map[string]metav1.Condition{}}
	for _, condition := range tenant.Status.Conditions {
		for _, expected := range conditionOrder {
			if condition.Type == expected {
				s.conditions[condition.Type] = condition
			}
		}
	}
	return s
}

func (s *reconcileStatus) set(conditionType string, conditionStatus metav1.ConditionStatus, reason, message string) {
	conditions := []metav1.Condition{}
	if current, ok := s.conditions[conditionType]; ok {
		conditions = append(conditions, current)
	}
	meta.SetStatusCondition(&conditions, metav1.Condition{Type: conditionType, Status: conditionStatus,
		ObservedGeneration: s.tenant.Generation, Reason: reason, Message: message})
	s.conditions[conditionType] = conditions[0]
}

func (s *reconcileStatus) succeed(conditionType string) {
	messages := map[string]string{
		platformv1alpha1.ConditionNamespaceReady: "Tenant Namespace is reconciled.",
		platformv1alpha1.ConditionCapacityReady:  "Tenant capacity resources are reconciled.",
		platformv1alpha1.ConditionAccessReady:    "Tenant access resources are reconciled.",
		platformv1alpha1.ConditionNetworkReady:   "Tenant network policies are reconciled.",
	}
	s.set(conditionType, metav1.ConditionTrue, reasonReconciled, messages[conditionType])
}

func (s *reconcileStatus) fail(conditionType string, err error) {
	s.failed = true
	reason := reasonReconcileError
	var conflict *ownershipConflictError
	if errors.As(err, &conflict) {
		reason = reasonOwnershipConflict
	}
	messages := map[string]string{
		platformv1alpha1.ConditionNamespaceReady: "Tenant Namespace reconciliation failed.",
		platformv1alpha1.ConditionCapacityReady:  "Tenant capacity reconciliation failed.",
		platformv1alpha1.ConditionAccessReady:    "Tenant access reconciliation failed.",
		platformv1alpha1.ConditionNetworkReady:   "Tenant network reconciliation failed.",
	}
	if reason == reasonOwnershipConflict {
		messages[conditionType] = "Capability conflicts with an existing unmanaged resource."
	}
	s.set(conditionType, metav1.ConditionFalse, reason, messages[conditionType])
	failedIndex := 0
	for index, currentType := range conditionOrder[:4] {
		if currentType == conditionType {
			failedIndex = index
			break
		}
	}
	for _, dependentType := range conditionOrder[failedIndex+1 : 4] {
		s.set(dependentType, metav1.ConditionUnknown, reasonDependencyNotReady, "Capability was not evaluated because a dependency is not ready.")
	}
	s.set(platformv1alpha1.ConditionReady, metav1.ConditionFalse, reasonComponentsNotReady, "One or more Tenant capabilities are not ready.")
}

func (s *reconcileStatus) ready() {
	s.set(platformv1alpha1.ConditionReady, metav1.ConditionTrue, reasonComponentsReady, "All Tenant capabilities are reconciled.")
}

func (s *reconcileStatus) apply(tenant *platformv1alpha1.Tenant) {
	tenant.Status.ObservedGeneration = tenant.Generation
	tenant.Status.Namespace = s.namespace
	if s.failed {
		tenant.Status.Phase = platformv1alpha1.TenantPhaseDegraded
	} else {
		tenant.Status.Phase = platformv1alpha1.TenantPhaseReady
	}
	tenant.Status.Conditions = make([]metav1.Condition, 0, len(conditionOrder))
	for _, conditionType := range conditionOrder {
		if condition, ok := s.conditions[conditionType]; ok {
			tenant.Status.Conditions = append(tenant.Status.Conditions, condition)
		}
	}
}

func (r *TenantReconciler) reconcileNamespace(ctx context.Context, tenant *platformv1alpha1.Tenant) error {
	key := types.NamespacedName{Name: tenant.Name}
	namespace := &corev1.Namespace{}
	if err := r.Get(ctx, key, namespace); err != nil {
		if !apierrors.IsNotFound(err) {
			return fmt.Errorf("get Namespace %q: %w", tenant.Name, err)
		}

		namespace = desiredNamespace(tenant)
		if err := r.Create(ctx, namespace); err == nil {
			return nil
		} else if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create Namespace %q: %w", tenant.Name, err)
		}

		if err := r.Get(ctx, key, namespace); err != nil {
			return fmt.Errorf("get Namespace %q after create race: %w", tenant.Name, err)
		}
	}

	if !namespace.DeletionTimestamp.IsZero() {
		return fmt.Errorf("Namespace %q is terminating", namespace.Name)
	}
	if err := validateNamespaceOwnership(namespace, tenant); err != nil {
		return err
	}

	before := namespace.DeepCopy()
	setMapValue(&namespace.Labels, tenantTeamLabel, tenant.Spec.Owner.Team)
	setMapValue(&namespace.Labels, tenantEnvLabel, string(tenant.Spec.Environment))
	if namespace.Labels[tenantTeamLabel] == before.Labels[tenantTeamLabel] &&
		namespace.Labels[tenantEnvLabel] == before.Labels[tenantEnvLabel] {
		return nil
	}

	if err := r.Patch(ctx, namespace, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("patch Namespace %q metadata: %w", namespace.Name, err)
	}
	return nil
}

func desiredNamespace(tenant *platformv1alpha1.Tenant) *corev1.Namespace {
	return &corev1.Namespace{ObjectMeta: managedObjectMeta(tenant, tenant.Name, "")}
}

func managedObjectMeta(tenant *platformv1alpha1.Tenant, name, namespace string) metav1.ObjectMeta {
	return metav1.ObjectMeta{
		Name: name, Namespace: namespace,
		Labels: map[string]string{
			managedByLabel:  managedByValue,
			tenantNameLabel: tenant.Name,
			tenantTeamLabel: tenant.Spec.Owner.Team,
			tenantEnvLabel:  string(tenant.Spec.Environment),
		},
		Annotations: map[string]string{tenantUIDAnnot: string(tenant.UID)},
	}
}

func validateNamespaceOwnership(namespace *corev1.Namespace, tenant *platformv1alpha1.Tenant) error {
	if namespace.Labels[managedByLabel] != managedByValue ||
		namespace.Labels[tenantNameLabel] != tenant.Name ||
		namespace.Annotations[tenantUIDAnnot] != string(tenant.UID) {
		return &ownershipConflictError{err: fmt.Errorf("Namespace %q ownership conflicts with Tenant %q UID %q", namespace.Name, tenant.Name, tenant.UID)}
	}
	return nil
}

func setMapValue(values *map[string]string, key, value string) {
	if *values == nil {
		*values = map[string]string{}
	}
	(*values)[key] = value
}

func (r *TenantReconciler) reconcileResourceQuota(ctx context.Context, tenant *platformv1alpha1.Tenant, policy profile.ResourcePolicy) error {
	key := types.NamespacedName{Name: resourceQuotaName, Namespace: tenant.Name}
	quota := &corev1.ResourceQuota{}
	if err := r.Get(ctx, key, quota); err != nil {
		if !apierrors.IsNotFound(err) {
			return fmt.Errorf("get ResourceQuota %q: %w", key, err)
		}
		quota = desiredResourceQuota(tenant, policy)
		if err := r.Create(ctx, quota); err == nil {
			return nil
		} else if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create ResourceQuota %q: %w", key, err)
		}
		if err := r.Get(ctx, key, quota); err != nil {
			return fmt.Errorf("get ResourceQuota %q after create race: %w", key, err)
		}
	}
	if err := validateManagedObjectOwnership("ResourceQuota", quota, tenant); err != nil {
		return err
	}

	before := quota.DeepCopy()
	reconcileDescriptiveMetadata(quota, tenant)
	quota.Spec.Hard = policy.Quota.DeepCopy()
	if apiequality.Semantic.DeepEqual(before.Labels, quota.Labels) &&
		apiequality.Semantic.DeepEqual(before.Spec.Hard, quota.Spec.Hard) {
		return nil
	}
	if err := r.Patch(ctx, quota, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("patch ResourceQuota %q: %w", key, err)
	}
	return nil
}

func desiredResourceQuota(tenant *platformv1alpha1.Tenant, policy profile.ResourcePolicy) *corev1.ResourceQuota {
	return &corev1.ResourceQuota{
		ObjectMeta: managedObjectMeta(tenant, resourceQuotaName, tenant.Name),
		Spec:       corev1.ResourceQuotaSpec{Hard: policy.Quota.DeepCopy()},
	}
}

func (r *TenantReconciler) reconcileLimitRange(ctx context.Context, tenant *platformv1alpha1.Tenant, policy profile.ResourcePolicy) error {
	key := types.NamespacedName{Name: limitRangeName, Namespace: tenant.Name}
	limits := &corev1.LimitRange{}
	if err := r.Get(ctx, key, limits); err != nil {
		if !apierrors.IsNotFound(err) {
			return fmt.Errorf("get LimitRange %q: %w", key, err)
		}
		limits = desiredLimitRange(tenant, policy)
		if err := r.Create(ctx, limits); err == nil {
			return nil
		} else if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create LimitRange %q: %w", key, err)
		}
		if err := r.Get(ctx, key, limits); err != nil {
			return fmt.Errorf("get LimitRange %q after create race: %w", key, err)
		}
	}
	if err := validateManagedObjectOwnership("LimitRange", limits, tenant); err != nil {
		return err
	}

	before := limits.DeepCopy()
	reconcileDescriptiveMetadata(limits, tenant)
	limits.Spec.Limits = desiredLimitItems(policy)
	if apiequality.Semantic.DeepEqual(before.Labels, limits.Labels) &&
		apiequality.Semantic.DeepEqual(before.Spec.Limits, limits.Spec.Limits) {
		return nil
	}
	if err := r.Patch(ctx, limits, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("patch LimitRange %q: %w", key, err)
	}
	return nil
}

func desiredLimitRange(tenant *platformv1alpha1.Tenant, policy profile.ResourcePolicy) *corev1.LimitRange {
	return &corev1.LimitRange{
		ObjectMeta: managedObjectMeta(tenant, limitRangeName, tenant.Name),
		Spec:       corev1.LimitRangeSpec{Limits: desiredLimitItems(policy)},
	}
}

func desiredLimitItems(policy profile.ResourcePolicy) []corev1.LimitRangeItem {
	return []corev1.LimitRangeItem{{
		Type:           corev1.LimitTypeContainer,
		DefaultRequest: policy.DefaultRequest.DeepCopy(),
		Default:        policy.Default.DeepCopy(),
	}}
}

func validateManagedObjectOwnership(kind string, object client.Object, tenant *platformv1alpha1.Tenant) error {
	if object.GetLabels()[managedByLabel] != managedByValue ||
		object.GetLabels()[tenantNameLabel] != tenant.Name ||
		object.GetAnnotations()[tenantUIDAnnot] != string(tenant.UID) {
		return &ownershipConflictError{err: fmt.Errorf("%s %q ownership conflicts with Tenant %q UID %q", kind, object.GetName(), tenant.Name, tenant.UID)}
	}
	return nil
}

func reconcileDescriptiveMetadata(object client.Object, tenant *platformv1alpha1.Tenant) {
	labels := object.GetLabels()
	setMapValue(&labels, tenantTeamLabel, tenant.Spec.Owner.Team)
	setMapValue(&labels, tenantEnvLabel, string(tenant.Spec.Environment))
	object.SetLabels(labels)
}

func (r *TenantReconciler) reconcileRole(ctx context.Context, tenant *platformv1alpha1.Tenant, policy profile.AccessPolicy) error {
	key := types.NamespacedName{Name: tenantRoleName, Namespace: tenant.Name}
	role := &rbacv1.Role{}
	if err := r.Get(ctx, key, role); err != nil {
		if !apierrors.IsNotFound(err) {
			return fmt.Errorf("get Role %q: %w", key, err)
		}
		role = desiredRole(tenant, policy)
		if err := r.Create(ctx, role); err == nil {
			return nil
		} else if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create Role %q: %w", key, err)
		}
		if err := r.Get(ctx, key, role); err != nil {
			return fmt.Errorf("get Role %q after create race: %w", key, err)
		}
	}
	if err := validateManagedObjectOwnership("Role", role, tenant); err != nil {
		return err
	}
	before := role.DeepCopy()
	reconcileDescriptiveMetadata(role, tenant)
	role.Rules = append([]rbacv1.PolicyRule(nil), policy.Rules...)
	if apiequality.Semantic.DeepEqual(before.Labels, role.Labels) && apiequality.Semantic.DeepEqual(before.Rules, role.Rules) {
		return nil
	}
	if err := r.Patch(ctx, role, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("patch Role %q: %w", key, err)
	}
	return nil
}

func desiredRole(tenant *platformv1alpha1.Tenant, policy profile.AccessPolicy) *rbacv1.Role {
	return &rbacv1.Role{
		ObjectMeta: managedObjectMeta(tenant, tenantRoleName, tenant.Name),
		Rules:      append([]rbacv1.PolicyRule(nil), policy.Rules...),
	}
}

func (r *TenantReconciler) reconcileRoleBinding(ctx context.Context, tenant *platformv1alpha1.Tenant) error {
	key := types.NamespacedName{Name: tenantBindingName, Namespace: tenant.Name}
	binding := &rbacv1.RoleBinding{}
	if err := r.Get(ctx, key, binding); err != nil {
		if !apierrors.IsNotFound(err) {
			return fmt.Errorf("get RoleBinding %q: %w", key, err)
		}
		binding = desiredRoleBinding(tenant)
		if err := r.Create(ctx, binding); err == nil {
			return nil
		} else if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create RoleBinding %q: %w", key, err)
		}
		if err := r.Get(ctx, key, binding); err != nil {
			return fmt.Errorf("get RoleBinding %q after create race: %w", key, err)
		}
	}
	if err := validateManagedObjectOwnership("RoleBinding", binding, tenant); err != nil {
		return err
	}
	desired := desiredRoleBinding(tenant)
	if binding.RoleRef != desired.RoleRef {
		return &ownershipConflictError{err: fmt.Errorf("RoleBinding %q roleRef conflicts with platform role %q", key, tenantRoleName)}
	}
	before := binding.DeepCopy()
	reconcileDescriptiveMetadata(binding, tenant)
	binding.Subjects = append([]rbacv1.Subject(nil), desired.Subjects...)
	if apiequality.Semantic.DeepEqual(before.Labels, binding.Labels) && apiequality.Semantic.DeepEqual(before.Subjects, binding.Subjects) {
		return nil
	}
	if err := r.Patch(ctx, binding, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("patch RoleBinding %q: %w", key, err)
	}
	return nil
}

func desiredRoleBinding(tenant *platformv1alpha1.Tenant) *rbacv1.RoleBinding {
	return &rbacv1.RoleBinding{
		ObjectMeta: managedObjectMeta(tenant, tenantBindingName, tenant.Name),
		Subjects: []rbacv1.Subject{{
			Kind: rbacv1.GroupKind, APIGroup: rbacv1.GroupName, Name: identity.TeamGroup(tenant.Spec.Owner.Team),
		}},
		RoleRef: rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: tenantRoleName},
	}
}

func (r *TenantReconciler) reconcileNetworkPolicy(ctx context.Context, tenant *platformv1alpha1.Tenant, desired *networkingv1.NetworkPolicy) error {
	key := types.NamespacedName{Name: desired.Name, Namespace: desired.Namespace}
	policy := &networkingv1.NetworkPolicy{}
	if err := r.Get(ctx, key, policy); err != nil {
		if !apierrors.IsNotFound(err) {
			return fmt.Errorf("get NetworkPolicy %q: %w", key, err)
		}
		if err := r.Create(ctx, desired); err == nil {
			return nil
		} else if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create NetworkPolicy %q: %w", key, err)
		}
		if err := r.Get(ctx, key, policy); err != nil {
			return fmt.Errorf("get NetworkPolicy %q after create race: %w", key, err)
		}
	}
	if err := validateManagedObjectOwnership("NetworkPolicy", policy, tenant); err != nil {
		return err
	}
	before := policy.DeepCopy()
	reconcileDescriptiveMetadata(policy, tenant)
	policy.Spec = *desired.Spec.DeepCopy()
	if apiequality.Semantic.DeepEqual(before.Labels, policy.Labels) && apiequality.Semantic.DeepEqual(before.Spec, policy.Spec) {
		return nil
	}
	if err := r.Patch(ctx, policy, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("patch NetworkPolicy %q: %w", key, err)
	}
	return nil
}

func desiredNetworkPolicies(tenant *platformv1alpha1.Tenant, connectivity profile.NetworkPolicySet) []*networkingv1.NetworkPolicy {
	allPods := metav1.LabelSelector{}
	policyTypes := []networkingv1.PolicyType{networkingv1.PolicyTypeIngress, networkingv1.PolicyTypeEgress}
	protocolUDP, protocolTCP := corev1.ProtocolUDP, corev1.ProtocolTCP
	port53 := intstr.FromInt32(53)
	dnsNamespace := &metav1.LabelSelector{MatchLabels: map[string]string{"kubernetes.io/metadata.name": "kube-system"}}
	localPods := &metav1.LabelSelector{}
	return []*networkingv1.NetworkPolicy{
		{ObjectMeta: managedObjectMeta(tenant, defaultDenyName, tenant.Name), Spec: networkingv1.NetworkPolicySpec{
			PodSelector: allPods, PolicyTypes: policyTypes,
			Ingress: []networkingv1.NetworkPolicyIngressRule{}, Egress: []networkingv1.NetworkPolicyEgressRule{},
		}},
		{ObjectMeta: managedObjectMeta(tenant, allowDNSName, tenant.Name), Spec: networkingv1.NetworkPolicySpec{
			PodSelector: allPods, PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
			Egress: []networkingv1.NetworkPolicyEgressRule{{
				To:    []networkingv1.NetworkPolicyPeer{{NamespaceSelector: dnsNamespace}},
				Ports: []networkingv1.NetworkPolicyPort{{Protocol: &protocolUDP, Port: &port53}, {Protocol: &protocolTCP, Port: &port53}},
			}},
		}},
		{ObjectMeta: managedObjectMeta(tenant, allowLocalName, tenant.Name), Spec: networkingv1.NetworkPolicySpec{
			PodSelector: allPods, PolicyTypes: policyTypes,
			Ingress: []networkingv1.NetworkPolicyIngressRule{{From: []networkingv1.NetworkPolicyPeer{{PodSelector: localPods}}}},
			Egress:  []networkingv1.NetworkPolicyEgressRule{{To: []networkingv1.NetworkPolicyPeer{{PodSelector: localPods}}}},
		}},
		{ObjectMeta: managedObjectMeta(tenant, connectivityName, tenant.Name), Spec: networkingv1.NetworkPolicySpec{
			PodSelector: allPods, PolicyTypes: policyTypes, Ingress: connectivity.Ingress, Egress: connectivity.Egress,
		}},
	}
}

func requestsForManagedObject(_ context.Context, object client.Object) []reconcile.Request {
	labels := object.GetLabels()
	if labels[managedByLabel] != managedByValue || labels[tenantNameLabel] == "" {
		return nil
	}
	return []reconcile.Request{{NamespacedName: types.NamespacedName{Name: labels[tenantNameLabel]}}}
}

// SetupWithManager sets up the controller with the Manager.
func (r *TenantReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&platformv1alpha1.Tenant{}).
		Watches(&corev1.Namespace{}, handler.EnqueueRequestsFromMapFunc(requestsForManagedObject)).
		Watches(&corev1.ResourceQuota{}, handler.EnqueueRequestsFromMapFunc(requestsForManagedObject)).
		Watches(&corev1.LimitRange{}, handler.EnqueueRequestsFromMapFunc(requestsForManagedObject)).
		Watches(&rbacv1.Role{}, handler.EnqueueRequestsFromMapFunc(requestsForManagedObject)).
		Watches(&rbacv1.RoleBinding{}, handler.EnqueueRequestsFromMapFunc(requestsForManagedObject)).
		Watches(&networkingv1.NetworkPolicy{}, handler.EnqueueRequestsFromMapFunc(requestsForManagedObject)).
		Named("tenant").
		Complete(r)
}
