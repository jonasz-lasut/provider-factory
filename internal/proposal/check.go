// Package proposal checks the work of a worker and opens the pull request for
// it. A worker has no access to GitHub, so nothing gets there unchecked.
package proposal

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jonasz-lasut/provider-factory/internal/git"
)

var (
	subject = regexp.MustCompile(`^(feat|fix|docs|style|refactor|test|chore|perf)(\([a-z0-9-]+\))?: .*[^.]$`)
	// A reference in a pushed commit notifies everyone who follows the issue.
	reference   = regexp.MustCompile(`(?i)(^|[\s(])#\d+|\bGH-\d+|[\w.-]+/[\w.-]+#\d+|github\.com/[\w.-]+/[\w.-]+/(issues|pull)/`)
	attribution = regexp.MustCompile(`(?im)^(co-authored-by|claude-session):|generated with .*claude`)
)

const longestSubject = 72

// Files that decide who may change the repository and how it's tested.
var protected = []string{".github/", ".factory/", "CODEOWNERS", "docs/CODEOWNERS", "OWNERS.md", ".gitmodules", "build"}

// Check lists what's wrong with the commits that head has on top of base. The
// author is the e-mail address that all of them must have.
func Check(ctx context.Context, repo *git.Repo, base, head, author string) ([]string, error) {
	commits, err := repo.Log(ctx, base, head)
	if err != nil {
		return nil, err
	}
	if len(commits) == 0 {
		return []string{"the branch has no commit"}, nil
	}
	var problems []string
	for _, c := range commits {
		first, _, _ := strings.Cut(c.Message, "\n")
		add := func(format string, args ...any) {
			problems = append(problems, fmt.Sprintf("commit %.10s (%s): ", c.ID, first)+fmt.Sprintf(format, args...))
		}
		if c.Parents != 1 {
			add("merge commits aren't allowed")
		}
		if c.Author != author || c.Committer != author {
			add("author and committer have to be %s", author)
		}
		if !subject.MatchString(first) {
			add("the subject has to look like \"feat(scope): add something\", without a period")
		}
		if len(first) > longestSubject {
			add("the subject has %d characters, at most %d are allowed", len(first), longestSubject)
		}
		if reference.MatchString(c.Message) {
			add("the message mentions an issue or a pull request")
		}
		if attribution.MatchString(c.Message) {
			add("the message has an attribution line")
		}
		if strings.Contains(c.Message, "\u2014") {
			add("the message has an em dash")
		}
	}
	files, err := repo.Changed(ctx, base, head)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if slices.ContainsFunc(protected, func(p string) bool {
			return f.Path == p || strings.HasSuffix(p, "/") && strings.HasPrefix(f.Path, p)
		}) {
			problems = append(problems, f.Path+" may only be changed by a maintainer")
		}
	}
	return problems, nil
}
