.DEFAULT_GOAL := help

.PHONY: help status validate validate-operator validate-web test generate manifests demo demo-check resilience-check acceptance-live acceptance-live-check tenant-api-check tenant-controller-check namespace-controller-check resource-policy-check access-control-check network-policy-check tenant-status-check deletion-lifecycle-check reconciliation-hardening-check admission-control-check multi-tenancy-security-check operator-observability-check operator-ha-check developer-portal-check platform-api-check gitops-check events-check

help: ## Show available root orchestration targets
	@awk 'BEGIN {FS = ":.*## "; printf "Kubernetes Tenant Platform targets:\n"} /^[a-zA-Z_-]+:.*## / {printf "  %-12s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

status: ## Show stage, branch, remote, and worktree status
	@printf 'Stage 0: COMPLETE\nStage 1: COMPLETE\nStage 2: COMPLETE\nStage 3: COMPLETE\nStage 4: COMPLETE\nStage 5: COMPLETE\nStage 6: COMPLETE\nStage 7: COMPLETE\nStage 8: COMPLETE\nStage 9: COMPLETE\nStage 10: COMPLETE\nStage 11: COMPLETE\nStage 12: COMPLETE\nStage 12.5: COMPLETE\nStage 12.6: COMPLETE\nStage 13: COMPLETE\nStage 14: COMPLETE\nStage 15: SATISFIED EARLY (Stage 12.6)\nStage 16: SATISFIED EARLY (Stages 12.5/12.6)\nStage 17: COMPLETE\n'
	@printf 'Stage 18: COMPLETE\n'
	@printf 'Branch: '; git branch --show-current
	@printf 'Remotes:\n'; git remote -v
	@git status --short --branch

validate: validate-operator platform-api-check validate-web gitops-check events-check resilience-check ## Validate operator, API, portal, GitOps, events, and resilience contracts

validate-operator: tenant-api-check tenant-controller-check namespace-controller-check resource-policy-check access-control-check network-policy-check tenant-status-check deletion-lifecycle-check reconciliation-hardening-check admission-control-check multi-tenancy-security-check operator-observability-check operator-ha-check ## Validate Stage 0-13 contracts
	@./scripts/validation/validate-repository.sh

validate-web: developer-portal-check ## Validate Stage 12.5 without invoking Go linking

demo: ## Run the infrastructure-free local portal demo
	@cd apps/web && npm run dev:mock

demo-check: ## Test demo provider and explicit client selection without a server
	@cd apps/web && npm test -- src/platform/platform-client.test.ts src/platform/demo/client.test.ts

resilience-check: demo-check ## Validate Stage 18 deterministic resilience boundaries
	@./scripts/validation/validate-resilience.sh

acceptance-live: ## Run Stage 19 against an isolated Kind cluster (destructive to that named cluster only)
	@./scripts/acceptance/stage-19-live-kubernetes.sh

acceptance-live-check: ## Statically validate the Stage 19 harness without creating a cluster
	@./scripts/validation/validate-stage-19-acceptance.sh

test: ## Run operator tests through the Kubebuilder Makefile
	@$(MAKE) -C operator test

generate: ## Delegate deepcopy generation to the operator
	@$(MAKE) -C operator generate

manifests: ## Delegate CRD and RBAC generation to the operator
	@$(MAKE) -C operator manifests

tenant-api-check: ## Validate the generated Tenant CRD and schema contract
	@./scripts/validation/validate-tenant-api.sh

tenant-controller-check: ## Validate the Stage 2 Tenant controller and least-privilege RBAC
	@./scripts/validation/validate-tenant-controller.sh

namespace-controller-check: ## Validate Stage 3 Namespace ownership, RBAC, and lifecycle boundaries
	@./scripts/validation/validate-namespace-controller.sh

resource-policy-check: ## Validate Stage 4 profiles, capacity reconciliation, and RBAC
	@./scripts/validation/validate-resource-policy.sh

access-control-check: ## Validate Stage 5 group identity, access profiles, and RBAC
	@./scripts/validation/validate-access-control.sh

network-policy-check: ## Validate Stage 6 isolation profiles, policies, and RBAC
	@./scripts/validation/validate-network-policy.sh

tenant-status-check: ## Validate Stage 7 capability status, generation semantics, and RBAC
	@./scripts/validation/validate-tenant-status.sh

deletion-lifecycle-check: ## Validate Stage 8 retain and guarded deletion lifecycle
	@./scripts/validation/validate-deletion-lifecycle.sh

reconciliation-hardening-check: ## Validate Stage 9 convergence, race, and destructive-read invariants
	@./scripts/validation/validate-reconciliation-hardening.sh

admission-control-check: ## Validate Stage 10 DELETE-only admission and TLS manifests
	@./scripts/validation/validate-admission-control.sh

multi-tenancy-security-check: ## Validate Stage 11 PSA, Tenant RBAC, and operator security boundaries
	@./scripts/validation/validate-multi-tenancy-security.sh

operator-observability-check: ## Validate Stage 12 metrics cardinality and optional monitoring artifacts
	@./scripts/validation/validate-operator-observability.sh

operator-ha-check: ## Validate Stage 13 leader election and manager HA topology
	@./scripts/validation/validate-operator-ha.sh

developer-portal-check: ## Validate Stage 12.5 portal contracts and production build
	@./scripts/validation/validate-developer-portal.sh

platform-api-check: ## Validate Stage 12.6 API, contract, RBAC, and deployment boundaries
	@./scripts/validation/validate-platform-api.sh

gitops-check: ## Validate Stage 14 Tenant source-of-truth and Argo CD boundaries
	@./scripts/validation/validate-gitops.sh

events-check: ## Validate Stage 17 durable audit and lifecycle event boundaries
	@./scripts/validation/validate-events.sh
