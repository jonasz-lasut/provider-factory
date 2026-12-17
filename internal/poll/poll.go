// Package poll decides which work the factory starts. It runs on a schedule and
// keeps no state: what's done shows on GitHub, and what's tried in the list of
// workflow runs.
package poll

import (
	"fmt"
	"slices"
	"strconv"
	"time"
)

// Workflows that the factory starts.
const (
	TriageWorkflow = "triage.yml"
	ChangeWorkflow = "change.yml"
)

// Task is work that a workflow can do.
type Task struct {
	Workflow string            `json:"workflow"`
	Inputs   map[string]string `json:"inputs"`
	// Title is the name of the run. It tells which runs were for this task.
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

// Triage is the task to triage an issue.
func Triage(provider string, number int, reason string) Task {
	n := strconv.Itoa(number)
	return Task{TriageWorkflow, map[string]string{"provider": provider, "issue": n}, fmt.Sprintf("Triage issue %s of %s", n, provider), reason}
}

// Solve is the task to open a pull request for an issue.
func Solve(provider string, number int, reason string) Task {
	n := strconv.Itoa(number)
	return Task{ChangeWorkflow, map[string]string{"provider": provider, "kind": "issue", "number": n}, fmt.Sprintf("Solve issue %s of %s", n, provider), reason}
}

// Revise is the task to answer the comments on a pull request.
func Revise(provider string, number int, reason string) Task {
	n := strconv.Itoa(number)
	return Task{ChangeWorkflow, map[string]string{"provider": provider, "kind": "pull-request", "number": n}, fmt.Sprintf("Revise pull request %s of %s", n, provider), reason}
}

// Run is a run of one of the workflows.
type Run struct {
	Title      string
	At         time.Time
	Done       bool
	Successful bool
}

// Window is how far back the runs count.
const Window = 7 * day

// Limits of what starts. Claude costs money, and nobody watches a schedule.
const (
	MaxRuns     = 25 // All runs within a day.
	MaxPerTask  = 6  // Runs of one task within a day.
	MaxFailures = 2  // Failures of one task in a row. A successful run by hand resets them.

	day = 24 * time.Hour
)

// Choice is a task with the reason why it doesn't start. Skip is empty if it does.
type Choice struct {
	Task
	Skip string `json:"skip,omitempty"`
}

// Choose compares the tasks with the runs within the window.
func Choose(tasks []Task, runs []Run, now time.Time) []Choice {
	runs = slices.SortedFunc(slices.Values(runs), func(a, b Run) int { return a.At.Compare(b.At) })
	today := 0
	for _, r := range runs {
		if now.Sub(r.At) < day {
			today++
		}
	}
	var choices []Choice
	for _, t := range tasks {
		c := Choice{Task: t}
		active, same, failed := false, 0, 0
		for _, r := range runs {
			if r.Title != t.Title {
				continue
			}
			if now.Sub(r.At) < day {
				same++
			}
			switch {
			case !r.Done:
				active = true
			case r.Successful:
				failed = 0
			default:
				failed++
			}
		}
		switch {
		case active:
			c.Skip = "it's running"
		case failed >= MaxFailures:
			c.Skip = fmt.Sprintf("it failed %d times in a row", failed)
		case same >= MaxPerTask:
			c.Skip = fmt.Sprintf("it ran %d times within a day", same)
		case today >= MaxRuns:
			c.Skip = fmt.Sprintf("the factory started %d runs within a day", today)
		default:
			today++
		}
		choices = append(choices, c)
	}
	return choices
}
