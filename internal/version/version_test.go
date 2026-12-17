package version

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestParse(t *testing.T) {
	type want struct {
		version Version
		ok      bool
	}
	cases := map[string]struct {
		args string
		want want
	}{
		"Stable":           {args: "v1.2.3", want: want{version: Version{Major: 1, Minor: 2, Patch: 3}, ok: true}},
		"Nightly":          {args: "v0.2.0-nightly.10", want: want{version: Version{Minor: 2, Nightly: 10}, ok: true}},
		"NightlyZero":      {args: "v0.2.0-nightly.0"},
		"ReleaseCandidate": {args: "v0.2.0-rc.1"},
		"NoPrefix":         {args: "0.2.0"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			v, ok := Parse(tc.args)
			if diff := cmp.Diff(tc.want, want{version: v, ok: ok}, cmp.AllowUnexported(want{})); diff != "" {
				t.Errorf("Parse(%q): -want, +got:\n%s", tc.args, diff)
			}
		})
	}
}

func TestNext(t *testing.T) {
	type want struct {
		Nightly, Minor, Since, Previous string
	}
	cases := map[string]struct {
		args []string
		want want
	}{
		"NoTags":                {args: nil, want: want{Nightly: "v0.1.0-nightly.1", Minor: "v0.1.0"}},
		"OnlyNightlies":         {args: []string{"v0.1.0-nightly.1"}, want: want{Nightly: "v0.1.0-nightly.2", Minor: "v0.1.0"}},
		"FirstNightlyOfMinor":   {args: []string{"v0.1.0-nightly.4", "v0.1.0"}, want: want{Nightly: "v0.2.0-nightly.1", Minor: "v0.2.0", Since: "v0.1.0"}},
		"TenFollowsNine":        {args: []string{"v0.1.0", "v0.2.0-nightly.9", "v0.2.0-nightly.10", "v0.2.0-nightly.2"}, want: want{Nightly: "v0.2.0-nightly.11", Minor: "v0.2.0", Since: "v0.1.0"}},
		"PatchKeepsNightlies":   {args: []string{"v0.1.0", "v0.2.0-nightly.1", "v0.1.1"}, want: want{Nightly: "v0.2.0-nightly.2", Minor: "v0.2.0", Since: "v0.1.0"}},
		"PatchOfAnOlderRelease": {args: []string{"v0.2.0", "v0.1.1"}, want: want{Nightly: "v0.3.0-nightly.1", Minor: "v0.3.0", Since: "v0.2.0", Previous: "v0.1.1"}},
		"PreviousMinor":         {args: []string{"v0.1.0", "v0.2.0", "v0.2.1", "v0.3.0-nightly.1", "v0.3.0", "v0.3.1"}, want: want{Nightly: "v0.4.0-nightly.1", Minor: "v0.4.0", Since: "v0.3.0", Previous: "v0.2.0"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var h History
			for _, tag := range tc.args {
				v, ok := Parse(tag)
				if !ok {
					t.Fatalf("cannot parse %s", tag)
				}
				h = append(h, v)
			}
			got := want{Nightly: h.NextNightly().String(), Minor: h.NextMinor().String()}
			if since, ok := h.LatestMinor(); ok {
				got.Since = since.String()
			}
			if previous, ok := h.PreviousMinor(); ok {
				got.Previous = previous.String()
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("-want, +got:\n%s", diff)
			}
		})
	}
}
