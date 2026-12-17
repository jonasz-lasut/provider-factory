package proposal

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/git/gittest"
)

func TestCheck(t *testing.T) {
	const author = "test@example.com" // gittest commits with it.
	change := func(message string) func(r *gittest.Repo) {
		return func(r *gittest.Repo) {
			r.Commit(map[string]string{"config/a.go": "b"})
			r.Git("commit", "--quiet", "--amend", "--message", message)
		}
	}
	file := func(path string) func(r *gittest.Repo) {
		return func(r *gittest.Repo) {
			r.Commit(map[string]string{path: "b"})
			r.Git("commit", "--quiet", "--amend", "--message", "fix(x): y")
		}
	}
	cases := map[string]struct {
		branch func(r *gittest.Repo)
		author string
		want   []string
	}{
		"Good":             {branch: change("feat(deps): bump terraform provider to 0.3.0\n\nThe body explains the change. See step #one.")},
		"NoCommit":         {branch: func(*gittest.Repo) {}, want: []string{"has no commit"}},
		"OtherAuthor":      {branch: change("fix(x): y"), author: "bot@example.com", want: []string{"have to be bot@example.com"}},
		"NoType":           {branch: change("Bump provider"), want: []string{"the subject has to look like"}},
		"LongSubject":      {branch: change("fix(x): " + strings.Repeat("y", 70)), want: []string{"78 characters"}},
		"IssueNumber":      {branch: change("fix(x): y\n\nFixes #12"), want: []string{"mentions an issue"}},
		"IssueURL":         {branch: change("fix(x): y\n\nhttps://github.com/o/r/issues/1"), want: []string{"mentions an issue"}},
		"OtherRepository":  {branch: change("fix(x): y\n\nSee o/r#1"), want: []string{"mentions an issue"}},
		"Attribution":      {branch: change("fix(x): y\n\nCo-Authored-By: Claude <x@example.com>"), want: []string{"attribution"}},
		"Workflow":         {branch: file(".github/workflows/ci.yml"), want: []string{".github/workflows/ci.yml may only"}},
		"Denylist":         {branch: file(".factory/test-examples-denylist.yaml"), want: []string{".factory/test-examples-denylist.yaml may only"}},
		"OwnersInDocs":     {branch: file("docs/CODEOWNERS"), want: []string{"docs/CODEOWNERS may only"}},
		"Owners":           {branch: file("CODEOWNERS"), want: []string{"CODEOWNERS may only"}},
		"BuildSubmodule":   {branch: file("build"), want: []string{"build may only"}},
		"SimilarFileNames": {branch: file("builder/OWNERS.md")},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := gittest.New(t)
			base := r.Commit(map[string]string{"config/a.go": "a"})
			r.Git("checkout", "--quiet", "-b", "change")
			tc.branch(r)
			if tc.author == "" {
				tc.author = author
			}
			problems, err := Check(t.Context(), r.Repo, base, r.Git("rev-parse", "change"), tc.author)
			if err != nil {
				t.Fatal(err)
			}
			match := cmp.Comparer(func(a, b string) bool { return strings.Contains(a, b) || strings.Contains(b, a) })
			if diff := cmp.Diff(tc.want, problems, match); diff != "" {
				t.Errorf("-want, +got:\n%s", diff)
			}
		})
	}
}
