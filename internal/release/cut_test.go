package release

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/forge"
)

// fake is a GitHub repository and a registry in memory. It records every write.
type fake struct {
	branches, tags map[string]string
	releases       map[string]bool
	images         map[string]string
	ci             string
	publish        string
	runCommit      string
	writes         []string
}

func (f *fake) wrote(format string, args ...any) {
	f.writes = append(f.writes, fmt.Sprintf(format, args...))
}

func (f *fake) Branch(_ context.Context, name string) (string, error) { return f.branches[name], nil }
func (f *fake) Tag(_ context.Context, name string) (string, error)    { return f.tags[name], nil }
func (f *fake) HasRelease(_ context.Context, tag string) (bool, error) {
	return f.releases[tag], nil
}
func (f *fake) CreateBranch(_ context.Context, name, commit string) error {
	f.wrote("branch %s %s", name, commit)
	return nil
}
func (f *fake) FastForward(_ context.Context, name, commit string) error {
	f.wrote("forward %s %s", name, commit)
	return nil
}
func (f *fake) CreateTag(_ context.Context, name, commit, _ string) error {
	f.wrote("tag %s %s", name, commit)
	return nil
}
func (f *fake) LatestRun(context.Context, string, string) (forge.Run, bool, error) {
	if f.ci == "in_progress" {
		return forge.Run{Status: f.ci}, true, nil
	}
	return forge.Run{Status: "completed", Conclusion: f.ci}, f.ci != "", nil
}
func (f *fake) PullRequestNotes(context.Context, string, string) (string, error) { return "", nil }
func (f *fake) CreateRelease(_ context.Context, tag, _ string, prerelease bool) error {
	f.wrote("release %s prerelease=%t", tag, prerelease)
	return nil
}
func (f *fake) Dispatch(_ context.Context, workflow, ref string, inputs map[string]any) (int64, error) {
	f.wrote("dispatch %s %s %v", workflow, ref, inputs["version"])
	if f.publish == "success" {
		f.images["example.org/provider:"+fmt.Sprint(inputs["version"])] = "sha256:new"
	}
	return 1, nil
}
func (f *fake) Run(context.Context, int64) (forge.Run, error) {
	run := forge.Run{ID: 1, Commit: f.runCommit, Status: "completed", Conclusion: f.publish}
	switch f.publish {
	case "in_progress":
		run.Status, run.Conclusion = f.publish, ""
	case "nothing published":
		run.Conclusion = "success"
	}
	return run, nil
}
func (f *fake) Cancel(context.Context, int64) error { f.wrote("cancel"); return nil }
func (f *fake) Digest(_ context.Context, image string) (string, error) {
	return f.images[image], nil
}

func TestCut(t *testing.T) {
	nightly := Plan{Action: Cut, Channel: Nightly, Version: "v0.2.0-nightly.1", Commit: "new", Branch: "main"}
	patch := Plan{Action: Cut, Channel: Patch, Version: "v0.1.1", Commit: "new", Branch: "release-0.1"}
	minor := Plan{Action: Cut, Channel: Minor, Version: "v0.2.0", Commit: "new", Branch: "release-0.2"}
	type want struct {
		writes []string
		err    string
	}
	cases := map[string]struct {
		reason string
		plan   Plan
		change func(f *fake)
		want   want
	}{
		"Nightly": {
			plan: nightly,
			want: want{writes: []string{
				"tag v0.2.0-nightly.1 new", "release v0.2.0-nightly.1 prerelease=true", "dispatch publish.yml main v0.2.0-nightly.1",
			}},
		},
		"Patch": {
			plan: patch,
			want: want{writes: []string{
				"forward release-0.1 new", "tag v0.1.1 new", "release v0.1.1 prerelease=false", "dispatch publish.yml release-0.1 v0.1.1",
			}},
		},
		"Minor": {
			plan: minor,
			want: want{writes: []string{
				"branch release-0.2 new", "tag v0.2.0 new", "release v0.2.0 prerelease=false", "dispatch publish.yml release-0.2 v0.2.0",
			}},
		},
		"MinorBranchExistsElsewhere": {
			plan:   minor,
			change: func(f *fake) { f.branches["release-0.2"] = "other" },
			want:   want{err: "release-0.2 already exists at other"},
		},
		"NothingToDo": {plan: Plan{Action: Nothing, Reason: "no change"}, want: want{err: "the plan is to do nothing: no change"}},
		"Backport":    {plan: Plan{Action: Backport, Reason: "a bump"}, want: want{err: "the plan is to do backport: a bump"}},
		"RedCI":       {plan: nightly, change: func(f *fake) { f.ci = "failure" }, want: want{err: "isn't green"}},
		"CIRunning":   {plan: nightly, change: func(f *fake) { f.ci = "in_progress" }, want: want{err: "is in_progress"}},
		"NoCI":        {plan: nightly, change: func(f *fake) { f.ci = "" }, want: want{err: "has no run"}},
		"MainMoved":   {plan: nightly, change: func(f *fake) { f.branches["main"] = "newer" }, want: want{err: "main moved to newer"}},
		"TagElsewhere": {
			plan:   nightly,
			change: func(f *fake) { f.tags[nightly.Version] = "other" },
			want:   want{err: "exists at other, not at new"},
		},
		"PackageOfAnotherProject": {
			reason: "The factory never overwrites a version that it didn't tag.",
			plan:   nightly,
			change: func(f *fake) { f.images["example.org/provider:"+nightly.Version] = "sha256:old" },
			want:   want{err: "exists without a tag"},
		},
		"StoppedAfterTheTag": {
			plan:   nightly,
			change: func(f *fake) { f.tags[nightly.Version] = "new" },
			want:   want{writes: []string{"release v0.2.0-nightly.1 prerelease=true", "dispatch publish.yml main v0.2.0-nightly.1"}},
		},
		"StoppedAfterTheRelease": {
			plan:   nightly,
			change: func(f *fake) { f.tags[nightly.Version] = "new"; f.releases[nightly.Version] = true },
			want:   want{writes: []string{"dispatch publish.yml main v0.2.0-nightly.1"}},
		},
		"Finished": {
			plan: nightly,
			change: func(f *fake) {
				f.tags[nightly.Version], f.releases[nightly.Version] = "new", true
				f.images["example.org/provider:"+nightly.Version] = "sha256:old"
			},
		},
		"PublishFails": {
			plan:   nightly,
			change: func(f *fake) { f.publish = "failure" },
			want: want{err: "ended with failure", writes: []string{
				"tag v0.2.0-nightly.1 new", "release v0.2.0-nightly.1 prerelease=true", "dispatch publish.yml main v0.2.0-nightly.1",
			}},
		},
		"PublishSucceedsWithoutAPackage": {
			reason: "The workflow publishes nothing from a branch that the build doesn't know, and still succeeds.",
			plan:   nightly,
			change: func(f *fake) { f.publish = "nothing published" },
			want: want{err: "doesn't exist", writes: []string{
				"tag v0.2.0-nightly.1 new", "release v0.2.0-nightly.1 prerelease=true", "dispatch publish.yml main v0.2.0-nightly.1",
			}},
		},
		"PublishHangs": {
			plan:   nightly,
			change: func(f *fake) { f.publish = "in_progress" },
			want: want{err: "didn't finish in", writes: []string{
				"tag v0.2.0-nightly.1 new", "release v0.2.0-nightly.1 prerelease=true", "dispatch publish.yml main v0.2.0-nightly.1",
			}},
		},
		"PublishBuildsAnotherCommit": {
			plan:   nightly,
			change: func(f *fake) { f.runCommit = "newer" },
			want: want{err: "builds newer instead of new", writes: []string{
				"tag v0.2.0-nightly.1 new", "release v0.2.0-nightly.1 prerelease=true", "dispatch publish.yml main v0.2.0-nightly.1", "cancel",
			}},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := &fake{
				branches: map[string]string{"main": "new", "release-0.1": "old"}, tags: map[string]string{},
				releases: map[string]bool{}, images: map[string]string{}, ci: "success", publish: "success", runCommit: "new",
			}
			if tc.change != nil {
				tc.change(f)
			}
			c := Cutter{Forge: f, Registry: f, CIWorkflow: "ci.yml", PublishWorkflow: "publish.yml", Package: "example.org/provider",
				Log: t.Logf, Interval: time.Millisecond, Timeout: 20 * time.Millisecond}
			err := c.Cut(t.Context(), tc.plan)
			got := want{writes: f.writes}
			if err != nil {
				got.err = err.Error()
				if tc.want.err != "" && strings.Contains(got.err, tc.want.err) {
					got.err = tc.want.err
				}
			}
			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(want{})); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s", tc.reason, diff)
			}
		})
	}
}
