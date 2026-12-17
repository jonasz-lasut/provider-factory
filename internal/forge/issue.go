package forge

import (
	"context"
	"fmt"

	"github.com/google/go-github/v93/github"

	"github.com/jonasz-lasut/provider-factory/internal/issue"
)

// Maintainers reads the owners files of a branch.
func (g *GitHub) Maintainers(ctx context.Context, branch string) (issue.Maintainers, error) {
	var codeowners, owners string
	for _, path := range []string{".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"} {
		var err error
		if codeowners, err = g.file(ctx, branch, path); err != nil {
			return nil, err
		}
		if codeowners != "" {
			break
		}
	}
	owners, err := g.file(ctx, branch, "OWNERS.md")
	if err != nil {
		return nil, err
	}
	m := issue.ParseMaintainers(codeowners, owners)
	if len(m) == 0 {
		return nil, fmt.Errorf("%s/%s names no person in CODEOWNERS or OWNERS.md", g.owner, g.name)
	}
	return m, nil
}

// file reads a file, or returns an empty string if it doesn't exist.
func (g *GitHub) file(ctx context.Context, ref, path string) (string, error) {
	file, _, _, err := g.client.Repositories.GetContents(ctx, g.owner, g.name, path, &github.RepositoryContentGetOptions{Ref: ref})
	if notFound(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", path, err)
	}
	content, err := file.GetContent()
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", path, err)
	}
	return content, nil
}

// Issue reads an issue with its comments and the history of its labels.
func (g *GitHub) Issue(ctx context.Context, number int) (issue.Issue, error) {
	raw, _, err := g.client.Issues.Get(ctx, g.owner, g.name, number)
	if err != nil {
		return issue.Issue{}, fmt.Errorf("cannot read issue %d: %w", number, err)
	}
	i := issue.Issue{
		Open: raw.GetState() == "open", IsPullRequest: raw.IsPullRequest(),
		Author: raw.GetUser().GetLogin(), Title: raw.GetTitle(), Body: raw.GetBody(),
	}
	for _, a := range raw.Assignees {
		i.Assignees = append(i.Assignees, a.GetLogin())
	}
	for _, l := range raw.Labels {
		i.Labels = append(i.Labels, l.GetName())
	}
	comments := &github.IssueListCommentsOptions{ListOptions: github.ListOptions{PerPage: 100}}
	for c, err := range g.client.Issues.ListCommentsIter(ctx, g.owner, g.name, number, comments) {
		if err != nil {
			return i, fmt.Errorf("cannot list the comments of issue %d: %w", number, err)
		}
		i.Comments = append(i.Comments, issue.Comment{Author: c.GetUser().GetLogin(), Body: c.GetBody(), At: c.GetCreatedAt().Time})
	}
	for e, err := range g.client.Issues.ListIssueEventsIter(ctx, g.owner, g.name, number, &github.ListOptions{PerPage: 100}) {
		if err != nil {
			return i, fmt.Errorf("cannot list the events of issue %d: %w", number, err)
		}
		if e.GetEvent() == "labeled" {
			i.Labeled = append(i.Labeled, issue.Labeled{Label: e.GetLabel().GetName(), By: e.GetActor().GetLogin(), At: e.GetCreatedAt().Time})
		}
	}
	prs, _, err := g.client.PullRequests.List(ctx, g.owner, g.name,
		&github.PullRequestListOptions{State: "all", Head: g.owner + ":" + issue.Branch(number)})
	if err != nil {
		return i, fmt.Errorf("cannot look for a pull request of issue %d: %w", number, err)
	}
	i.HasPullRequest = len(prs) > 0
	return i, nil
}
