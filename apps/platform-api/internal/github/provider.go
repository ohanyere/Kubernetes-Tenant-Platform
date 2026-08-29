package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"example.invalid/kubernetes-tenant-platform/platform-api/internal/desiredstate"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/events"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/problem"
)

type TokenSource interface {
	Token(context.Context) (string, error)
}
type FileTokenSource struct{ Path string }

func (s FileTokenSource) Token(context.Context) (string, error) {
	b, e := os.ReadFile(s.Path)
	if e != nil {
		return "", fmt.Errorf("read GitHub installation token: %w", e)
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return "", errors.New("GitHub installation token file is empty")
	}
	return v, nil
}

type StaticDevelopmentToken string

func (s StaticDevelopmentToken) Token(context.Context) (string, error) {
	if s == "" {
		return "", errors.New("development GitHub token is empty")
	}
	return string(s), nil
}

type Provider struct {
	baseURL, owner, repo string
	http                 *http.Client
	tokens               TokenSource
}

func New(baseURL, owner, repo string, c *http.Client, t TokenSource) *Provider {
	return &Provider{strings.TrimRight(baseURL, "/"), owner, repo, c, t}
}
func (p *Provider) endpoint(suffix string) string {
	return fmt.Sprintf("%s/repos/%s/%s%s", p.baseURL, url.PathEscape(p.owner), url.PathEscape(p.repo), suffix)
}
func (p *Provider) do(ctx context.Context, method, suffix string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, e := json.Marshal(in)
		if e != nil {
			return e
		}
		body = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, p.endpoint(suffix), body)
	if e != nil {
		return e
	}
	token, e := p.tokens.Token(ctx)
	if e != nil {
		return problem.New(503, "dependency_unavailable", "GitHub authentication is unavailable.")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, e := p.http.Do(req)
	if e != nil {
		return problem.New(503, "dependency_unavailable", "GitHub is unavailable.")
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		if resp.StatusCode == 409 {
			return problem.New(409, "conflict", "The Git repository changed concurrently.")
		}
		if resp.StatusCode == 422 {
			return desiredstate.ErrAlreadyExists
		}
		if resp.StatusCode == 404 {
			return problem.New(404, "not_found", "The configured Git repository object was not found.")
		}
		if resp.StatusCode == 403 || resp.StatusCode == 429 {
			return problem.New(503, "dependency_unavailable", "GitHub rejected the request or rate limit is exhausted.")
		}
		return problem.New(503, "dependency_unavailable", "GitHub could not complete the desired-state change.")
	}
	if out != nil && json.NewDecoder(resp.Body).Decode(out) != nil {
		return problem.New(503, "dependency_unavailable", "GitHub returned an invalid response.")
	}
	return nil
}
func (p *Provider) DefaultBranchHead(ctx context.Context, branch string) (string, error) {
	var v struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	e := p.do(ctx, "GET", "/git/ref/heads/"+url.PathEscape(branch), nil, &v)
	return v.Object.SHA, e
}
func escapePath(v string) string {
	parts := strings.Split(v, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}
func (p *Provider) GetFile(ctx context.Context, path, ref string) (desiredstate.File, error) {
	var v struct{ SHA, Content string }
	e := p.do(ctx, "GET", "/contents/"+escapePath(path)+"?ref="+url.QueryEscape(ref), nil, &v)
	if e != nil {
		var pe *problem.Error
		if errors.As(e, &pe) && pe.Status == 404 {
			return desiredstate.File{Exists: false}, nil
		}
		return desiredstate.File{}, e
	}
	b, e := base64.StdEncoding.DecodeString(strings.ReplaceAll(v.Content, "\n", ""))
	return desiredstate.File{Content: b, SHA: v.SHA, Exists: true}, e
}
func (p *Provider) CreateBranch(ctx context.Context, branch, base string) error {
	return p.do(ctx, "POST", "/git/refs", map[string]string{"ref": "refs/heads/" + branch, "sha": base}, nil)
}
func (p *Provider) PutFile(ctx context.Context, path, branch string, content []byte, sha, message string) (string, error) {
	in := map[string]string{"message": message, "content": base64.StdEncoding.EncodeToString(content), "branch": branch}
	if sha != "" {
		in["sha"] = sha
	}
	var v struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	e := p.do(ctx, "PUT", "/contents/"+escapePath(path), in, &v)
	return v.Commit.SHA, e
}
func (p *Provider) DeleteFile(ctx context.Context, path, branch, sha, message string) (string, error) {
	var v struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	e := p.do(ctx, "DELETE", "/contents/"+escapePath(path), map[string]string{"message": message, "sha": sha, "branch": branch}, &v)
	return v.Commit.SHA, e
}
func (p *Provider) FindPullRequest(ctx context.Context, branch string) (*desiredstate.PullRequest, error) {
	var v []struct {
		Number   int     `json:"number"`
		State    string  `json:"state"`
		MergedAt *string `json:"merged_at"`
		HTMLURL  string  `json:"html_url"`
		Head     struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	e := p.do(ctx, "GET", "/pulls?state=all&head="+url.QueryEscape(p.owner+":"+branch), nil, &v)
	if e != nil {
		return nil, e
	}
	if len(v) == 0 {
		return nil, nil
	}
	return &desiredstate.PullRequest{ID: v[0].Number, State: v[0].State, Merged: v[0].MergedAt != nil, URL: v[0].HTMLURL, HeadSHA: v[0].Head.SHA}, nil
}
func (p *Provider) CreatePullRequest(ctx context.Context, head, base, title, body string) (desiredstate.PullRequest, error) {
	var v struct {
		Number  int    `json:"number"`
		State   string `json:"state"`
		HTMLURL string `json:"html_url"`
		Head    struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	e := p.do(ctx, "POST", "/pulls", map[string]string{"head": head, "base": base, "title": title, "body": body}, &v)
	return desiredstate.PullRequest{ID: v.Number, State: v.State, URL: v.HTMLURL, HeadSHA: v.Head.SHA}, e
}

func (p *Provider) InspectChange(ctx context.Context, reference string) (events.ChangeState, error) {
	if !strings.HasPrefix(reference, "pr-") {
		return events.ChangeFailed, problem.Validation("The GitOps change reference is invalid.")
	}
	number, err := strconv.Atoi(strings.TrimPrefix(reference, "pr-"))
	if err != nil || number < 1 {
		return events.ChangeFailed, problem.Validation("The GitOps change reference is invalid.")
	}
	var v struct {
		State  string `json:"state"`
		Merged bool   `json:"merged"`
	}
	if err = p.do(ctx, "GET", fmt.Sprintf("/pulls/%d", number), nil, &v); err != nil {
		return "", err
	}
	if v.Merged {
		return events.ChangeMerged, nil
	}
	if v.State == "closed" {
		return events.ChangeRejected, nil
	}
	return events.ChangeAwaitingMerge, nil
}
