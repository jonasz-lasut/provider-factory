// Package nightly plans and cuts nightly builds of the next minor version.
// Stable releases are up to the maintainers.
package nightly

import (
	"context"
	"fmt"

	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
	"github.com/jonasz-lasut/provider-factory/internal/version"
)

// Plan is everything that's needed to cut a nightly.
type Plan struct {
	// Cut is false if there's nothing to release.
	Cut    bool   `json:"cut"`
	Reason string `json:"reason"`
	// Version and Commit are empty if there's nothing to release.
	Version  string `json:"version,omitempty"`
	Commit   string `json:"commit,omitempty"`
	Branch   string `json:"branch"`
	Previous string `json:"previous,omitempty"`
	Notes    Scope  `json:"notes"`
}

// Published reports whether the package of a version exists.
type Published func(ctx context.Context, version string) (bool, error)

// NewPlan decides whether the main branch needs a nightly. It does if the
// package changed since the last nightly, or since the last stable version if
// that's newer.
func NewPlan(ctx context.Context, repo *git.Repo, p profile.Profile, published Published) (Plan, error) {
	head, err := repo.Commit(ctx, p.Branch)
	if err != nil {
		return Plan{}, err
	}
	tags, err := repo.Tags(ctx)
	if err != nil {
		return Plan{}, err
	}
	commits := map[version.Version]string{}
	var history version.History
	for tag, commit := range tags {
		if v, ok := version.Parse(tag); ok {
			commits[v] = commit
			history = append(history, v)
		}
	}

	next := history.NextNightly()
	previous, ok := history.LatestNightly()
	plan := Plan{Cut: true, Reason: "first nightly", Version: next.String(), Commit: head, Branch: p.Branch}
	if ok && commits[previous] == head {
		// An earlier attempt can have stopped after the tag. The publish workflow
		// builds the head of the branch, so it can only be finished while the tag is
		// there.
		done, err := published(ctx, previous.String())
		if err != nil {
			return Plan{}, err
		}
		if !done {
			plan.Version, plan.Reason = previous.String(), fmt.Sprintf("%s is tagged but not published", previous)
			history = history.Before(previous)
			if previous, ok = history.LatestNightly(); !ok {
				previous, ok = history.LatestStable()
			}
			return plan.describe(ctx, repo, p, history, commits, previous, ok)
		}
	}
	if !ok {
		previous, ok = history.LatestStable()
	}
	if ok {
		changes, err := impact.Assess(ctx, repo, p, commits[previous], head)
		if err != nil {
			return Plan{}, err
		}
		if !changes.Any() {
			return Plan{Reason: fmt.Sprintf("no change to the package since %s", previous), Branch: p.Branch, Previous: previous.String()}, nil
		}
		plan.Reason = fmt.Sprintf("the package changed since %s", previous)
	}
	return plan.describe(ctx, repo, p, history, commits, previous, ok)
}

// describe adds what the release notes need.
func (plan Plan) describe(ctx context.Context, repo *git.Repo, p profile.Profile, history version.History, commits map[version.Version]string, previous version.Version, hasPrevious bool) (Plan, error) {
	if hasPrevious {
		plan.Previous = previous.String()
	}
	since, ok := history.LatestMinor()
	if !ok {
		return plan, nil
	}
	var err error
	plan.Notes, err = newScope(ctx, repo, p, since.String(), commits[since], plan.Commit)
	return plan, err
}
