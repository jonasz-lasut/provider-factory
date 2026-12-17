package poll

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestChoose(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	task, other := Triage("p", 1, "it's new"), Revise("p", 2, "new comments")
	run := func(title string, ago time.Duration, done, successful bool) Run {
		return Run{Title: title, At: now.Add(-ago), Done: done, Successful: successful}
	}
	times := func(n int, r Run) (runs []Run) {
		for range n {
			runs = append(runs, r)
		}
		return runs
	}
	cases := map[string]struct {
		reason string
		args   []Run
		want   []string
	}{
		"Nothing":             {reason: "Both start.", want: []string{"", ""}},
		"Running":             {reason: "A task doesn't start twice.", args: []Run{run(task.Title, time.Minute, false, false)}, want: []string{"a run for it is active", ""}},
		"OtherWorkOnTheIssue": {reason: "A pull request isn't opened while the issue is triaged, and the other way round.", args: []Run{run(Solve("p", 1, "").Title, time.Minute, false, false)}, want: []string{"a run for it is active", ""}},
		"SimilarNumber":       {args: []Run{run(Triage("p", 11, "").Title, time.Minute, false, false), run(Triage("p2", 1, "").Title, time.Minute, false, false)}, want: []string{"", ""}},
		"FailedOnce":          {reason: "It's tried again.", args: []Run{run(task.Title, time.Hour, true, false)}, want: []string{"", ""}},
		"FailedTwice":         {reason: "It stops, also on the next days.", args: times(2, run(task.Title, 50*time.Hour, true, false)), want: []string{"it failed 2 times in a row", ""}},
		"Recovered": {
			reason: "The order of the list doesn't matter.",
			args:   append([]Run{run(task.Title, time.Hour, true, true)}, times(2, run(task.Title, 2*time.Hour, true, false))...), want: []string{"", ""},
		},
		"Loop":         {reason: "Successful runs that change nothing stop too.", args: times(MaxPerTask, run(other.Title, time.Hour, true, true)), want: []string{"", "it ran 6 times within a day"}},
		"LoopTomorrow": {args: times(MaxPerTask, run(other.Title, 25*time.Hour, true, true)), want: []string{"", ""}},
		"Busy":         {reason: "The last free place is taken.", args: times(MaxRuns-1, run("other", time.Hour, true, true)), want: []string{"", "the factory started 25 runs within a day"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, c := range Choose([]Task{task, other}, tc.args, now) {
				got = append(got, c.Skip)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s", tc.reason, diff)
			}
		})
	}
}
