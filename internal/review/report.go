package review

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jonasz-lasut/provider-factory/internal/render"
)

// Reply answers one comment. The text is Markdown.
type Reply struct {
	Comment int64  `json:"comment"`
	Text    string `json:"text"`
}

// Match checks that every new comment has exactly one answer.
func Match(d Decision, replies []Reply) error {
	var problems []string
	answered := map[int64]int{}
	for _, r := range replies {
		answered[r.Comment]++
		if !slices.ContainsFunc(d.New, func(c Comment) bool { return c.ID == r.Comment }) {
			problems = append(problems, fmt.Sprintf("%d isn't a new comment", r.Comment))
		}
		if r.Text == "" {
			problems = append(problems, fmt.Sprintf("the answer to %d is empty", r.Comment))
		}
	}
	for _, c := range d.New {
		if n := answered[c.ID]; n != 1 {
			problems = append(problems, fmt.Sprintf("%d has %d answers", c.ID, n))
		}
	}
	if len(problems) > 0 {
		return errors.New("the answers don't fit the comments: " + strings.Join(problems, ", "))
	}
	return nil
}

// Answer is the comment that closes a round. It quotes the comments that have no
// thread of their own, and starts with the marker.
func Answer(d Decision, replies []Reply, seen time.Time, commits []string) string {
	var b strings.Builder
	b.WriteString(Marker(seen) + "\n")
	for _, r := range replies {
		i := slices.IndexFunc(d.New, func(c Comment) bool { return c.ID == r.Comment })
		if c := d.New[i]; !c.OnLine() {
			fmt.Fprintf(&b, "%s\n\n%s\n\n", render.Quote(c.Body), r.Text)
		}
	}
	if len(commits) == 0 {
		b.WriteString("No new commits.\n")
		return b.String()
	}
	b.WriteString("New commits:\n")
	for _, c := range commits {
		fmt.Fprintf(&b, "- %s\n", render.Quiet(c))
	}
	b.WriteString("\nThe checks and the end-to-end tests run again, and an earlier approval doesn't cover these commits.\n")
	return b.String()
}
