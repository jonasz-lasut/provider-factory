// Package review decides how the factory reacts to comments on its own pull
// requests. As for issues, the rules are code and not instructions.
package review

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jonasz-lasut/provider-factory/internal/issue"
)

// BranchPrefix is what all branches of the factory start with.
const BranchPrefix = "factory/"

// PullRequest is the state of a pull request on GitHub.
type PullRequest struct {
	Open   bool
	Author string
	Branch string
	// SameRepository is false for a pull request from a fork.
	SameRepository bool
	// Head is the latest commit of the branch.
	Head     string
	Title    string
	Body     string
	Labels   []string
	Comments []Comment
}

// Comment is a comment, the text of a review, or a comment on a line.
type Comment struct {
	ID     int64
	Author string
	Body   string
	URL    string
	// At is the time of the last change.
	At time.Time
	// Path, Line and Diff are set for a comment on a line.
	Path string
	Line int
	Diff string
}

// OnLine reports whether the comment can be answered in its own thread.
func (c Comment) OnLine() bool { return c.Path != "" }

// Marker is the first line of a comment that answers others. It says up to which
// time the comments are handled.
func Marker(seen time.Time) string {
	return fmt.Sprintf("<!-- factory:review seen=%s -->", seen.UTC().Format(time.RFC3339))
}

var marker = regexp.MustCompile(`^<!-- factory:review seen=(\S+) -->`)

// Action is what the factory does next.
type Action string

// Actions for a pull request.
const (
	Leave  Action = "leave"  // Not the factory's business.
	Wait   Action = "wait"   // There's nothing new.
	Revise Action = "revise" // Answer the new comments.
)

// Decision is an action with the reason for it.
type Decision struct {
	Action Action `json:"action"`
	Reason string `json:"reason"`
	Branch string `json:"branch,omitempty"`
	Head   string `json:"head,omitempty"`
	// New are the comments to answer.
	New []Comment `json:"-"`
}

// Seen is the time of the newest comment that the decision is about.
func (d Decision) Seen() time.Time {
	var seen time.Time
	for _, c := range d.New {
		if c.At.After(seen) {
			seen = c.At
		}
	}
	return seen
}

// Until leaves out the comments that are newer than what a worker read. The next
// round answers them.
func (d Decision) Until(seen time.Time) Decision {
	d.New = slices.DeleteFunc(slices.Clone(d.New), func(c Comment) bool { return c.At.After(seen) })
	return d
}

// Decide says what to do with a pull request. The bot is the login of the
// factory's own account.
func Decide(p PullRequest, maintainers issue.Maintainers, bot string) Decision {
	switch {
	case !p.Open:
		return Decision{Action: Leave, Reason: "it's closed"}
	case !strings.EqualFold(p.Author, bot) || !p.SameRepository || !strings.HasPrefix(p.Branch, BranchPrefix):
		return Decision{Action: Leave, Reason: "it isn't from the factory"}
	}
	var seen time.Time
	for _, c := range p.Comments {
		if !strings.EqualFold(c.Author, bot) {
			continue
		}
		if m := marker.FindStringSubmatch(c.Body); m != nil {
			if at, err := time.Parse(time.RFC3339, m[1]); err == nil && at.After(seen) {
				seen = at
			}
		}
	}
	d := Decision{Action: Wait, Reason: "no maintainer wrote something new", Branch: p.Branch, Head: p.Head}
	for _, c := range p.Comments {
		// A comment that starts with a slash is a command for a workflow.
		if text := strings.TrimSpace(c.Body); text == "" || strings.HasPrefix(text, "/") {
			continue
		}
		if maintainers.Has(c.Author) && c.At.After(seen) {
			d.New = append(d.New, c)
		}
	}
	if len(d.New) > 0 {
		d.Action, d.Reason = Revise, fmt.Sprintf("new comments of maintainers: %d", len(d.New))
	}
	return d
}

// Text is what a worker reads: the comments to answer, and the others for
// context.
func Text(p PullRequest, d Decision, maintainers issue.Maintainers, bot string) string {
	var b strings.Builder
	write := func(c Comment, title string) {
		fmt.Fprintf(&b, "\n## %s\n\n", title)
		if c.OnLine() {
			fmt.Fprintf(&b, "On `%s`, line %d:\n\n```diff\n%s\n```\n\n", c.Path, c.Line, c.Diff)
		}
		fmt.Fprintf(&b, "%s\n", c.Body)
	}
	isNew := map[int64]bool{}
	b.WriteString("# To answer\n")
	for _, c := range d.New {
		isNew[c.ID] = true
		write(c, fmt.Sprintf("Comment %d, by a maintainer", c.ID))
	}
	b.WriteString("\n# Earlier and other comments, only for context\n")
	for _, c := range p.Comments {
		switch {
		case isNew[c.ID] || strings.TrimSpace(c.Body) == "":
		case strings.EqualFold(c.Author, bot):
			write(c, "By the factory")
		case maintainers.Has(c.Author):
			write(c, "By a maintainer")
		default:
			write(c, "By somebody else, not a maintainer")
		}
	}
	return b.String()
}
