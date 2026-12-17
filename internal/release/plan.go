// Package release plans and cuts releases of a provider.
package release

import (
	"context"
	"fmt"
	"slices"

	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
	"github.com/jonasz-lasut/provider-factory/internal/version"
)

// Channel is the kind of release to make.
type Channel string

// Auto picks Nightly or Patch from the changes. Minor releases are up to a
// maintainer.
const (
	Auto    Channel = "auto"
	Nightly Channel = "nightly"
	Patch   Channel = "patch"
	Minor   Channel = "minor"
)

// Action says what to do with a plan.
type Action string

// Backport means that the release branch needs commits picked from the main
// branch before a patch can be cut.
const (
	Nothing  Action = "nothing"
	Cut      Action = "cut"
	Backport Action = "backport"
)

// Plan is everything that's needed to cut a release.
type Plan struct {
	Action   Action        `json:"action"`
	Reason   string        `json:"reason"`
	Channel  Channel       `json:"channel,omitempty"`
	Version  string        `json:"version,omitempty"`
	Commit   string        `json:"commit,omitempty"`
	Branch   string        `json:"branch,omitempty"`
	Previous string        `json:"previous,omitempty"`
	Impact   impact.Impact `json:"impact"`
	Commits  []string      `json:"commits,omitempty"`
	Notes    Scope         `json:"notes"`
}

// Scope is what the release notes cover. Nightlies and the minor release that
// follows them cover everything since the last minor release, so each nightly
// repeats the notes of the earlier ones.
type Scope struct {
	Since  string        `json:"since,omitempty"`
	Impact impact.Impact `json:"impact"`
}

// Published reports whether the package of a version exists.
type Published func(ctx context.Context, version string) (bool, error)

// NewPlan decides about the next release from the state of the repository and
// the registry.
func NewPlan(ctx context.Context, repo *git.Repo, p profile.Profile, published Published, channel Channel) (Plan, error) {
	head, err := repo.Commit(ctx, p.Branch)
	if err != nil {
		return Plan{}, err
	}
	tags, err := repo.Tags(ctx)
	if err != nil {
		return Plan{}, err
	}
	s := state{repo: repo, profile: p, published: published, head: head, tags: map[version.Version]string{}}
	for tag, commit := range tags {
		if v, ok := version.Parse(tag); ok {
			s.tags[v] = commit
			s.history = append(s.history, v)
		}
	}

	plan, err := s.plan(ctx, channel)
	if err != nil || plan.Action != Cut {
		return plan, err
	}
	return s.scope(ctx, plan)
}

func (s state) scope(ctx context.Context, plan Plan) (Plan, error) {
	plan.Notes = Scope{Since: plan.Previous, Impact: plan.Impact}
	if plan.Channel == Patch {
		return plan, nil
	}
	cutting, _ := version.Parse(plan.Version)
	var earlier version.History
	for _, v := range s.history {
		if version.Compare(v, cutting) < 0 {
			earlier = append(earlier, v)
		}
	}
	minor, ok := earlier.LatestMinor()
	if !ok {
		plan.Notes = Scope{}
		return plan, nil
	}
	all, err := s.assess(ctx, minor, plan.Commit)
	plan.Notes = Scope{Since: minor.String(), Impact: all}
	return plan, err
}

type state struct {
	repo      *git.Repo
	profile   profile.Profile
	published Published
	head      string
	tags      map[version.Version]string
	history   version.History
}

// auto prefers a patch that's waiting on the release branch. Otherwise the
// changes on the main branch decide.
func (s state) auto(ctx context.Context) (Plan, error) {
	stable, ok := s.history.LatestStable()
	if !ok {
		return s.nightly(ctx)
	}
	patch, err := s.patch(ctx)
	if err != nil || patch.Action == Cut {
		return patch, err
	}
	since, err := s.assess(ctx, stable, s.head)
	if err != nil {
		return Plan{}, err
	}
	switch since.Level {
	case impact.None:
		return Plan{Action: Nothing, Reason: unchanged(stable), Impact: since}, nil
	case impact.Patch:
		return patch, nil
	default:
		return s.nightly(ctx)
	}
}

func (s state) plan(ctx context.Context, channel Channel) (Plan, error) {
	switch channel {
	case Auto:
		return s.auto(ctx)
	case Nightly:
		return s.nightly(ctx)
	case Patch:
		return s.patch(ctx)
	case Minor:
		return s.minor(ctx)
	default:
		return Plan{}, fmt.Errorf("unknown channel %q", channel)
	}
}

func (s state) nightly(ctx context.Context) (Plan, error) {
	plan := Plan{Action: Cut, Channel: Nightly, Version: s.history.NextNightly().String(), Commit: s.head, Branch: s.profile.Branch}
	previous, ok := s.history.LatestNightly(s.history.NextMinor())
	if ok {
		if unfinished, err := s.unfinished(ctx, previous, plan.Branch); err != nil || unfinished {
			return s.resume(ctx, plan, previous, err)
		}
	}
	if !ok {
		previous, ok = s.history.LatestStable()
	}
	if !ok {
		plan.Reason = "first release"
		return plan, nil
	}
	return s.since(ctx, plan, previous)
}

func (s state) minor(ctx context.Context) (Plan, error) {
	next := s.history.NextMinor()
	plan := Plan{Action: Cut, Channel: Minor, Version: next.String(), Commit: s.head, Branch: next.Branch()}
	previous, ok := s.history.LatestStable()
	if !ok {
		plan.Reason = "first release"
		return plan, nil
	}
	if previous.Patch == 0 {
		if unfinished, err := s.unfinished(ctx, previous, previous.Branch()); err != nil || unfinished {
			plan.Branch = previous.Branch()
			return s.resume(ctx, plan, previous, err)
		}
	}
	return s.since(ctx, plan, previous)
}

// patch releases what's on the release branch. If nothing is waiting there, it
// looks for fixes on the main branch.
func (s state) patch(ctx context.Context) (Plan, error) {
	stable, ok := s.history.LatestStable()
	if !ok {
		return Plan{}, fmt.Errorf("there is no stable release to patch")
	}
	next, _ := s.history.NextPatch()
	plan := Plan{Action: Cut, Channel: Patch, Version: next.String(), Branch: next.Branch()}

	forward := true
	exists, err := s.repo.HasBranch(ctx, plan.Branch)
	if err != nil {
		return Plan{}, err
	}
	if exists {
		if plan.Commit, err = s.repo.Commit(ctx, plan.Branch); err != nil {
			return Plan{}, err
		}
		if stable.Patch > 0 {
			if unfinished, err := s.unfinished(ctx, stable, plan.Branch); err != nil || unfinished {
				return s.resume(ctx, plan, stable, err)
			}
		}
		waiting, err := s.since(ctx, plan, stable)
		if err != nil {
			return Plan{}, err
		}
		if waiting.Impact.Level == impact.Minor {
			return Plan{}, fmt.Errorf("%s has more than fixes since %s", plan.Branch, stable)
		}
		if waiting.Action == Cut {
			return waiting, nil
		}
		if forward, err = s.repo.IsAncestor(ctx, plan.Branch, s.head); err != nil {
			return Plan{}, err
		}
	}

	plan.Commit = s.head
	if plan, err = s.since(ctx, plan, stable); err != nil || plan.Action == Nothing {
		return plan, err
	}
	if forward && plan.Impact.Level == impact.Patch {
		return plan, nil
	}
	plan.Action = Backport
	plan.Reason = fmt.Sprintf("%s has more than fixes since %s", s.profile.Branch, stable)
	if plan.Impact.Level == impact.Patch {
		plan.Reason = fmt.Sprintf("%s has commits that %s doesn't have", plan.Branch, s.profile.Branch)
	}
	if exists {
		plan.Commits, err = s.repo.Missing(ctx, plan.Branch, s.head)
	}
	return plan, err
}

// since completes a plan with the changes after the previous release.
func (s state) since(ctx context.Context, plan Plan, previous version.Version) (Plan, error) {
	var err error
	plan.Previous = previous.String()
	if plan.Impact, err = s.assess(ctx, previous, plan.Commit); err != nil {
		return Plan{}, err
	}
	plan.Reason = fmt.Sprintf("the package changed since %s", previous)
	if plan.Impact.Level == impact.None {
		plan.Action, plan.Reason = Nothing, unchanged(previous)
	}
	return plan, nil
}

// unfinished reports whether a release stopped after the tag and can still be
// completed. The publish workflow builds the head of a branch, so the tag has to
// be there.
func (s state) unfinished(ctx context.Context, v version.Version, branch string) (bool, error) {
	exists, err := s.repo.HasBranch(ctx, branch)
	if err != nil || !exists {
		return false, err
	}
	head, err := s.repo.Commit(ctx, branch)
	if err != nil || head != s.tags[v] {
		return false, err
	}
	published, err := s.published(ctx, v.String())
	return !published, err
}

// resume plans a version that's tagged already.
func (s state) resume(ctx context.Context, plan Plan, tagged version.Version, err error) (Plan, error) {
	if err != nil {
		return Plan{}, err
	}
	plan.Version, plan.Commit = tagged.String(), s.tags[tagged]
	if previous, ok := s.before(tagged); ok {
		if plan, err = s.since(ctx, plan, previous); err != nil {
			return Plan{}, err
		}
	}
	plan.Action, plan.Reason = Cut, fmt.Sprintf("%s is tagged but not published", tagged)
	return plan, nil
}

func (s state) assess(ctx context.Context, since version.Version, head string) (impact.Impact, error) {
	return impact.Assess(ctx, s.repo, s.profile, s.tags[since], head)
}

// before returns the release that precedes v. Only a nightly follows another
// nightly.
func (s state) before(v version.Version) (version.Version, bool) {
	var earlier version.History
	for _, h := range s.history {
		if version.Compare(h, v) < 0 && (h.Stable() || !v.Stable()) {
			earlier = append(earlier, h)
		}
	}
	if len(earlier) == 0 {
		return version.Version{}, false
	}
	return slices.MaxFunc(earlier, version.Compare), true
}

func unchanged(since version.Version) string {
	return fmt.Sprintf("no change to the package since %s", since)
}
