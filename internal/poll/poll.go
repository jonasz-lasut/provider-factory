// Package poll decides which work the factory starts. It runs every few minutes
// and keeps no state: what's done shows on GitHub, and what's tried in the list of
// workflow runs.
package poll

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Workflows that the factory starts.
const (
	TriageWorkflow = "triage.yml"
	ChangeWorkflow = "change.yml"
	BumpWorkflow   = "bump.yml"
)

// Task is work that a workflow can do.
type Task struct {
	Workflow string            `json:"workflow"`
	Inputs   map[string]string `json:"inputs"`
	// Title is the name of the run. It tells which runs were for this task.
	Title string `json:"title"`
	// Subject is the end of the title. Only one run works on a subject at a time,
	// whatever it does. The workflows make sure of it with their concurrency groups.
	Subject string `json:"subject"`
	Reason  string `json:"reason"`
}

// Bump is the task to update the Terraform provider.
func Bump(provider, reason string) Task {
	subject := "Terraform provider of " + provider
	return Task{BumpWorkflow, map[string]string{"provider": provider}, "Bump the " + subject, subject, reason}
}

// Triage is the task to triage an issue.
func Triage(provider string, number int, reason string) Task {
	subject := fmt.Sprintf("issue %d of %s", number, provider)
	return Task{TriageWorkflow, map[string]string{"provider": provider, "issue": strconv.Itoa(number)}, "Triage " + subject, subject, reason}
}

// Solve is the task to open a pull request for an issue.
func Solve(provider string, number int, reason string) Task {
	subject := fmt.Sprintf("issue %d of %s", number, provider)
	return Task{ChangeWorkflow, map[string]string{"provider": provider, "kind": "issue", "number": strconv.Itoa(number)}, "Solve " + subject, subject, reason}
}

// Revise is the task to answer the comments on a pull request.
func Revise(provider string, number int, reason string) Task {
	subject := fmt.Sprintf("pull request %d of %s", number, provider)
	return Task{ChangeWorkflow, map[string]string{"provider": provider, "kind": "pull-request", "number": strconv.Itoa(number)}, "Revise " + subject, subject, reason}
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

// Limits of what starts. Claude costs money, and nobody watches the poll.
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
			if !r.Done && strings.HasSuffix(r.Title, " "+t.Subject) {
				active = true
			}
			if r.Title != t.Title {
				continue
			}
			if now.Sub(r.At) < day {
				same++
			}
			switch {
			case !r.Done:
			case r.Successful:
				failed = 0
			default:
				failed++
			}
		}
		switch {
		case active:
			c.Skip = "a run for it is active"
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
