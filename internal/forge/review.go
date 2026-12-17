package forge

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/go-github/v93/github"

	"github.com/jonasz-lasut/provider-factory/internal/poll"
	"github.com/jonasz-lasut/provider-factory/internal/review"
)

// Review reads a pull request with everything that people wrote on it.
func (g *GitHub) Review(ctx context.Context, number int) (review.PullRequest, error) {
	raw, _, err := g.client.PullRequests.Get(ctx, g.owner, g.name, number)
	if err != nil {
		return review.PullRequest{}, fmt.Errorf("cannot read pull request %d: %w", number, err)
	}
	p := review.PullRequest{
		Open: raw.GetState() == "open", Author: raw.GetUser().GetLogin(),
		Branch: raw.GetHead().GetRef(), Head: raw.GetHead().GetSHA(),
		SameRepository: strings.EqualFold(raw.GetHead().GetRepo().GetFullName(), g.owner+"/"+g.name),
		Title:          raw.GetTitle(), Body: raw.GetBody(),
	}
	for _, l := range raw.Labels {
		p.Labels = append(p.Labels, l.GetName())
	}
	for c, err := range g.client.Issues.ListCommentsIter(ctx, g.owner, g.name, number, &github.IssueListCommentsOptions{ListOptions: github.ListOptions{PerPage: 100}}) {
		if err != nil {
			return p, fmt.Errorf("cannot list the comments on %d: %w", number, err)
		}
		p.Comments = append(p.Comments, review.Comment{
			ID: c.GetID(), Author: c.GetUser().GetLogin(), Body: c.GetBody(), URL: c.GetHTMLURL(), At: c.GetUpdatedAt().Time,
		})
	}
	submitted := map[int64]time.Time{}
	for r, err := range g.client.PullRequests.ListReviewsIter(ctx, g.owner, g.name, number, &github.ListOptions{PerPage: 100}) {
		if err != nil {
			return p, fmt.Errorf("cannot list the reviews of %d: %w", number, err)
		}
		submitted[r.GetID()] = r.GetSubmittedAt().Time
		p.Comments = append(p.Comments, review.Comment{
			ID: r.GetID(), Author: r.GetUser().GetLogin(), Body: r.GetBody(), URL: r.GetHTMLURL(), At: r.GetSubmittedAt().Time,
		})
	}
	for c, err := range g.client.PullRequests.ListCommentsIter(ctx, g.owner, g.name, number, &github.PullRequestListCommentsOptions{ListOptions: github.ListOptions{PerPage: 100}}) {
		if err != nil {
			return p, fmt.Errorf("cannot list the comments on the code of %d: %w", number, err)
		}
		line := c.GetLine()
		if line == 0 { // The code changed since.
			line = c.GetOriginalLine()
		}
		// A comment is as old as its draft, but nobody sees it before the review
		// is submitted.
		at := c.GetUpdatedAt().Time
		if s := submitted[c.GetPullRequestReviewID()]; s.After(at) {
			at = s
		}
		p.Comments = append(p.Comments, review.Comment{
			ID: c.GetID(), Author: c.GetUser().GetLogin(), Body: c.GetBody(), URL: c.GetHTMLURL(), At: at,
			Path: c.GetPath(), Line: line, Diff: c.GetDiffHunk(),
		})
	}
	return p, nil
}

// OpenPullRequests lists the open pull requests from branches with a prefix.
func (g *GitHub) OpenPullRequests(ctx context.Context, prefix string) ([]int, error) {
	var numbers []int
	opts := &github.PullRequestListOptions{State: "open", ListOptions: github.ListOptions{PerPage: 100}}
	for pr, err := range g.client.PullRequests.ListIter(ctx, g.owner, g.name, opts) {
		if err != nil {
			return nil, fmt.Errorf("cannot list pull requests: %w", err)
		}
		if strings.HasPrefix(pr.GetHead().GetRef(), prefix) {
			numbers = append(numbers, pr.GetNumber())
		}
	}
	return numbers, nil
}

// ChangedIssues lists the open issues that changed since a time. Comments and
// labels are changes as well.
func (g *GitHub) ChangedIssues(ctx context.Context, since time.Time) ([]int, error) {
	var numbers []int
	opts := &github.IssueListByRepoOptions{State: "open", Since: since, Sort: "created", Direction: "asc", ListCursorOptions: github.ListCursorOptions{PerPage: 100}}
	for i, err := range g.client.Issues.ListByRepoIter(ctx, g.owner, g.name, opts) {
		if err != nil {
			return nil, fmt.Errorf("cannot list issues: %w", err)
		}
		if !i.IsPullRequest() {
			numbers = append(numbers, i.GetNumber())
		}
	}
	return numbers, nil
}

// Runs lists the runs of a workflow since a time.
func (g *GitHub) Runs(ctx context.Context, workflow string, since time.Time) ([]poll.Run, error) {
	var runs []poll.Run
	opts := &github.ListWorkflowRunsOptions{Created: ">=" + since.UTC().Format(time.RFC3339), ListOptions: github.ListOptions{PerPage: 100}}
	for r, err := range g.client.Actions.ListWorkflowRunsByFileNameIter(ctx, g.owner, g.name, workflow, opts) {
		if err != nil {
			return nil, fmt.Errorf("cannot list the runs of %s: %w", workflow, err)
		}
		runs = append(runs, poll.Run{Title: r.GetDisplayTitle(), At: r.GetCreatedAt().Time, Done: r.GetStatus() == "completed", Successful: r.GetConclusion() == "success"})
	}
	return runs, nil
}

// EditBody replaces the description of a pull request.
func (g *GitHub) EditBody(ctx context.Context, number int, body string) error {
	if _, _, err := g.client.PullRequests.Edit(ctx, g.owner, g.name, number, &github.PullRequest{Body: new(body)}); err != nil {
		return fmt.Errorf("cannot edit pull request %d: %w", number, err)
	}
	return nil
}

// ReplyOnLine answers a comment on a line in its thread.
func (g *GitHub) ReplyOnLine(ctx context.Context, number int, comment int64, body string) error {
	if _, _, err := g.client.PullRequests.CreateCommentInReplyTo(ctx, g.owner, g.name, number, body, comment); err != nil {
		return fmt.Errorf("cannot answer comment %d: %w", comment, err)
	}
	return nil
}

// EditComment replaces the text of a comment.
func (g *GitHub) EditComment(ctx context.Context, comment int64, body string) error {
	if _, _, err := g.client.Issues.UpdateComment(ctx, g.owner, g.name, comment, github.IssueCommentRequest{Body: body}); err != nil {
		return fmt.Errorf("cannot edit comment %d: %w", comment, err)
	}
	return nil
}
