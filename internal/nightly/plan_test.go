package nightly

import (
	"context"
	"slices"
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
	// released is a repository with v0.1.0.
	released := func(r *gittest.Repo) {
		r.Commit(bump("0.1.0"))
		r.Git("tag", "v0.1.0")
	}
	type want struct {
		Version, Previous, Since string
		Bump                     *impact.Bump
	}
	afterBump := &impact.Bump{From: "0.1.0", To: "0.2.0"}
	cases := map[string]struct {
		reason    string
		setup     func(r *gittest.Repo)
		published []string
		want      want
	}{
		"NothingReleased": {
			setup: func(r *gittest.Repo) { r.Commit(bump("0.1.0")) },
			want:  want{Version: "v0.1.0-nightly.1"},
		},
		"OnlyDocsAndExamples": {
			reason: "Files that aren't in the package don't need a nightly.",
			setup:  func(r *gittest.Repo) { released(r); r.Commit(docs("new")) },
			want:   want{Previous: "v0.1.0"},
		},
		"Fix": {
			setup: func(r *gittest.Repo) { released(r); r.Commit(fix("one")) },
			want:  want{Version: "v0.2.0-nightly.1", Previous: "v0.1.0", Since: "v0.1.0"},
		},
		"TerraformProviderBump": {
			setup: func(r *gittest.Repo) { released(r); r.Commit(bump("0.2.0")) },
			want:  want{Version: "v0.2.0-nightly.1", Previous: "v0.1.0", Since: "v0.1.0", Bump: afterBump},
		},
		"NightlyIsCurrent": {
			setup:     func(r *gittest.Repo) { released(r); r.Commit(bump("0.2.0")); r.Git("tag", "v0.2.0-nightly.1") },
			published: []string{"v0.2.0-nightly.1"},
			want:      want{Previous: "v0.2.0-nightly.1"},
		},
		"FixAfterANightly": {
			reason: "The notes still cover the bump of the first nightly.",
			setup: func(r *gittest.Repo) {
				released(r)
				r.Commit(bump("0.2.0"))
				r.Git("tag", "v0.2.0-nightly.1")
				r.Commit(fix("one"))
			},
			published: []string{"v0.2.0-nightly.1"},
			want:      want{Version: "v0.2.0-nightly.2", Previous: "v0.2.0-nightly.1", Since: "v0.1.0", Bump: afterBump},
		},
		"StoppedAfterTheTag": {
			setup: func(r *gittest.Repo) {
				released(r)
				r.Commit(bump("0.2.0"))
				r.Git("tag", "--annotate", "--message", "nightly", "v0.2.0-nightly.1")
			},
			want: want{Version: "v0.2.0-nightly.1", Previous: "v0.1.0", Since: "v0.1.0", Bump: afterBump},
		},
		"SecondStoppedAfterTheTag": {
			setup: func(r *gittest.Repo) {
				released(r)
				r.Commit(bump("0.2.0"))
				r.Git("tag", "v0.2.0-nightly.1")
				r.Commit(fix("one"))
				r.Git("tag", "v0.2.0-nightly.2")
			},
			published: []string{"v0.2.0-nightly.1"},
			want:      want{Version: "v0.2.0-nightly.2", Previous: "v0.2.0-nightly.1", Since: "v0.1.0", Bump: afterBump},
		},
		"MainMovedAfterAStoppedNightly": {
			reason: "The publish workflow can't build the old commit any more.",
			setup: func(r *gittest.Repo) {
				released(r)
				r.Commit(bump("0.2.0"))
				r.Git("tag", "v0.2.0-nightly.1")
				r.Commit(fix("one"))
			},
			want: want{Version: "v0.2.0-nightly.2", Previous: "v0.2.0-nightly.1", Since: "v0.1.0", Bump: afterBump},
		},
		"PatchByAMaintainer": {
			reason: "A patch on a release branch changes neither the nightlies nor what their notes cover.",
			setup: func(r *gittest.Repo) {
				released(r)
				r.Git("branch", "release-0.1")
				r.Commit(bump("0.2.0"))
				r.Git("tag", "v0.2.0-nightly.1")
				r.Git("checkout", "--quiet", "release-0.1")
				r.Commit(fix("patch"))
				r.Git("tag", "v0.1.1")
				r.Git("checkout", "--quiet", "main")
				r.Commit(fix("one"))
			},
			published: []string{"v0.2.0-nightly.1"},
			want:      want{Version: "v0.2.0-nightly.2", Previous: "v0.2.0-nightly.1", Since: "v0.1.0", Bump: afterBump},
		},
		"MinorByAMaintainer": {
			reason: "The nightlies go on with the next minor version.",
			setup: func(r *gittest.Repo) {
				released(r)
				r.Commit(bump("0.2.0"))
				r.Git("tag", "v0.2.0-nightly.1")
				r.Git("tag", "v0.2.0")
				r.Commit(fix("one"))
			},
			published: []string{"v0.2.0-nightly.1"},
			want:      want{Version: "v0.3.0-nightly.1", Previous: "v0.2.0", Since: "v0.2.0"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := gittest.New(t)
			tc.setup(r)
			published := func(_ context.Context, version string) (bool, error) {
				return slices.Contains(tc.published, version), nil
			}
			plan, err := NewPlan(t.Context(), r.Repo, testProfile, published)
			if err != nil {
				t.Fatal(err)
			}
			got := want{Version: plan.Version, Previous: plan.Previous, Since: plan.Notes.Since, Bump: plan.Notes.Impact.TerraformProvider}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s\nreason given: %s", tc.reason, diff, plan.Reason)
			}
			head := ""
			if plan.Cut {
				head = r.Git("rev-parse", "main")
			}
			if diff := cmp.Diff(head, plan.Commit); diff != "" {
				t.Errorf("commit: -want, +got:\n%s", diff)
			}
		})
	}
}
