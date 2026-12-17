package forge

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/issue"
)

func file(content string) string {
	return `{"type":"file","encoding":"base64","content":"` + base64.StdEncoding.EncodeToString([]byte(content)) + `"}`
}

func TestMaintainers(t *testing.T) {
	type want struct {
		Maintainers issue.Maintainers
		Err         bool
	}
	cases := map[string]struct {
		args map[string]string
		want want
	}{
		"BothFiles": {
			args: map[string]string{
				"GET /repos/o/r/contents/CODEOWNERS?ref=main": file("* @one\n"),
				"GET /repos/o/r/contents/OWNERS.md?ref=main":  file("* ([two](https://github.com/two))\n"),
			},
			want: want{Maintainers: issue.Maintainers{"one", "two"}},
		},
		"HiddenDirectoryFirst": {
			args: map[string]string{
				"GET /repos/o/r/contents/.github/CODEOWNERS?ref=main": file("* @three\n"),
				"GET /repos/o/r/contents/CODEOWNERS?ref=main":         file("* @one\n"),
			},
			want: want{Maintainers: issue.Maintainers{"three"}},
		},
		"OnlyATeam": {args: map[string]string{"GET /repos/o/r/contents/CODEOWNERS?ref=main": file("* @org/team\n")}, want: want{Err: true}},
		"NoFile":    {want: want{Err: true}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			g, _ := client(t, tc.args)
			m, err := g.Maintainers(t.Context(), "main")
			if diff := cmp.Diff(tc.want, want{Maintainers: m, Err: err != nil}); diff != "" {
				t.Errorf("-want, +got:\n%s\nerror: %v", diff, err)
			}
		})
	}
}

func TestIssue(t *testing.T) {
	const pulls = "GET /repos/o/r/pulls?head=o%3Afactory%2Fissue-7&state=all"
	answers := func(pr string) map[string]string {
		return map[string]string{
			"GET /repos/o/r/issues/7": `{"state":"open","title":"t","body":"b","user":{"login":"user"},
				"assignees":[{"login":"a"}],"labels":[{"name":"l"}]}`,
			"GET /repos/o/r/issues/7/comments?per_page=100": `[{"body":"c","user":{"login":"bot[bot]"},"created_at":"2026-12-17T10:00:00Z"}]`,
			"GET /repos/o/r/issues/7/events?per_page=100": `[{"event":"renamed","actor":{"login":"user"}},
				{"event":"labeled","label":{"name":"l"},"actor":{"login":"owner"},"created_at":"2026-12-17T11:00:00Z"},
				{"event":"unlabeled","label":{"name":"l"},"actor":{"login":"owner"},"created_at":"2026-12-17T12:00:00Z"}]`,
			pulls: pr,
		}
	}
	want := func(hasPullRequest bool) issue.Issue {
		return issue.Issue{
			Open: true, Author: "user", Title: "t", Body: "b", Assignees: []string{"a"}, Labels: []string{"l"},
			Comments:       []issue.Comment{{Author: "bot[bot]", Body: "c", At: time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)}},
			Labeled:        []issue.Labeled{{Label: "l", By: "owner", At: time.Date(2026, 12, 17, 11, 0, 0, 0, time.UTC)}},
			HasPullRequest: hasPullRequest,
		}
	}
	cases := map[string]struct {
		args map[string]string
		want issue.Issue
	}{
		"NoPullRequest":     {args: answers(`[]`), want: want(false)},
		"ClosedPullRequest": {args: answers(`[{"number":8,"state":"closed"}]`), want: want(true)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			g, _ := client(t, tc.args)
			got, err := g.Issue(t.Context(), 7)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("-want, +got:\n%s", diff)
			}
		})
	}
}
