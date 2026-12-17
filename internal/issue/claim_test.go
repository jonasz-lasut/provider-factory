package issue

import (
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestClaim(t *testing.T) {
	c := Claim{
		Run: 42, RunURL: "https://example.org/runs/42", Commit: "0123456789abcdef", CommitURL: "https://example.org/commit/0123456789abcdef",
		Request: "https://example.org/issues/1#c", Started: at(11),
	}
	started := Comment{Author: bot, Body: c.Text(), At: at(11)}
	details := strings.Join([]string{
		"", "- Asked for in [this comment](https://example.org/issues/1#c)",
		"- Run [42](https://example.org/runs/42), with the factory at [0123456](https://example.org/commit/0123456789abcdef)",
		"- Started at 2026-12-17 12:11 UTC", "",
	}, "\n")
	if diff := cmp.Diff("<!-- factory:claim run=42 state=working -->\nThe factory is working on a pull request for this issue.\n"+details, c.Text()); diff != "" {
		t.Errorf("-want, +got:\n%s", diff)
	}
	type args struct {
		pullRequest int
		outcome     Outcome
	}
	cases := map[string]struct {
		args args
		want string
	}{
		"Opened":    {args: args{8, Succeeded}, want: "The factory opened #8 for this issue."},
		"GaveUp":    {args: args{0, Succeeded}, want: "The factory found no clean solution for this issue. Its latest comment says why."},
		"Void":      {args: args{0, Skipped}, want: "The factory didn't start, because the request doesn't hold any more."},
		"Failed":    {args: args{0, Failed}, want: "The run ended without a result. The factory tries again if the request still holds, and stops after two failures in a row."},
		"Cancelled": {args: args{0, Cancelled}, want: "The run ended without a result. The factory tries again if the request still holds, and stops after two failures in a row."},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			want := "<!-- factory:claim run=42 state=done -->\n" + tc.want + "\n" + details + "- Ended at 2026-12-17 12:20 UTC\n"
			got := Issue{PullRequest: tc.args.pullRequest}.Finish(started, 42, tc.args.outcome, at(20))
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("-want, +got:\n%s", diff)
			}
		})
	}
}

func TestClaimedBy(t *testing.T) {
	working := Comment{Author: bot, Body: Claim{Run: 42}.Text(), At: at(10)}
	done := working
	done.Body = Issue{}.Finish(working, 42, Failed, at(20))
	forged := working
	forged.Author = "user"
	type args struct {
		comments []Comment
		run      int64
		now      time.Time
	}
	cases := map[string]struct {
		reason string
		args   args
		want   string
	}{
		"Nobody":  {args: args{now: at(11)}},
		"Another": {args: args{comments: []Comment{working}, run: 43, now: at(11)}, want: "42"},
		"Itself":  {args: args{comments: []Comment{working}, run: 42, now: at(11)}},
		"Done":    {args: args{comments: []Comment{done}, run: 43, now: at(21)}},
		"Expired": {reason: "The run died without a word.", args: args{comments: []Comment{working}, run: 43, now: at(10).Add(ClaimExpires)}},
		"Forged":  {reason: "Nobody else can lock an issue.", args: args{comments: []Comment{forged}, run: 43, now: at(11)}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, ok := Issue{Comments: tc.args.comments}.ClaimedBy(bot, tc.args.run, tc.args.now)
			if diff := cmp.Diff(tc.want, got); diff != "" || ok != (tc.want != "") {
				t.Errorf("%s\n-want, +got:\n%s", tc.reason, diff)
			}
		})
	}
}

func TestClaimChangesNothing(t *testing.T) {
	i := Issue{Open: true, Author: "user", Title: "title", Body: "body"}
	i.Comments = []Comment{{Author: bot, Body: Marker(High, i.Title, i.Body), At: at(10)}, {Author: "owner", Body: Command, At: at(11)}}
	claimed := i
	claimed.Comments = append(claimed.Comments[:2:2], Comment{Author: bot, Body: Claim{Run: 42}.Text(), At: at(12)})
	if diff := cmp.Diff(Digest(i), Digest(claimed)); diff != "" {
		t.Errorf("digest: -want, +got:\n%s", diff)
	}
	if diff := cmp.Diff(Text(i, Maintainers{"owner"}, bot), Text(claimed, Maintainers{"owner"}, bot)); diff != "" {
		t.Errorf("text: -want, +got:\n%s", diff)
	}
	if diff := cmp.Diff(Implement, Decide(claimed, Maintainers{"owner"}, bot).Action); diff != "" {
		t.Errorf("decision: -want, +got:\n%s", diff)
	}
}
