package desiredstate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"example.invalid/kubernetes-tenant-platform/platform-api/internal/api"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/problem"
)

var ErrAlreadyExists = errors.New("already exists")

type File struct {
	Content []byte
	SHA     string
	Exists  bool
}
type PullRequest struct {
	ID           int
	State        string
	Merged       bool
	URL, HeadSHA string
}
type RepositoryProvider interface {
	DefaultBranchHead(context.Context, string) (string, error)
	GetFile(context.Context, string, string) (File, error)
	CreateBranch(context.Context, string, string) error
	PutFile(context.Context, string, string, []byte, string, string) (string, error)
	DeleteFile(context.Context, string, string, string, string) (string, error)
	FindPullRequest(context.Context, string) (*PullRequest, error)
	CreatePullRequest(context.Context, string, string, string, string) (PullRequest, error)
}
type GitOpsWriter struct {
	provider            RepositoryProvider
	root, defaultBranch string
	now                 func() time.Time
}

func NewGitOpsWriter(p RepositoryProvider, root, defaultBranch string) *GitOpsWriter {
	return &GitOpsWriter{provider: p, root: root, defaultBranch: defaultBranch, now: time.Now}
}
func (w *GitOpsWriter) Propose(ctx context.Context, r Request) (api.TenantChange, error) {
	if r.Intent == nil {
		return api.TenantChange{}, problem.Validation("Tenant intent is required for a GitOps change.")
	}
	manifestPath, err := TenantPath(w.root, *r.Intent, r.TenantName)
	if err != nil {
		return api.TenantChange{}, err
	}
	branch := Branch(r.Operation, r.TenantName, r.IdempotencyDigest)
	if existing, findErr := w.provider.FindPullRequest(ctx, branch); findErr != nil {
		return api.TenantChange{}, findErr
	} else if existing != nil {
		return changeFromPR(r, *existing, w.now()), nil
	}
	base, err := w.provider.DefaultBranchHead(ctx, w.defaultBranch)
	if err != nil {
		return api.TenantChange{}, err
	}
	file, err := w.provider.GetFile(ctx, manifestPath, w.defaultBranch)
	if err != nil {
		return api.TenantChange{}, err
	}
	if r.ExpectedRevision != "" && file.SHA != r.ExpectedRevision {
		return api.TenantChange{}, problem.New(409, "conflict", "The Git desired state changed; refresh before trying again.")
	}
	if r.Operation == Create && file.Exists {
		return api.TenantChange{}, problem.New(409, "conflict", "Tenant desired state already exists.")
	}
	if r.Operation != Create && !file.Exists {
		return api.TenantChange{}, problem.New(404, "not_found", "Tenant desired state was not found.")
	}
	message := fmt.Sprintf("%s Tenant %s", r.Operation, r.TenantName)
	var body []byte
	if r.Operation != Delete {
		body, err = RenderManifest(*r.Intent, r.TenantName)
		if err != nil {
			return api.TenantChange{}, err
		}
	}
	branchExists := false
	if err = w.provider.CreateBranch(ctx, branch, base); err != nil {
		if !errors.Is(err, ErrAlreadyExists) {
			return api.TenantChange{}, err
		}
		branchExists = true
	}
	var commit string
	if branchExists {
		branchFile, branchErr := w.provider.GetFile(ctx, manifestPath, branch)
		if branchErr != nil {
			return api.TenantChange{}, branchErr
		}
		alreadyApplied := r.Operation == Delete && !branchFile.Exists
		alreadyApplied = alreadyApplied || (r.Operation != Delete && branchFile.Exists && bytes.Equal(branchFile.Content, body))
		if !alreadyApplied {
			return api.TenantChange{}, problem.New(409, "conflict", "The deterministic GitOps branch contains a different change.")
		}
		commit, err = w.provider.DefaultBranchHead(ctx, branch)
	} else if r.Operation == Delete {
		commit, err = w.provider.DeleteFile(ctx, manifestPath, branch, file.SHA, message)
	} else {
		commit, err = w.provider.PutFile(ctx, manifestPath, branch, body, file.SHA, message)
	}
	if err != nil {
		return api.TenantChange{}, err
	}
	pr, err := w.provider.CreatePullRequest(ctx, branch, w.defaultBranch, message, "Platform API GitOps Tenant intent change. Runtime readiness remains in Kubernetes.")
	if errors.Is(err, ErrAlreadyExists) {
		existing, findErr := w.provider.FindPullRequest(ctx, branch)
		if findErr != nil {
			return api.TenantChange{}, findErr
		}
		if existing != nil {
			pr = *existing
			err = nil
		}
	}
	if err != nil {
		return api.TenantChange{}, err
	}
	pr.HeadSHA = commit
	return changeFromPR(r, pr, w.now()), nil
}
func changeFromPR(r Request, pr PullRequest, now time.Time) api.TenantChange {
	state := api.ChangeAwaitingMerge
	message := "The Tenant change is awaiting review and merge."
	if pr.Merged {
		state = api.ChangeSynchronizing
		message = "The change merged and is awaiting Argo CD and runtime reconciliation."
	} else if pr.State == "closed" {
		state = api.ChangeRejected
		message = "The Tenant change was closed without merge."
	}
	return api.TenantChange{ID: fmt.Sprintf("pr-%d", pr.ID), TenantID: r.TenantName, Operation: string(r.Operation), State: state, Message: message, URL: pr.URL, CommitSHA: pr.HeadSHA, SubmittedAt: now}
}
