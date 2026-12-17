package forge

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/go-github/v93/github"

	"github.com/jonasz-lasut/provider-factory/internal/upjet"
)

// Only GraphQL tells which pull request closed an issue.
const closer = `query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    issueOrPullRequest(number: $number) {
      ... on Issue {
        title closed stateReason
        timelineItems(itemTypes: CLOSED_EVENT, last: 1) { nodes { ... on ClosedEvent { closer {
          ... on PullRequest { merged mergeCommit { oid } }
          ... on Commit { oid }
        } } } }
      }
      ... on PullRequest { title closed merged mergeCommit { oid } }
    }
  }
}`

type change struct {
	Merged      bool   `json:"merged"`
	OID         string `json:"oid"`
	MergeCommit struct {
		OID string `json:"oid"`
	} `json:"mergeCommit"`
}

func (c change) commit() string {
	if c.Merged {
		return c.MergeCommit.OID
	}
	return c.OID
}

// Bug reads an issue or a pull request that describes a bug, and the commit
// that fixed it.
func (g *GitHub) Bug(ctx context.Context, number int) (upjet.Remote, error) {
	var answer struct {
		Data struct {
			Repository struct {
				Item *struct {
					change
					Title       string `json:"title"`
					Closed      bool   `json:"closed"`
					StateReason string `json:"stateReason"`
					Timeline    *struct {
						Nodes []struct {
							Closer change `json:"closer"`
						} `json:"nodes"`
					} `json:"timelineItems"`
				} `json:"issueOrPullRequest"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	body := map[string]any{"query": closer, "variables": map[string]any{"owner": g.owner, "name": g.name, "number": number}}
	req, err := g.client.NewRequest(ctx, http.MethodPost, "graphql", body)
	if err != nil {
		return upjet.Remote{}, fmt.Errorf("cannot read %d: %w", number, err)
	}
	if _, err := g.client.Do(req, &answer); err != nil {
		return upjet.Remote{}, fmt.Errorf("cannot read %d: %w", number, err)
	}
	item := answer.Data.Repository.Item
	if len(answer.Errors) > 0 || item == nil {
		return upjet.Remote{}, fmt.Errorf("cannot read %d: %+v", number, answer.Errors)
	}
	r := upjet.Remote{Title: item.Title, Closed: item.Closed, Commit: item.commit()}
	if item.Timeline == nil { // A pull request.
		r.Declined = item.Closed && !item.Merged
		return r, nil
	}
	r.Declined = item.Closed && item.StateReason != "COMPLETED"
	for _, n := range item.Timeline.Nodes {
		if item.Closed {
			r.Commit = n.Closer.commit()
		}
	}
	return r, nil
}

// OpenBugs lists the open issues with the label bug that were opened after a
// time, by number.
func (g *GitHub) OpenBugs(ctx context.Context, since time.Time) (map[int]string, error) {
	bugs := map[int]string{}
	opts := &github.IssueListByRepoOptions{State: "open", Labels: []string{"bug"}, ListCursorOptions: github.ListCursorOptions{PerPage: 100}}
	for i, err := range g.client.Issues.ListByRepoIter(ctx, g.owner, g.name, opts) {
		if err != nil {
			return nil, fmt.Errorf("cannot list bugs: %w", err)
		}
		if !i.IsPullRequest() && i.GetCreatedAt().After(since) {
			bugs[i.GetNumber()] = i.GetTitle()
		}
	}
	return bugs, nil
}
