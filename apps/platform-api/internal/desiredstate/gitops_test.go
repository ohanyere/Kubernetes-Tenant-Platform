package desiredstate

import (
	"context"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/api"
	"testing"
)

type fakeProvider struct {
	file                File
	branchFile          File
	pr                  *PullRequest
	branches, puts, prs int
	conflict            bool
	failPROnce          bool
}

func (f *fakeProvider) DefaultBranchHead(context.Context, string) (string, error) {
	return "base-sha", nil
}
func (f *fakeProvider) GetFile(_ context.Context, _ string, ref string) (File, error) {
	if ref != "main" {
		return f.branchFile, nil
	}
	return f.file, nil
}
func (f *fakeProvider) CreateBranch(context.Context, string, string) error {
	f.branches++
	if f.branches > 1 {
		return ErrAlreadyExists
	}
	return nil
}
func (f *fakeProvider) PutFile(context.Context, string, string, []byte, string, string) (string, error) {
	f.puts++
	if f.conflict {
		return "", apiConflict()
	}
	f.branchFile = File{Exists: true, Content: mustManifest()}
	return "commit-sha", nil
}
func (f *fakeProvider) DeleteFile(context.Context, string, string, string, string) (string, error) {
	f.puts++
	return "delete-sha", nil
}
func (f *fakeProvider) FindPullRequest(context.Context, string) (*PullRequest, error) {
	return f.pr, nil
}
func (f *fakeProvider) CreatePullRequest(context.Context, string, string, string, string) (PullRequest, error) {
	f.prs++
	if f.failPROnce {
		f.failPROnce = false
		return PullRequest{}, apiConflict()
	}
	f.pr = &PullRequest{ID: 42, State: "open", URL: "https://example.invalid/pull/42"}
	return *f.pr, nil
}
func mustManifest() []byte { b, _ := RenderManifest(intent(), "payments-staging"); return b }
func apiConflict() error   { return &testError{} }

type testError struct{}

func (*testError) Error() string { return "conflict" }
func TestGitOpsCreateAndRetryAreIdempotent(t *testing.T) {
	f := &fakeProvider{}
	w := NewGitOpsWriter(f, "tenants", "main")
	i := intent()
	r := Request{Operation: Create, TenantName: "payments-staging", Intent: &i, IdempotencyDigest: Digest("key", Create, "payments-staging", &i)}
	first, err := w.Propose(context.Background(), r)
	if err != nil || first.State != api.ChangeAwaitingMerge || f.branches != 1 || f.puts != 1 || f.prs != 1 {
		t.Fatalf("first=%#v err=%v", first, err)
	}
	second, err := w.Propose(context.Background(), r)
	if err != nil || second.ID != first.ID || f.puts != 1 || f.prs != 1 {
		t.Fatalf("retry duplicated change: %#v %v", second, err)
	}
}
func TestGitOpsUpdateUsesFileRevision(t *testing.T) {
	f := &fakeProvider{file: File{Exists: true, SHA: "newer"}}
	w := NewGitOpsWriter(f, "tenants", "main")
	i := intent()
	_, err := w.Propose(context.Background(), Request{Operation: Update, TenantName: "payments-staging", Intent: &i, IdempotencyDigest: "digest", ExpectedRevision: "older"})
	if err == nil {
		t.Fatal("stale Git revision accepted")
	}
}
func TestGitOpsDeleteRemovesOnlyManifest(t *testing.T) {
	f := &fakeProvider{file: File{Exists: true, SHA: "sha"}}
	w := NewGitOpsWriter(f, "tenants", "main")
	i := intent()
	c, err := w.Propose(context.Background(), Request{Operation: Delete, TenantName: "payments-staging", Intent: &i, IdempotencyDigest: "digest"})
	if err != nil || c.Operation != "delete" || f.puts != 1 {
		t.Fatalf("change=%#v err=%v", c, err)
	}
}
func TestPullRequestStates(t *testing.T) {
	i := intent()
	for _, tt := range []struct {
		pr   PullRequest
		want api.ChangeState
	}{{PullRequest{ID: 1, State: "closed"}, api.ChangeRejected}, {PullRequest{ID: 2, State: "closed", Merged: true}, api.ChangeSynchronizing}} {
		f := &fakeProvider{pr: &tt.pr}
		w := NewGitOpsWriter(f, "tenants", "main")
		c, err := w.Propose(context.Background(), Request{Operation: Update, TenantName: "payments-staging", Intent: &i, IdempotencyDigest: "x"})
		if err != nil || c.State != tt.want {
			t.Fatalf("state=%s err=%v", c.State, err)
		}
	}
}

func TestRetryAfterCommitDoesNotDuplicateCommit(t *testing.T) {
	f := &fakeProvider{failPROnce: true}
	w := NewGitOpsWriter(f, "tenants", "main")
	i := intent()
	r := Request{Operation: Create, TenantName: "payments-staging", Intent: &i, IdempotencyDigest: "partial"}
	if _, err := w.Propose(context.Background(), r); err == nil {
		t.Fatal("injected PR failure was not returned")
	}
	change, err := w.Propose(context.Background(), r)
	if err != nil || change.ID != "pr-42" || f.puts != 1 || f.prs != 2 {
		t.Fatalf("retry=%#v puts=%d prs=%d err=%v", change, f.puts, f.prs, err)
	}
}
