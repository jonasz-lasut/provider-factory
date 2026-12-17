package upjet

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/git/gittest"
	"github.com/jonasz-lasut/provider-factory/internal/notes"
)

func TestPin(t *testing.T) {
	const mod = "module example.org/p\n\ngo 1.27\n\n"
	cases := map[string]struct{ args, want string }{
		"Release":      {args: mod + "require github.com/crossplane/upjet/v2 v2.5.1\n", want: "v2.5.1"},
		"Replaced":     {args: mod + "require github.com/crossplane/upjet/v2 v2.5.1\nreplace github.com/crossplane/upjet/v2 => github.com/crossplane/upjet/v2 v2.5.0\n", want: "v2.5.0"},
		"Fork":         {args: mod + "require github.com/crossplane/upjet/v2 v2.5.1\nreplace github.com/crossplane/upjet/v2 => example.org/upjet v1.0.0\n"},
		"WithoutUpjet": {args: mod},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Pin(tc.args)
			if diff := cmp.Diff(tc.want, got); diff != "" || (err != nil) != (tc.want == "") {
				t.Errorf("-want, +got:\n%s\nerror: %v", diff, err)
			}
		})
	}
}

// history has v1.0.0, a fix with two commits that's merged on main, a release
// branch with both of them as cherry-picks in v1.0.1 and with one in v1.0.2-rc.1,
// and v1.1.0 from main.
func history(t *testing.T) (r *gittest.Repo, fix string) {
	t.Helper()
	r = gittest.New(t)
	r.Commit(map[string]string{"a": "1"})
	r.Git("tag", "v1.0.0")
	r.Git("checkout", "--quiet", "-b", "fix")
	first := r.Commit(map[string]string{"b": "1"})
	second := r.Commit(map[string]string{"b": "2"})
	r.Git("checkout", "--quiet", "-b", "half", "v1.0.0")
	r.Git("cherry-pick", "-x", first)
	r.Git("tag", "v1.0.2-rc.1")
	r.Git("checkout", "--quiet", "-b", "release-1.0", "v1.0.0")
	r.Git("cherry-pick", "-x", first, second)
	r.Git("tag", "v1.0.1")
	r.Git("checkout", "--quiet", "main")
	r.Commit(map[string]string{"c": "1"})
	r.Git("merge", "--quiet", "--no-ff", "--message", "Merge the fix", "fix")
	fix = r.Git("rev-parse", "HEAD")
	r.Git("tag", "v1.1.0")
	return r, fix
}

func TestAssess(t *testing.T) {
	r, fix := history(t)
	type args struct {
		version string
		status  notes.Status
	}
	type want struct {
		State   State
		Release string
	}
	cases := map[string]struct {
		reason string
		args   args
		want   want
	}{
		"Older":   {args: args{version: "v1.0.0", status: notes.Fixed}, want: want{Update, "v1.0.1"}},
		"Merged":  {args: args{version: "v1.1.0", status: notes.Fixed}, want: want{Solved, "v1.0.1"}},
		"Open":    {args: args{version: "v1.1.0", status: notes.Open}, want: want{State: Affected}},
		"Decline": {args: args{version: "v1.1.0", status: notes.Declined}, want: want{State: Affected}},
		"Backport": {
			reason: "The release branch has the fix under other commit IDs.",
			args:   args{version: "v1.0.1", status: notes.Fixed}, want: want{Solved, "v1.0.1"},
		},
		"HalfABackport": {args: args{version: "v1.0.2-rc.1", status: notes.Fixed}, want: want{Update, "v1.0.1"}},
		"PseudoVersion": {args: args{version: "v1.1.1-0.20261217100000-" + fix[:12], status: notes.Fixed}, want: want{Solved, "v1.0.1"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			n := notes.Note{Issue: "i", Status: tc.args.status}
			if n.Status == notes.Fixed {
				n.FixedBy = fix
			}
			bugs, err := Assess(t.Context(), r.Repo, []notes.Note{n}, tc.args.version)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.want, want{bugs[0].State, bugs[0].Release}); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s", tc.reason, diff)
			}
		})
	}
}

func TestSync(t *testing.T) {
	type args struct {
		note   notes.Note
		remote Remote
	}
	type want struct {
		Status  notes.Status
		FixedBy string
		Message bool
	}
	open, fixed := notes.Note{Status: notes.Open}, notes.Note{Status: notes.Fixed, FixedBy: "c1"}
	cases := map[string]struct {
		args args
		want want
	}{
		"StillOpen":         {args: args{open, Remote{}}, want: want{Status: notes.Open}},
		"Fixed":             {args: args{open, Remote{Closed: true, Commit: "c1"}}, want: want{Status: notes.Fixed, FixedBy: "c1"}},
		"ClosedByHand":      {args: args{open, Remote{Closed: true}}, want: want{Status: notes.Open, Message: true}},
		"CommitFoundByHand": {args: args{fixed, Remote{Closed: true}}, want: want{Status: notes.Fixed, FixedBy: "c1"}},
		"NotPlanned":        {args: args{open, Remote{Closed: true, Declined: true}}, want: want{Status: notes.Declined}},
		"OpenedAgain":       {args: args{fixed, Remote{}}, want: want{Status: notes.Open}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			status, fixedBy, message := Sync(tc.args.note, tc.args.remote)
			if diff := cmp.Diff(tc.want, want{status, fixedBy, message != ""}); diff != "" {
				t.Errorf("-want, +got:\n%s", diff)
			}
		})
	}
}

func TestRewrite(t *testing.T) {
	const raw = "---\ndescription: d\nverified: 2026-01-01\nissue: i\nstatus: open\n---\n\nstatus: text\n"
	got, err := Rewrite(raw, notes.Fixed, "c1", "2026-12-17")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff("---\ndescription: d\nissue: i\nverified: 2026-12-17\nstatus: fixed\nfixedBy: c1\n---\n\nstatus: text\n", got); diff != "" {
		t.Errorf("-want, +got:\n%s", diff)
	}
	if _, err := Rewrite(strings.TrimPrefix(raw, "---\n"), notes.Fixed, "c1", "2026-12-17"); err == nil {
		t.Error("want an error for a note without front matter")
	}
}
