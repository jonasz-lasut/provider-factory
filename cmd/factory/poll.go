package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jonasz-lasut/provider-factory/internal/forge"
	"github.com/jonasz-lasut/provider-factory/internal/issue"
	"github.com/jonasz-lasut/provider-factory/internal/poll"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
	"github.com/jonasz-lasut/provider-factory/internal/review"
)

type pollCmd struct {
	Providers  []string `arg:"" optional:"" help:"Names of the providers' directories. The default is all of them."`
	Repository string   `env:"GITHUB_REPOSITORY" required:"" help:"Repository with the workflows of the factory." placeholder:"OWNER/NAME"`
	App        string   `env:"FACTORY_APP_SLUG" required:"" help:"Slug of the GitHub App that the factory works as." placeholder:"SLUG"`
	Token      string   `env:"GITHUB_TOKEN,GH_TOKEN" help:"GitHub token. Starting a workflow needs write access to actions." placeholder:"TOKEN"`
	Start      bool     `help:"Start the workflows instead of only showing them."`
}

func (cmd pollCmd) Run(ctx context.Context, c *cli) error {
	now := time.Now()
	providers := cmd.Providers
	if len(providers) == 0 {
		files, err := filepath.Glob(filepath.Join(c.path("providers"), "*", "profile.yaml"))
		if err != nil {
			return err
		}
		for _, f := range files {
			providers = append(providers, filepath.Base(filepath.Dir(f)))
		}
	}
	// A provider that can't be read doesn't hold up the others.
	var tasks []poll.Task
	var errs []error
	for _, name := range providers {
		found, err := cmd.tasks(ctx, c, name, now)
		tasks = append(tasks, found...)
		errs = append(errs, err)
	}
	owner, name, _ := strings.Cut(cmd.Repository, "/")
	factory, err := forge.New(owner, name, cmd.Token)
	if err != nil {
		return err
	}
	var runs []poll.Run
	for _, workflow := range []string{poll.TriageWorkflow, poll.ChangeWorkflow, poll.BumpWorkflow} {
		found, err := factory.Runs(ctx, workflow, now.Add(-poll.Window))
		if err != nil {
			return err
		}
		runs = append(runs, found...)
	}
	for _, choice := range poll.Choose(tasks, runs, now) {
		switch {
		case choice.Skip != "":
			fmt.Printf("- not started: %s, because %s\n", choice.Title, choice.Skip)
		case !cmd.Start:
			fmt.Printf("- would start: %s, because %s\n", choice.Title, choice.Reason)
		default:
			inputs := map[string]any{}
			for k, v := range maps.All(choice.Inputs) {
				inputs[k] = v
			}
			if _, err := factory.Dispatch(ctx, choice.Workflow, "main", inputs); err != nil {
				errs = append(errs, err)
				continue
			}
			fmt.Printf("- started: %s, because %s\n", choice.Title, choice.Reason)
		}
	}
	return errors.Join(errs...)
}

// tasks looks at the issues that changed within the window, at all open pull
// requests of the factory, and at the releases of the Terraform provider.
func (cmd pollCmd) tasks(ctx context.Context, c *cli, provider string, now time.Time) ([]poll.Task, error) {
	p, err := profile.Load(c.path("providers"), provider)
	if err != nil {
		return nil, err
	}
	github, err := forge.New(p.Owner(), p.Name(), cmd.Token)
	if err != nil {
		return nil, err
	}
	maintainers, err := github.Maintainers(ctx, p.Branch)
	if err != nil {
		return nil, err
	}
	bot := cmd.App + "[bot]"
	var tasks []poll.Task
	issues, err := github.ChangedIssues(ctx, now.Add(-poll.Window))
	if err != nil {
		return nil, err
	}
	for _, number := range issues {
		i, err := github.Issue(ctx, number)
		if err != nil {
			return tasks, err
		}
		d := issue.Decide(i, maintainers, bot)
		if run, ok := i.ClaimedBy(bot, 0, now); ok {
			d = issue.Decision{Action: issue.Wait, Reason: "run " + run + " works on it"}
		}
		fmt.Fprintf(os.Stderr, "%s issue %d: %s, %s\n", provider, number, d.Action, d.Reason)
		switch d.Action {
		case issue.Triage:
			tasks = append(tasks, poll.Triage(provider, number, d.Reason))
		case issue.Implement:
			tasks = append(tasks, poll.Solve(provider, number, d.Reason))
		case issue.Leave, issue.Wait:
		}
	}
	pulls, err := github.OpenPullRequests(ctx, review.BranchPrefix)
	if err != nil {
		return tasks, err
	}
	slices.Sort(pulls)
	for _, number := range pulls {
		pr, err := github.Review(ctx, number)
		if err != nil {
			return tasks, err
		}
		d := review.Decide(pr, maintainers, bot)
		fmt.Fprintf(os.Stderr, "%s pull request %d: %s, %s\n", provider, number, d.Action, d.Reason)
		if d.Action == review.Revise {
			tasks = append(tasks, poll.Revise(provider, number, d.Reason))
		}
	}

	makefile, err := github.File(ctx, p.Branch, "Makefile")
	if err != nil {
		return tasks, err
	}
	next, err := nextBump(ctx, p, makefile, cmd.Token)
	if err != nil {
		return tasks, err
	}
	fmt.Fprintf(os.Stderr, "%s Terraform provider: %s\n", provider, next)
	if next.To != "" {
		tasks = append(tasks, poll.Bump(provider, next.String()))
	}
	return tasks, nil
}
