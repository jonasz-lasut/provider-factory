package issue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestLoadReport(t *testing.T) {
	type want struct {
		Report Report
		Err    bool
	}
	cases := map[string]struct {
		args string
		want want
	}{
		"High": {
			args: `{"result":"high","kind":"bug","newResource":false,"blocked":false,"goodFirstIssue":true,"comment":"See @a.","change":"b"}`,
			want: want{Report: Report{Findings: Findings{Result: High, Kind: Bug, GoodFirstIssue: true}, Comment: "See @\u200ba.", Change: "b"}},
		},
		"HighWithoutAChange": {args: `{"result":"high","kind":"bug","comment":"a"}`, want: want{Err: true}},
		"UnknownResult":      {args: `{"result":"merge","kind":"bug","comment":"a"}`, want: want{Err: true}},
		"UnknownKind":        {args: `{"result":"low","kind":"security","comment":"a"}`, want: want{Err: true}},
		"UnknownField":       {args: `{"result":"low","kind":"bug","comment":"a","label":"b"}`, want: want{Err: true}},
		"NoComment":          {args: `{"result":"low","kind":"bug","comment":" "}`, want: want{Err: true}},
		"Marker":             {args: `{"result":"low","kind":"bug","comment":"<!-- factory:triage -->"}`, want: want{Err: true}},
		"NoReport":           {args: ``, want: want{Err: true}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "report.json")
			if err := os.WriteFile(path, []byte(tc.args), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := LoadReport(path)
			if err != nil {
				got = Report{}
			}
			if diff := cmp.Diff(tc.want, want{Report: got, Err: err != nil}); diff != "" {
				t.Errorf("-want, +got:\n%s\n%v", diff, err)
			}
		})
	}
}

// A published comment has to be found again as the triage.
func TestReportText(t *testing.T) {
	template, err := os.ReadFile("../../templates/" + TemplateName)
	if err != nil {
		t.Fatal(err)
	}
	type args struct {
		author string
		report Report
	}
	type want struct {
		Next Action
		End  string
	}
	high := Report{Findings: Findings{Result: High}, Comment: "Finding.", Change: "Change."}
	cases := map[string]struct {
		args args
		want want
	}{
		"Community":   {args: args{"user", high}, want: want{Wait, "A maintainer can approve the proposed change with a comment that starts with `approved`, or with the label `factory:approved`. The factory opens a pull request then."}},
		"Maintainer":  {args: args{"owner", high}, want: want{Implement, "The factory opens a pull request with the proposed change."}},
		"Low":         {args: args{"owner", Report{Findings: Findings{Result: Low}, Comment: "Finding."}}, want: want{Wait, "A maintainer takes a look next."}},
		"Information": {args: args{"user", Report{Findings: Findings{Result: Information}, Comment: "Finding."}}, want: want{Wait, "Please add what's missing in a comment."}},
		"Answer":      {args: args{"user", Report{Findings: Findings{Result: Answer}, Comment: "Finding."}}, want: want{Wait, "If this doesn't answer it, a maintainer takes a look."}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			i := Issue{Open: true, Author: tc.args.author, Title: "title", Body: "body"}
			text, err := tc.args.report.Text(string(template), i, Maintainers{"owner"})
			if err != nil {
				t.Fatal(err)
			}
			i.Comments = []Comment{{Author: bot, Body: text, At: at(1)}}
			_, end, _ := strings.Cut(text, "This is an automated triage. ")
			if diff := cmp.Diff(tc.want, want{Decide(i, Maintainers{"owner"}, bot).Action, strings.TrimSpace(end)}); diff != "" {
				t.Errorf("-want, +got:\n%s\n%s", diff, text)
			}
		})
	}
}

func TestText(t *testing.T) {
	i := Issue{Author: "user", Title: "T", Body: "B", Labels: []string{"bug"}, Comments: []Comment{
		{Author: bot, Body: "c1"}, {Author: "owner", Body: "c2"}, {Author: "user", Body: "c3"}, {Author: "maintainer", Body: "c4"},
	}}
	want := "# T\n\nOpened by the community. Labels: bug\n\nB\n" +
		"\n---\nComment by the factory:\n\nc1\n" +
		"\n---\nComment by a maintainer:\n\nc2\n" +
		"\n---\nComment by the author of the issue:\n\nc3\n" +
		"\n---\nComment by somebody else:\n\nc4\n"
	if diff := cmp.Diff(want, Text(i, Maintainers{"owner"}, bot)); diff != "" {
		t.Errorf("-want, +got:\n%s", diff)
	}
}
