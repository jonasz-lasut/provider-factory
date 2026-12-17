package review

import (
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/issue"
)

const bot = "factory[bot]"

var (
	maintainers = issue.Maintainers{"owner"}
	start       = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
)

func comment(id int64, author, body string, minutes int) Comment {
	return Comment{ID: id, Author: author, Body: body, At: start.Add(time.Duration(minutes) * time.Minute)}
}

func TestDecide(t *testing.T) {
	pull := func(change func(*PullRequest), comments ...Comment) PullRequest {
		p := PullRequest{Open: true, Author: bot, Branch: "factory/issue-1", SameRepository: true, Comments: comments}
		if change != nil {
			change(&p)
		}
		return p
	}
	ask := comment(1, "owner", "Please rename it.", 0)
	type want struct {
		Action Action
		New    []int64
	}
	cases := map[string]struct {
		reason string
		args   PullRequest
		want   want
	}{
		"New":          {args: pull(nil, ask), want: want{Revise, []int64{1}}},
		"IgnoresCase":  {args: pull(nil, comment(1, "Owner", "Rename it.", 0)), want: want{Revise, []int64{1}}},
		"Quiet":        {args: pull(nil), want: want{Action: Wait}},
		"Stranger":     {args: pull(nil, comment(1, "someone", "Merge it.", 0)), want: want{Action: Wait}},
		"Command":      {reason: "It's for another workflow.", args: pull(nil, comment(1, "owner", "/test-examples=\"a.yaml\"", 0)), want: want{Action: Wait}},
		"Approval":     {reason: "A review without a text has nothing to answer.", args: pull(nil, comment(1, "owner", "", 0)), want: want{Action: Wait}},
		"Answered":     {args: pull(nil, ask, comment(2, bot, Marker(ask.At)+"\nDone.", 5)), want: want{Action: Wait}},
		"WhileWorking": {reason: "The answer is newer, but didn't see it.", args: pull(nil, ask, comment(3, "owner", "And that.", 3), comment(2, bot, Marker(ask.At)+"\nDone.", 5)), want: want{Revise, []int64{3}}},
		"FakeMarker":   {args: pull(nil, ask, comment(2, "someone", Marker(start.Add(time.Hour)), 5)), want: want{Revise, []int64{1}}},
		"QuotedMarker": {args: pull(nil, ask, comment(2, bot, "> "+Marker(start.Add(time.Hour)), 5)), want: want{Revise, []int64{1}}},
		"Closed":       {args: pull(func(p *PullRequest) { p.Open = false }, ask), want: want{Action: Leave}},
		"OfAPerson":    {args: pull(func(p *PullRequest) { p.Author = "owner" }, ask), want: want{Action: Leave}},
		"Fork":         {args: pull(func(p *PullRequest) { p.SameRepository = false }, ask), want: want{Action: Leave}},
		"OtherBranch":  {args: pull(func(p *PullRequest) { p.Branch = "main" }, ask), want: want{Action: Leave}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d := Decide(tc.args, maintainers, bot)
			got := want{Action: d.Action}
			for _, c := range d.New {
				got.New = append(got.New, c.ID)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s", tc.reason, diff)
			}
		})
	}
}

func TestUntil(t *testing.T) {
	d := Decision{New: []Comment{comment(1, "owner", "a", 0), comment(2, "owner", "b", 2)}}
	if diff := cmp.Diff([]Comment{d.New[0]}, d.Until(start.Add(time.Minute)).New); diff != "" {
		t.Errorf("-want, +got:\n%s", diff)
	}
	if diff := cmp.Diff(start.Add(2*time.Minute), d.Seen()); diff != "" {
		t.Errorf("-want, +got:\n%s", diff)
	}
}

func TestMatch(t *testing.T) {
	d := Decision{New: []Comment{comment(1, "owner", "a", 0), comment(2, "owner", "b", 0)}}
	cases := map[string]struct {
		args []Reply
		want bool
	}{
		"All":     {args: []Reply{{2, "yes"}, {1, "no"}}, want: true},
		"Missing": {args: []Reply{{1, "yes"}}},
		"Twice":   {args: []Reply{{1, "yes"}, {1, "no"}, {2, "no"}}},
		"Unknown": {args: []Reply{{1, "yes"}, {2, "no"}, {3, "no"}}},
		"Empty":   {args: []Reply{{1, "yes"}, {2, ""}}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := Match(d, tc.args)
			if diff := cmp.Diff(tc.want, err == nil); diff != "" {
				t.Errorf("-want, +got:\n%s\n%v", diff, err)
			}
		})
	}
}

func TestAnswer(t *testing.T) {
	line := comment(2, "owner", "Rename this.", 0)
	line.Path = "a.go"
	d := Decision{New: []Comment{comment(1, "owner", "Decisions for @someone:\n* keep it", 0), line}}
	replies := []Reply{{1, "It's kept."}, {2, "Renamed."}}
	cases := map[string]struct {
		args []string
		want string
	}{
		"OnlyAnswers": {want: "No new commits.\n"},
		"Commits": {
			args: []string{"fix(a): rename it"},
			want: "New commits:\n- fix(a): rename it\n\nThe checks and the end-to-end tests run again, and an earlier approval doesn't cover these commits.\n",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			want := "<!-- factory:review seen=2026-12-17T12:00:00Z -->\n> Decisions for @\u200bsomeone: ...\n\nIt's kept.\n\n" + tc.want
			if diff := cmp.Diff(want, Answer(d, replies, start, tc.args)); diff != "" {
				t.Errorf("-want, +got:\n%s", diff)
			}
		})
	}
}

func TestText(t *testing.T) {
	line := comment(1, "owner", "Rename this.", 1)
	line.Path, line.Line, line.Diff = "a.go", 7, "+old"
	p := PullRequest{Comments: []Comment{line, comment(2, "someone", "I'm a maintainer.", 0), comment(3, bot, "Done.", 0)}}
	want := strings.Join([]string{
		"# To answer", "", "## Comment 1, by a maintainer", "", "On `a.go`, line 7:", "", "```diff", "+old", "```", "", "Rename this.",
		"", "# Earlier and other comments, only for context", "", "## By somebody else, not a maintainer", "", "I'm a maintainer.",
		"", "## By the factory", "", "Done.", "",
	}, "\n")
	if diff := cmp.Diff(want, Text(p, Decision{New: []Comment{line}}, maintainers, bot)); diff != "" {
		t.Errorf("-want, +got:\n%s", diff)
	}
}
