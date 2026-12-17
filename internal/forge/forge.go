// Package forge wraps the GitHub API calls of the factory.
package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/go-github/v93/github"
)

// GitHub is one repository on GitHub.
type GitHub struct {
	client      *github.Client
	owner, name string
}

// New returns a client for a repository. Reading a public repository needs no
// token.
func New(owner, name, token string, opts ...github.ClientOptionsFunc) (*GitHub, error) {
	if token != "" {
		opts = append(opts, github.WithAuthToken(token))
	}
	client, err := github.NewClient(opts...)
	if err != nil {
		return nil, fmt.Errorf("cannot create GitHub client: %w", err)
	}
	return &GitHub{client: client, owner: owner, name: name}, nil
}

func notFound(err error) bool {
	var e *github.ErrorResponse
	return errors.As(err, &e) && e.Response.StatusCode == http.StatusNotFound
}

// Branch returns the head commit of a branch, or an empty string if it doesn't
// exist.
func (g *GitHub) Branch(ctx context.Context, name string) (string, error) {
	ref, _, err := g.client.Git.GetRef(ctx, g.owner, g.name, "heads/"+name)
	if notFound(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("cannot read branch %s: %w", name, err)
	}
	return ref.GetObject().GetSHA(), nil
}

// Tag returns the commit of a tag, or an empty string if it doesn't exist.
func (g *GitHub) Tag(ctx context.Context, name string) (string, error) {
	ref, _, err := g.client.Git.GetRef(ctx, g.owner, g.name, "tags/"+name)
	if notFound(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("cannot read tag %s: %w", name, err)
	}
	if ref.GetObject().GetType() != "tag" {
		return ref.GetObject().GetSHA(), nil
	}
	tag, _, err := g.client.Git.GetTag(ctx, g.owner, g.name, ref.GetObject().GetSHA())
	if err != nil {
		return "", fmt.Errorf("cannot read tag %s: %w", name, err)
	}
	return tag.GetObject().GetSHA(), nil
}

// CreateTag creates an annotated tag.
func (g *GitHub) CreateTag(ctx context.Context, name, commit, message string) error {
	tag, _, err := g.client.Git.CreateTag(ctx, g.owner, g.name, github.CreateTag{Tag: name, Message: message, Object: commit, Type: "commit"})
	if err != nil {
		return fmt.Errorf("cannot create tag %s: %w", name, err)
	}
	if _, _, err := g.client.Git.CreateRef(ctx, g.owner, g.name, github.CreateRef{Ref: "refs/tags/" + name, SHA: tag.GetSHA()}); err != nil {
		return fmt.Errorf("cannot create tag %s: %w", name, err)
	}
	return nil
}

// LatestRun returns the newest run of a workflow for a commit. It reports false
// if there's none.
func (g *GitHub) LatestRun(ctx context.Context, workflow, commit string) (Run, bool, error) {
	runs, _, err := g.client.Actions.ListWorkflowRunsByFileName(ctx, g.owner, g.name, workflow,
		&github.ListWorkflowRunsOptions{HeadSHA: commit, ListOptions: github.ListOptions{PerPage: 1}})
	if err != nil {
		return Run{}, false, fmt.Errorf("cannot list runs of %s: %w", workflow, err)
	}
	if len(runs.WorkflowRuns) == 0 {
		return Run{}, false, nil
	}
	return newRun(runs.WorkflowRuns[0]), true, nil
}

// Releases lists the tags of all releases that aren't drafts or pre-releases.
func (g *GitHub) Releases(ctx context.Context) ([]string, error) {
	var tags []string
	for r, err := range g.client.Repositories.ListReleasesIter(ctx, g.owner, g.name, &github.ListOptions{PerPage: 100}) {
		if err != nil {
			return nil, fmt.Errorf("cannot list releases of %s/%s: %w", g.owner, g.name, err)
		}
		if !r.GetDraft() && !r.GetPrerelease() {
			tags = append(tags, r.GetTagName())
		}
	}
	return tags, nil
}

// HasRelease reports whether a tag has a GitHub release.
func (g *GitHub) HasRelease(ctx context.Context, tag string) (bool, error) {
	_, _, err := g.client.Repositories.GetReleaseByTag(ctx, g.owner, g.name, tag)
	if notFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("cannot read release %s: %w", tag, err)
	}
	return true, nil
}

// PullRequest is a pull request of the repository.
type PullRequest struct {
	Number int
	URL    string
}

// PullRequestOf returns the merged pull request that a commit came with. It's
// empty for a commit that was pushed directly.
func (g *GitHub) PullRequestOf(ctx context.Context, commit string) (PullRequest, error) {
	prs, _, err := g.client.PullRequests.ListPullRequestsWithCommit(ctx, g.owner, g.name, commit, nil)
	if err != nil {
		return PullRequest{}, fmt.Errorf("cannot find the pull request of %s: %w", commit, err)
	}
	for _, pr := range prs {
		if pr.MergedAt != nil {
			return PullRequest{Number: pr.GetNumber(), URL: pr.GetHTMLURL()}, nil
		}
	}
	return PullRequest{}, nil
}

// Proposal is a pull request of the factory.
type Proposal struct {
	PullRequest
	Branch string
	Open   bool
	Merged bool
}

// Proposals lists the pull requests from branches of the repository itself with
// a prefix, newest first.
func (g *GitHub) Proposals(ctx context.Context, prefix string) ([]Proposal, error) {
	var found []Proposal
	opts := &github.PullRequestListOptions{State: "all", ListOptions: github.ListOptions{PerPage: 100}}
	for pr, err := range g.client.PullRequests.ListIter(ctx, g.owner, g.name, opts) {
		if err != nil {
			return nil, fmt.Errorf("cannot list pull requests: %w", err)
		}
		head := pr.GetHead()
		if strings.HasPrefix(head.GetRef(), prefix) && head.GetUser().GetLogin() == g.owner {
			found = append(found, Proposal{
				PullRequest: PullRequest{Number: pr.GetNumber(), URL: pr.GetHTMLURL()},
				Branch:      head.GetRef(), Open: pr.GetState() == "open", Merged: pr.MergedAt != nil,
			})
		}
	}
	return found, nil
}

// CreatePullRequest opens a pull request.
func (g *GitHub) CreatePullRequest(ctx context.Context, branch, base, title, body string) (PullRequest, error) {
	pr, _, err := g.client.PullRequests.Create(ctx, g.owner, g.name, github.CreatePullRequest{Title: new(title), Head: branch, Base: base, Body: new(body)})
	if err != nil {
		return PullRequest{}, fmt.Errorf("cannot open a pull request for %s: %w", branch, err)
	}
	return PullRequest{Number: pr.GetNumber(), URL: pr.GetHTMLURL()}, nil
}

// AddLabels adds labels to an issue or a pull request.
func (g *GitHub) AddLabels(ctx context.Context, number int, labels ...string) error {
	if len(labels) == 0 {
		return nil
	}
	if _, _, err := g.client.Issues.AddLabelsToIssue(ctx, g.owner, g.name, number, labels); err != nil {
		return fmt.Errorf("cannot label %d: %w", number, err)
	}
	return nil
}

// RemoveLabels removes labels from an issue or a pull request.
func (g *GitHub) RemoveLabels(ctx context.Context, number int, labels ...string) error {
	for _, l := range labels {
		if _, err := g.client.Issues.RemoveLabelForIssue(ctx, g.owner, g.name, number, l); err != nil && !notFound(err) {
			return fmt.Errorf("cannot remove the label %s from %d: %w", l, number, err)
		}
	}
	return nil
}

// Comment writes a comment on an issue or a pull request.
func (g *GitHub) Comment(ctx context.Context, number int, body string) error {
	if _, _, err := g.client.Issues.CreateComment(ctx, g.owner, g.name, number, github.IssueCommentRequest{Body: body}); err != nil {
		return fmt.Errorf("cannot comment on %d: %w", number, err)
	}
	return nil
}

// PullRequestNotes returns GitHub's list of merged pull requests since a tag.
// The new tag doesn't have to exist.
func (g *GitHub) PullRequestNotes(ctx context.Context, tag, previous, commit string) (string, error) {
	req := github.GenerateNotesRequest{TagName: tag, TargetCommitish: new(commit)}
	if previous != "" {
		req.PreviousTagName = new(previous)
	}
	notes, _, err := g.client.Repositories.GenerateReleaseNotes(ctx, g.owner, g.name, req)
	if err != nil {
		return "", fmt.Errorf("cannot generate notes for %s: %w", tag, err)
	}
	return notes.Body, nil
}

// CreateRelease publishes a GitHub release for an existing tag.
func (g *GitHub) CreateRelease(ctx context.Context, tag, body string, prerelease bool) error {
	latest := "true"
	if prerelease {
		latest = "false"
	}
	_, _, err := g.client.Repositories.CreateRelease(ctx, g.owner, g.name, github.CreateReleaseRequest{
		TagName: tag, Name: new(tag), Body: new(body), Prerelease: new(prerelease), MakeLatest: new(latest),
	})
	if err != nil {
		return fmt.Errorf("cannot create release %s: %w", tag, err)
	}
	return nil
}

// Run is a workflow run.
type Run struct {
	ID         int64
	Commit     string
	Status     string
	Conclusion string
	URL        string
}

// Dispatch starts a workflow and returns the ID of its run.
func (g *GitHub) Dispatch(ctx context.Context, workflow, ref string, inputs map[string]any) (int64, error) {
	details, _, err := g.client.Actions.CreateWorkflowDispatchEventByFileName(ctx, g.owner, g.name, workflow,
		github.CreateWorkflowDispatchEventRequest{Ref: ref, Inputs: inputs, ReturnRunDetails: new(true)})
	if err != nil {
		return 0, fmt.Errorf("cannot start %s: %w", workflow, err)
	}
	if details.GetWorkflowRunID() == 0 {
		return 0, fmt.Errorf("cannot start %s: GitHub returned no run", workflow)
	}
	return details.GetWorkflowRunID(), nil
}

// Run reads a workflow run.
func (g *GitHub) Run(ctx context.Context, id int64) (Run, error) {
	run, _, err := g.client.Actions.GetWorkflowRunByID(ctx, g.owner, g.name, id)
	if err != nil {
		return Run{}, fmt.Errorf("cannot read run %d: %w", id, err)
	}
	return newRun(run), nil
}

func newRun(r *github.WorkflowRun) Run {
	return Run{ID: r.GetID(), Commit: r.GetHeadSHA(), Status: r.GetStatus(), Conclusion: r.GetConclusion(), URL: r.GetHTMLURL()}
}

// Cancel stops a workflow run.
func (g *GitHub) Cancel(ctx context.Context, id int64) error {
	_, err := g.client.Actions.CancelWorkflowRunByID(ctx, g.owner, g.name, id)
	var accepted *github.AcceptedError
	if err != nil && !errors.As(err, &accepted) {
		return fmt.Errorf("cannot cancel run %d: %w", id, err)
	}
	return nil
}
