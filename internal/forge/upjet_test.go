package forge

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/upjet"
)

func TestBug(t *testing.T) {
	issue := func(state, closer string) string {
		return `{"data":{"repository":{"issueOrPullRequest":{"title":"t",` + state + `,"timelineItems":{"nodes":[` + closer + `]}}}}}`
	}
	type want struct {
		Remote upjet.Remote
		Err    bool
	}
	cases := map[string]struct {
		args string
		want want
	}{
		"Open": {args: issue(`"closed":false`, ``), want: want{Remote: upjet.Remote{Title: "t"}}},
		"ClosedByPullRequest": {
			args: issue(`"closed":true,"stateReason":"COMPLETED"`, `{"closer":{"merged":true,"mergeCommit":{"oid":"c1"}}}`),
			want: want{Remote: upjet.Remote{Title: "t", Closed: true, Commit: "c1"}},
		},
		"ClosedByCommit": {
			args: issue(`"closed":true,"stateReason":"COMPLETED"`, `{"closer":{"oid":"c1"}}`),
			want: want{Remote: upjet.Remote{Title: "t", Closed: true, Commit: "c1"}},
		},
		"ClosedByHand": {
			args: issue(`"closed":true,"stateReason":"COMPLETED"`, `{"closer":null}`),
			want: want{Remote: upjet.Remote{Title: "t", Closed: true}},
		},
		"OpenedAgain": {
			args: issue(`"closed":false,"stateReason":"REOPENED"`, `{"closer":{"oid":"c1"}}`),
			want: want{Remote: upjet.Remote{Title: "t"}},
		},
		"NotPlanned": {
			args: issue(`"closed":true,"stateReason":"NOT_PLANNED"`, `{"closer":null}`),
			want: want{Remote: upjet.Remote{Title: "t", Closed: true, Declined: true}},
		},
		"MergedPullRequest": {
			args: `{"data":{"repository":{"issueOrPullRequest":{"title":"t","closed":true,"merged":true,"mergeCommit":{"oid":"c1"}}}}}`,
			want: want{Remote: upjet.Remote{Title: "t", Closed: true, Commit: "c1"}},
		},
		"Missing": {args: `{"data":{"repository":{"issueOrPullRequest":null}},"errors":[{"message":"m"}]}`, want: want{Err: true}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			g, _ := client(t, map[string]string{"POST /graphql": tc.args})
			got, err := g.Bug(t.Context(), 1)
			if diff := cmp.Diff(tc.want, want{Remote: got, Err: err != nil}); diff != "" {
				t.Errorf("-want, +got:\n%s\n%v", diff, err)
			}
		})
	}
}
