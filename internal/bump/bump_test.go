package bump

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/forge"
)

func TestNext(t *testing.T) {
	type args struct {
		current string
		tags    []string
	}
	type want struct {
		target Target
		err    bool
	}
	cases := map[string]struct {
		reason string
		args   args
		want   want
	}{
		"Latest": {
			args: args{current: "0.3.0", tags: []string{"v0.3.0", "v0.2.0"}},
			want: want{target: Target{From: "0.3.0"}},
		},
		"SeveralReleases": {
			reason: "One bump takes everything that's pending, whatever order the API lists it in.",
			args:   args{current: "0.1.0", tags: []string{"v0.2.1", "v0.10.0", "v0.9.0", "v0.1.0"}},
			want:   want{target: Target{From: "0.1.0", To: "0.10.0", Releases: []string{"v0.2.1", "v0.9.0", "v0.10.0"}}},
		},
		"StopsBeforeTheNextMajor": {
			args: args{current: "0.2.0", tags: []string{"v1.1.0", "v1.0.0", "v0.4.0", "v0.3.0"}},
			want: want{target: Target{From: "0.2.0", To: "0.4.0", Releases: []string{"v0.3.0", "v0.4.0"}}},
		},
		"MajorOnItsOwn": {
			reason: "The bump to a new major version takes none of the releases that follow it.",
			args:   args{current: "0.4.0", tags: []string{"v2.0.0", "v1.1.0", "v1.0.0", "v0.4.0"}},
			want:   want{target: Target{From: "0.4.0", To: "1.0.0", Releases: []string{"v1.0.0"}, Major: true}},
		},
		"LatePatchOfTheOldMajor": {
			args: args{current: "1.9.0", tags: []string{"v1.9.1", "v2.0.0", "v1.9.0"}},
			want: want{target: Target{From: "1.9.0", To: "1.9.1", Releases: []string{"v1.9.1"}}},
		},
		"PreReleasesAndOtherTags": {
			args: args{current: "0.1.0", tags: []string{"v0.2.0-beta.1", "nightly", "sdk/v9.0.0"}},
			want: want{target: Target{From: "0.1.0"}},
		},
		"NoCurrentVersion": {args: args{tags: []string{"v0.1.0"}}, want: want{err: true}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			target, err := Next(tc.args.current, tc.args.tags)
			if diff := cmp.Diff(tc.want, want{target: target, err: err != nil}, cmp.AllowUnexported(want{})); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s", tc.reason, diff)
			}
		})
	}
}

func TestBlocked(t *testing.T) {
	pr := func(branch string, open, merged bool) forge.Proposal {
		return forge.Proposal{PullRequest: forge.PullRequest{URL: "u"}, Branch: branch, Open: open, Merged: merged}
	}
	cases := map[string]struct {
		args []forge.Proposal
		want string
	}{
		"None":            {},
		"OtherIsOpen":     {args: []forge.Proposal{pr(BranchPrefix+"0.2.0", true, false)}, want: "another bump is open: u"},
		"OtherWasMerged":  {args: []forge.Proposal{pr(BranchPrefix+"0.2.0", false, true)}},
		"OtherIsDeclined": {args: []forge.Proposal{pr(BranchPrefix+"0.2.0", false, false)}},
		"Declined":        {args: []forge.Proposal{pr(BranchPrefix+"0.3.0", false, false)}, want: "this bump was declined: u"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if diff := cmp.Diff(tc.want, Blocked(Target{To: "0.3.0"}, tc.args)); diff != "" {
				t.Errorf("-want, +got:\n%s", diff)
			}
		})
	}
}
