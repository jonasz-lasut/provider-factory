package release

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/git/gittest"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
)

var testProfile = profile.Profile{Branch: "main", TerraformProvider: profile.TerraformProvider{
	Name: "Terraform Example Provider", Repository: "example/terraform-provider", VersionVariable: "TF_VERSION",
}}

// The kinds of commits that the tests make.
var (
	fix  = func(content string) map[string]string { return map[string]string{"internal/fix.go": content} }
	bump = func(version string) map[string]string {
		return map[string]string{"Makefile": "export TF_VERSION ?= " + version + "\n", "config/schema.json": version}
	}
	docs = func(content string) map[string]string {
		return map[string]string{"README.md": content, "examples/agent.yaml": content, ".github/workflows/ci.yml": content}
	}
)

func TestNewPlan(t *testing.T) {
	type want struct {
		Plan    string
		Level   impact.Level
		Commits int
		Err     bool
	}
	cases := map[string]struct {
		reason    string
		setup     func(r *gittest.Repo)
		published []string
		// want.Plan is "<action> <version> after <previous> from <branch> at <ref>".
		want map[Channel]want
	}{
		"NothingReleased": {
			setup: func(r *gittest.Repo) { r.Commit(bump("0.1.0")) },
			want: map[Channel]want{
				Auto:    {Plan: "cut v0.1.0-nightly.1 after  from main at main"},
				Minor:   {Plan: "cut v0.1.0 after  from release-0.1 at main"},
				Patch:   {Err: true},
				Nightly: {Plan: "cut v0.1.0-nightly.1 after  from main at main"},
			},
		},
		"OnlyDocsAndExamples": {
			reason: "Files that aren't in the package don't need a release.",
			setup: func(r *gittest.Repo) {
				r.Commit(bump("0.1.0"))
				r.Git("tag", "v0.1.0")
				r.Git("branch", "release-0.1")
				r.Commit(docs("new"))
			},
			published: []string{"v0.1.0"},
			want:      map[Channel]want{Auto: {Plan: "nothing", Level: impact.None}},
		},
		"FixOnMain": {
			reason: "The release branch can be moved to the main branch.",
			setup: func(r *gittest.Repo) {
				r.Commit(bump("0.1.0"))
				r.Git("tag", "v0.1.0")
				r.Git("branch", "release-0.1")
				r.Commit(fix("one"))
			},
			published: []string{"v0.1.0"},
			want:      map[Channel]want{Auto: {Plan: "cut v0.1.1 after v0.1.0 from release-0.1 at main", Level: impact.Patch}},
		},
		"FixOnMainWithoutReleaseBranch": {
			setup: func(r *gittest.Repo) {
				r.Commit(bump("0.1.0"))
				r.Git("tag", "v0.1.0")
				r.Commit(fix("one"))
			},
			published: []string{"v0.1.0"},
			want:      map[Channel]want{Auto: {Plan: "cut v0.1.1 after v0.1.0 from release-0.1 at main", Level: impact.Patch}},
		},
		"TerraformProviderBump": {
			setup: func(r *gittest.Repo) {
				r.Commit(bump("0.1.0"))
				r.Git("tag", "v0.1.0")
				r.Git("branch", "release-0.1")
				r.Commit(bump("0.2.0"))
				r.Commit(fix("one"))
			},
			published: []string{"v0.1.0"},
			want: map[Channel]want{
				Auto:  {Plan: "cut v0.2.0-nightly.1 after v0.1.0 from main at main", Level: impact.Minor},
				Patch: {Plan: "backport v0.1.1 after v0.1.0 from release-0.1 at main", Level: impact.Minor, Commits: 2},
				Minor: {Plan: "cut v0.2.0 after v0.1.0 from release-0.2 at main", Level: impact.Minor},
			},
		},
		"BackportedFix": {
			reason: "A fix that waits on the release branch goes first, and is released without the bump on main.",
			setup: func(r *gittest.Repo) {
				r.Commit(bump("0.1.0"))
				r.Git("tag", "v0.1.0")
				r.Git("branch", "release-0.1")
				r.Commit(bump("0.2.0"))
				r.Commit(fix("one"))
				r.Git("checkout", "--quiet", "release-0.1")
				r.Git("cherry-pick", "main")
			},
			published: []string{"v0.1.0"},
			want: map[Channel]want{
				Auto:    {Plan: "cut v0.1.1 after v0.1.0 from release-0.1 at release-0.1", Level: impact.Patch},
				Nightly: {Plan: "cut v0.2.0-nightly.1 after v0.1.0 from main at main", Level: impact.Minor},
			},
		},
		"BackportAlreadyReleased": {
			reason: "The nightly continues after the patch is out, and only the bump is missing on the release branch.",
			setup: func(r *gittest.Repo) {
				r.Commit(bump("0.1.0"))
				r.Git("tag", "v0.1.0")
				r.Git("branch", "release-0.1")
				r.Commit(bump("0.2.0"))
				r.Git("tag", "v0.2.0-nightly.1")
				r.Commit(fix("one"))
				r.Git("checkout", "--quiet", "release-0.1")
				r.Git("cherry-pick", "main")
				r.Git("tag", "v0.1.1")
			},
			published: []string{"v0.1.0", "v0.1.1", "v0.2.0-nightly.1"},
			want: map[Channel]want{
				Auto:  {Plan: "cut v0.2.0-nightly.2 after v0.2.0-nightly.1 from main at main", Level: impact.Patch},
				Patch: {Plan: "backport v0.1.2 after v0.1.1 from release-0.1 at main", Level: impact.Minor, Commits: 1},
			},
		},
		"MoreThanAFixOnTheReleaseBranch": {
			setup: func(r *gittest.Repo) {
				r.Commit(bump("0.1.0"))
				r.Git("tag", "v0.1.0")
				r.Git("checkout", "--quiet", "-b", "release-0.1")
				r.Commit(bump("0.2.0"))
			},
			published: []string{"v0.1.0"},
			want:      map[Channel]want{Patch: {Err: true}},
		},
		"NightlyIsCurrent": {
			setup: func(r *gittest.Repo) {
				r.Commit(bump("0.1.0"))
				r.Git("tag", "v0.1.0")
				r.Git("branch", "release-0.1")
				r.Commit(bump("0.2.0"))
				r.Git("tag", "v0.2.0-nightly.1")
			},
			published: []string{"v0.1.0", "v0.2.0-nightly.1"},
			want: map[Channel]want{
				Auto:  {Plan: "nothing", Level: impact.None},
				Minor: {Plan: "cut v0.2.0 after v0.1.0 from release-0.2 at main", Level: impact.Minor},
			},
		},
		"NightlyStoppedAfterTheTag": {
			setup: func(r *gittest.Repo) {
				r.Commit(bump("0.1.0"))
				r.Git("tag", "v0.1.0")
				r.Git("branch", "release-0.1")
				r.Commit(bump("0.2.0"))
				r.Git("tag", "--annotate", "--message", "nightly", "v0.2.0-nightly.1")
			},
			published: []string{"v0.1.0"},
			want:      map[Channel]want{Auto: {Plan: "cut v0.2.0-nightly.1 after v0.1.0 from main at main", Level: impact.Minor}},
		},
		"MainMovedAfterAStoppedNightly": {
			reason: "The publish workflow can't build the old commit any more.",
			setup: func(r *gittest.Repo) {
				r.Commit(bump("0.1.0"))
				r.Git("tag", "v0.1.0")
				r.Git("branch", "release-0.1")
				r.Commit(bump("0.2.0"))
				r.Git("tag", "v0.2.0-nightly.1")
				r.Commit(fix("one"))
			},
			published: []string{"v0.1.0"},
			want:      map[Channel]want{Auto: {Plan: "cut v0.2.0-nightly.2 after v0.2.0-nightly.1 from main at main", Level: impact.Patch}},
		},
		"PatchStoppedAfterTheTag": {
			setup: func(r *gittest.Repo) {
				r.Commit(bump("0.1.0"))
				r.Git("tag", "v0.1.0")
				r.Commit(fix("one"))
				r.Git("branch", "release-0.1")
				r.Git("tag", "v0.1.1")
			},
			published: []string{"v0.1.0"},
			want:      map[Channel]want{Auto: {Plan: "cut v0.1.1 after v0.1.0 from release-0.1 at release-0.1", Level: impact.Patch}},
		},
		"MinorStoppedAfterTheTag": {
			setup: func(r *gittest.Repo) {
				r.Commit(bump("0.1.0"))
				r.Git("tag", "v0.1.0")
				r.Commit(bump("0.2.0"))
				r.Git("branch", "release-0.2")
				r.Git("tag", "v0.2.0")
			},
			published: []string{"v0.1.0"},
			want: map[Channel]want{
				Minor: {Plan: "cut v0.2.0 after v0.1.0 from release-0.2 at release-0.2", Level: impact.Minor},
				Auto:  {Plan: "nothing", Level: impact.None},
			},
		},
	}
	for name, tc := range cases {
		for channel, w := range tc.want {
			t.Run(fmt.Sprintf("%s/%s", name, channel), func(t *testing.T) {
				r := gittest.New(t)
				tc.setup(r)
				published := func(_ context.Context, version string) (bool, error) {
					return strings.Contains(" "+strings.Join(tc.published, " ")+" ", " "+version+" "), nil
				}
				plan, err := NewPlan(t.Context(), r.Repo, testProfile, published, channel)
				got := want{Level: plan.Impact.Level, Commits: len(plan.Commits), Err: err != nil}
				if err == nil {
					got.Plan = string(plan.Action)
				}
				if err == nil && plan.Action != Nothing {
					at := "main"
					if plan.Commit != r.Git("rev-parse", "main") {
						at = plan.Branch
						if plan.Commit != r.Git("rev-parse", plan.Branch) {
							at = plan.Commit
						}
					} else if plan.Branch != "main" && strings.HasSuffix(w.Plan, "at "+plan.Branch) {
						at = plan.Branch
					}
					got.Plan += fmt.Sprintf(" %s after %s from %s at %s", plan.Version, plan.Previous, plan.Branch, at)
				}
				if diff := cmp.Diff(w, got); diff != "" {
					t.Errorf("%s\n-want, +got:\n%s\nreason given: %s %v", tc.reason, diff, plan.Reason, err)
				}
			})
		}
	}
}
