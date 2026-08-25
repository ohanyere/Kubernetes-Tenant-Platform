.DEFAULT_GOAL := help

.PHONY: help status validate test

help: ## Show available root orchestration targets
	@awk 'BEGIN {FS = ":.*## "; printf "Kubernetes Tenant Platform targets:\n"} /^[a-zA-Z_-]+:.*## / {printf "  %-12s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

status: ## Show stage, branch, remote, and worktree status
	@printf 'Stage 0: IMPLEMENTED\nTenant API: NOT STARTED\nController: NOT STARTED\nPortal: PLANNED\nPlatform API: PLANNED\n'
	@printf 'Branch: '; git branch --show-current
	@printf 'Remotes:\n'; git remote -v
	@git status --short --branch

validate: ## Validate Stage 0 repository boundaries and Go module integrity
	@./scripts/validation/validate-repository.sh

test: ## Run operator tests through the Kubebuilder Makefile
	@$(MAKE) -C operator test

