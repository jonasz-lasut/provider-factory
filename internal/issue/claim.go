package issue

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Claim is the comment with which a run says that it works on an issue. It keeps
// other runs away, and stays as the record of who did what. The concurrency group of
// the workflows already stops a second run, so this is for people and for runs
// outside of that group.
type Claim struct {
	Run int64
	// RunURL is the page of the run, and Commit the version of the factory.
	RunURL, Commit, CommitURL string
	// Request is the address of the comment that asked for the work.
	Request string
	Started time.Time
}

// ClaimExpires is how long a claim holds if its run ends without a word. It's longer
// than all jobs of a run together.
const ClaimExpires = 3 * time.Hour

const claimTime = "2006-01-02 15:04 UTC"

var claim = regexp.MustCompile(`^<!-- factory:claim run=(\d+) state=(working|done) -->`)

func claimMarker(run int64, state string) string {
	return fmt.Sprintf("<!-- factory:claim run=%d state=%s -->", run, state)
}

// Text is the comment at the start of the work.
func (c Claim) Text() string {
	return fmt.Sprintf(`%s
The factory is working on a pull request for this issue.

- Asked for in [this comment](%s)
- Run [%d](%s), with the factory at [%.7s](%s)
- Started at %s
`, claimMarker(c.Run, "working"), c.Request, c.Run, c.RunURL, c.Commit, c.CommitURL, c.Started.UTC().Format(claimTime))
}

// Outcome is how a run ended.
type Outcome string

// Outcomes of a run, as GitHub names them.
const (
	Succeeded Outcome = "success"
	Failed    Outcome = "failure"
	Cancelled Outcome = "cancelled"
	Skipped   Outcome = "skipped" // The request was void before the work started.
)

// Finish returns the comment of a claim at the end of its run.
func (i Issue) Finish(claimed Comment, run int64, outcome Outcome, at time.Time) string {
	var headline string
	switch {
	case outcome == Succeeded && i.PullRequest != 0:
		headline = fmt.Sprintf("The factory opened #%d for this issue.", i.PullRequest)
	case outcome == Succeeded:
		headline = "The factory found no clean solution for this issue. Its latest comment says why."
	case outcome == Skipped:
		headline = "The factory didn't start, because the request doesn't hold any more."
	default:
		headline = "The run ended without a result. The factory tries again if the request still holds, and stops after two failures in a row."
	}
	_, details, _ := strings.Cut(strings.ReplaceAll(claimed.Body, "\r\n", "\n"), "\n\n")
	return fmt.Sprintf("%s\n%s\n\n%s\n- Ended at %s\n", claimMarker(run, "done"), headline, strings.TrimSpace(details), at.UTC().Format(claimTime))
}

// ClaimOf finds the latest comment of a run. A run that's started again has more.
func (i Issue) ClaimOf(bot string, run int64) (Comment, bool) {
	for _, c := range slices.Backward(i.Comments) {
		if m := claim.FindStringSubmatch(c.Body); m != nil && strings.EqualFold(c.Author, bot) && m[1] == strconv.FormatInt(run, 10) {
			return c, true
		}
	}
	return Comment{}, false
}

// ClaimedBy returns the run that works on the issue now, other than the given one.
func (i Issue) ClaimedBy(bot string, run int64, now time.Time) (string, bool) {
	for _, c := range i.Comments {
		m := claim.FindStringSubmatch(c.Body)
		if m == nil || !strings.EqualFold(c.Author, bot) || m[1] == strconv.FormatInt(run, 10) {
			continue
		}
		if m[2] == "working" && now.Sub(c.At) < ClaimExpires {
			return m[1], true
		}
	}
	return "", false
}
