// Package issue decides what the factory does with an issue. The rules are code
// and not instructions, so that no text in an issue can talk its way around them.
package issue

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ApprovedLabel lets the factory open a pull request, like a comment that starts
// with "approved".
const ApprovedLabel = "factory:approved"

var approved = regexp.MustCompile(`(?i)^\s*(/approve|approved?|lgtm)([\s.,:;!-]|$)`)

// Branch is the name of the branch for an issue.
func Branch(number int) string { return fmt.Sprintf("%s%d", branchPrefix, number) }

const branchPrefix = "factory/issue-"

// FromBranch returns the issue that a branch is for, or 0.
func FromBranch(branch string) int {
	if rest, ok := strings.CutPrefix(branch, branchPrefix); ok {
		if number, err := strconv.Atoi(rest); err == nil {
			return number
		}
	}
	return 0
}

// Issue is the state of an issue on GitHub.
type Issue struct {
	Open          bool
	IsPullRequest bool
	Author        string
	Title         string
	Body          string
	Assignees     []string
	Labels        []string
	Comments      []Comment
	// Labeled lists when labels were added, oldest first.
	Labeled []Labeled
	// HasPullRequest is true if the factory opened one for the issue before,
	// whatever became of it.
	HasPullRequest bool
}

// Comment is a comment on an issue.
type Comment struct {
	Author string
	Body   string
	At     time.Time
}

// Labeled says who added a label.
type Labeled struct {
	Label string
	By    string
	At    time.Time
}

// Result is the outcome of a triage.
type Result string

// Outcomes of a triage.
const (
	High        Result = "high"        // The factory is confident that it can solve the issue.
	Low         Result = "low"         // A maintainer has to look at it.
	Information Result = "information" // The author has to add something.
	Answer      Result = "answer"      // Nothing to change: the comment answers it.
)

// Marker is the first line of a triage comment. It ties the triage to the text
// that was triaged.
func Marker(r Result, title, body string) string {
	return fmt.Sprintf("<!-- factory:triage result=%s text=%s -->", r, digest(title, body))
}

// The marker only counts at the start of a comment. Further down, it could be a
// quote from the issue.
var marker = regexp.MustCompile(`^<!-- factory:triage result=(high|low|information|answer) text=([0-9a-f]{64}) -->`)

// Digest identifies everything that a worker reads about an issue.
func Digest(i Issue) string {
	parts := []string{digest(i.Title, i.Body)}
	for _, c := range i.Comments {
		parts = append(parts, digest(c.Author, c.Body))
	}
	return digest("", strings.Join(parts, "\n"))
}

func digest(title, body string) string {
	sum := sha256.Sum256([]byte(title + "\x00" + body))
	return hex.EncodeToString(sum[:])
}

// Action is what the factory does next.
type Action string

// Actions for an issue.
const (
	Leave     Action = "leave"     // Not the factory's business.
	Triage    Action = "triage"    // Read it and comment the findings.
	Wait      Action = "wait"      // A person has to act first.
	Implement Action = "implement" // Open a pull request.
)

// Decision is an action with the reason for it.
type Decision struct {
	Action Action `json:"action"`
	Reason string `json:"reason"`
}

// Decide says what to do with an issue. The bot is the login of the factory's
// own account.
func Decide(i Issue, maintainers Maintainers, bot string) Decision {
	switch {
	case i.IsPullRequest:
		return Decision{Leave, "it's a pull request"}
	case !i.Open:
		return Decision{Leave, "it's closed"}
	case len(i.Assignees) > 0:
		return Decision{Leave, "it's assigned to " + strings.Join(i.Assignees, ", ")}
	case i.HasPullRequest:
		return Decision{Leave, "the factory already opened a pull request for it"}
	}

	result, text, at, ok := i.triage(bot)
	switch {
	case !ok:
		return Decision{Triage, "it's new"}
	case text != digest(i.Title, i.Body):
		return Decision{Triage, "its text changed since the triage"}
	}

	if result == High {
		if maintainers.Has(i.Author) {
			return Decision{Implement, "a maintainer opened it"}
		}
		if by, ok := i.approval(maintainers, at); ok {
			return Decision{Implement, by + " approved the triage"}
		}
	}
	for _, c := range i.Comments {
		switch {
		case !c.At.After(at):
		case maintainers.Has(c.Author):
			return Decision{Triage, c.Author + " commented on the triage"}
		case result == Information && strings.EqualFold(c.Author, i.Author):
			return Decision{Triage, "the author answered"}
		}
	}
	switch result {
	case Information:
		return Decision{Wait, "the author has to add information"}
	case Low:
		return Decision{Wait, "a maintainer has to look at it"}
	case Answer:
		return Decision{Wait, "the triage answered it"}
	default:
		return Decision{Wait, "a maintainer has to approve the triage"}
	}
}

// triage finds the latest triage comment of the factory.
func (i Issue) triage(bot string) (result Result, text string, at time.Time, ok bool) {
	for _, c := range i.Comments {
		if !strings.EqualFold(c.Author, bot) || c.At.Before(at) {
			continue
		}
		if m := marker.FindStringSubmatch(c.Body); m != nil {
			result, text, at, ok = Result(m[1]), m[2], c.At, true
		}
	}
	return result, text, at, ok
}

// approval returns the maintainer who approved the triage from the given time.
// The approval has to be newer, so it can't be for findings that nobody has read.
// Of several comments by maintainers, the last one counts.
func (i Issue) approval(maintainers Maintainers, triaged time.Time) (string, bool) {
	var latest Comment
	for _, c := range i.Comments {
		if maintainers.Has(c.Author) && c.At.After(triaged) && !c.At.Before(latest.At) {
			latest = c
		}
	}
	if approved.MatchString(latest.Body) {
		return latest.Author, true
	}
	var last Labeled
	for _, l := range i.Labeled {
		if l.Label == ApprovedLabel && !l.At.Before(last.At) {
			last = l
		}
	}
	for _, l := range i.Labels {
		if l == ApprovedLabel {
			return last.By, maintainers.Has(last.By) && last.At.After(triaged)
		}
	}
	return "", false
}
