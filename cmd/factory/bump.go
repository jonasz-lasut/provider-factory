package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/jonasz-lasut/provider-factory/internal/bump"
	"github.com/jonasz-lasut/provider-factory/internal/examples"
	"github.com/jonasz-lasut/provider-factory/internal/forge"
	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/notes"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
	"github.com/jonasz-lasut/provider-factory/internal/proposal"
	"github.com/jonasz-lasut/provider-factory/internal/render"
	"github.com/jonasz-lasut/provider-factory/internal/schema"
)

type nextCmd struct {
	target
	Token string `env:"GITHUB_TOKEN,GH_TOKEN" help:"GitHub token, only to read." placeholder:"TOKEN"`
}

func (cmd nextCmd) next(ctx context.Context, p profile.Profile, repo *git.Repo) (bump.Target, error) {
	makefile, err := repo.Show(ctx, p.Branch, "Makefile")
	if err != nil {
		return bump.Target{}, err
	}
	owner, name, _ := strings.Cut(p.TerraformProvider.Repository, "/")
	upstream, err := forge.New(owner, name, cmd.Token)
	if err != nil {
		return bump.Target{}, err
	}
	releases, err := upstream.Releases(ctx)
	if err != nil {
		return bump.Target{}, err
	}
	next, err := bump.Next(impact.Variable(makefile, p.TerraformProvider.VersionVariable), releases)
	if err != nil || next.To == "" {
		return next, err
	}
	next.Commit, err = upstream.Tag(ctx, next.Releases[len(next.Releases)-1])
	return next, err
}

func (cmd nextCmd) Run(ctx context.Context, c *cli) error {
	p, repo, cleanup, err := cmd.open(ctx, c)
	if err != nil {
		return err
	}
	defer cleanup()
	next, err := cmd.next(ctx, p, repo)
	if err != nil {
		return err
	}
	if next.To != "" {
		owner, name, _ := strings.Cut(p.Repository, "/")
		github, err := forge.New(owner, name, cmd.Token)
		if err != nil {
			return err
		}
		proposals, err := github.Proposals(ctx, bump.BranchPrefix)
		if err != nil {
			return err
		}
		if next.Blocked = bump.Blocked(next, proposals); next.Blocked != "" {
			next.To = ""
		}
	}
	return cmd.print(next, func() {
		if next.Blocked != "" {
			fmt.Printf("nothing: %s\n", next.Blocked)
			return
		}
		if next.To == "" {
			fmt.Printf("nothing: %s is the latest version\n", next.From)
			return
		}
		fmt.Printf("%s -> %s\n  commit    %s\n  releases  %s\n  major     %t\n", next.From, next.To, next.Commit, strings.Join(next.Releases, ", "), next.Major)
	})
}

type pinCmd struct{ nextCmd }

func (cmd pinCmd) Run(ctx context.Context, c *cli) error {
	if cmd.Checkout == "" {
		return errors.New("--checkout is required: the files are written there")
	}
	p, repo, cleanup, err := cmd.open(ctx, c)
	if err != nil {
		return err
	}
	defer cleanup()
	next, err := cmd.next(ctx, p, repo)
	if err != nil {
		return err
	}
	if next.To == "" {
		return fmt.Errorf("%s is the latest version", next.From)
	}
	if err := bump.Pin(cmd.Checkout, p.TerraformProvider, next); err != nil {
		return err
	}
	return cmd.print(next, func() { fmt.Printf("pinned %s at %s\n", next.To, next.Commit) })
}

type schemaCmd struct{ target }

func (cmd schemaCmd) Run(ctx context.Context, c *cli) error {
	if cmd.Checkout == "" {
		return errors.New("--checkout is required: the new schema is read from there")
	}
	p, repo, cleanup, err := cmd.open(ctx, c)
	if err != nil {
		return err
	}
	defer cleanup()
	before, err := repo.Show(ctx, p.Branch, "config/schema.json")
	if err != nil {
		return err
	}
	after, err := os.ReadFile(filepath.Join(cmd.Checkout, "config", "schema.json"))
	if err != nil {
		return fmt.Errorf("cannot read the new schema: %w", err)
	}
	list, err := repo.Show(ctx, p.Branch, "config/generated.lst")
	if err != nil {
		return err
	}
	var generated []string
	if err := json.Unmarshal([]byte(list), &generated); err != nil {
		return fmt.Errorf("cannot parse config/generated.lst: %w", err)
	}
	d, err := schema.Compare([]byte(before), after, generated)
	if err != nil {
		return err
	}
	return cmd.print(d, func() {
		for _, r := range d.New {
			fmt.Printf("new resource: %s\n", r)
		}
		for _, r := range d.Removed {
			state := "not generated"
			if slices.Contains(generated, r) {
				state = "generated"
			}
			fmt.Printf("removed resource: %s (%s)\n", r, state)
		}
		for _, change := range slices.Concat(d.Provider, d.Changes) {
			fmt.Printf("%s: %s\n", change.Path, change.Summary)
		}
	})
}

type promptCmd struct {
	nextCmd
	Work           string `required:"" help:"Directory with the logs and the upstream clone." placeholder:"DIR"`
	GenerateFailed bool   `help:"Say that the code generation failed."`
}

func (cmd promptCmd) Run(ctx context.Context, c *cli) error {
	p, repo, cleanup, err := cmd.open(ctx, c)
	if err != nil {
		return err
	}
	defer cleanup()
	next, err := cmd.next(ctx, p, repo)
	if err != nil {
		return err
	}
	all, err := notes.Load("bump", c.path("knowledge"), filepath.Join(c.path("providers"), cmd.Provider, "knowledge"))
	if err != nil {
		return err
	}
	if all, err = dropSolved(ctx, repo, "HEAD", all); err != nil {
		return err
	}
	template, err := os.ReadFile(filepath.Join(c.path("prompts"), "bump.md.tmpl"))
	if err != nil {
		return fmt.Errorf("cannot read the prompt: %w", err)
	}
	text, err := render.Text(string(template), map[string]any{
		"Provider": cmd.Provider, "Upstream": p.TerraformProvider.Repository, "Target": next, "Base": p.Branch,
		"Branch": next.Branch(), "Work": cmd.Work, "GenerateFailed": cmd.GenerateFailed, "Notes": notes.Text(all),
	})
	if err != nil {
		return err
	}
	fmt.Print(text)
	return nil
}

type checkCmd struct {
	target
	Author string `env:"FACTORY_COMMIT_EMAIL" required:"" help:"E-mail address that all commits must have." placeholder:"EMAIL"`
	Head   string `default:"HEAD" help:"Commit or branch to check."`
}

func (cmd checkCmd) check(ctx context.Context, p profile.Profile, repo *git.Repo) (base, head string, err error) {
	if head, err = repo.Commit(ctx, cmd.Head); err != nil {
		return "", "", err
	}
	if base, err = repo.MergeBase(ctx, p.Branch, head); err != nil {
		return "", "", err
	}
	problems, err := proposal.Check(ctx, repo, base, head, cmd.Author)
	if err != nil {
		return "", "", err
	}
	if len(problems) > 0 {
		return "", "", fmt.Errorf("the branch isn't ready:\n- %s", strings.Join(problems, "\n- "))
	}
	return base, head, nil
}

func (cmd checkCmd) Run(ctx context.Context, c *cli) error {
	p, repo, cleanup, err := cmd.open(ctx, c)
	if err != nil {
		return err
	}
	defer cleanup()
	_, _, err = cmd.check(ctx, p, repo)
	return err
}

type openCmd struct {
	checkCmd
	Report string `required:"" help:"JSON file with the report of the worker." type:"existingfile" placeholder:"FILE"`
	DryRun bool   `help:"Print the pull request instead of opening it."`
	Token  string `env:"GITHUB_TOKEN,GH_TOKEN" help:"GitHub token with write access to contents, issues and pull requests." placeholder:"TOKEN"`
}

func (cmd openCmd) Run(ctx context.Context, c *cli) error {
	p, repo, cleanup, err := cmd.open(ctx, c)
	if err != nil {
		return err
	}
	defer cleanup()
	written, err := proposal.LoadWritten(cmd.Report)
	if err != nil {
		return err
	}
	base, head, err := cmd.check(ctx, p, repo)
	if err != nil {
		return err
	}
	target, err := cmd.pinned(ctx, p, repo, base, head)
	if err != nil {
		return err
	}
	changes, err := impact.Assess(ctx, repo, p, base, head)
	if err != nil {
		return err
	}
	selection, err := examples.Select(ctx, repo, p, base, head, written.Resources)
	if err != nil {
		return err
	}
	b, err := proposal.NewBump(p.TerraformProvider.Repository, changes, target.Releases, written, selection)
	if err != nil {
		return err
	}
	template, err := render.Load(proposal.TemplateName, c.path("templates"), c.path("providers"), cmd.Provider)
	if err != nil {
		return err
	}
	body, err := b.Text(template)
	if err != nil {
		return err
	}
	request := proposal.Request{
		Branch: target.Branch(), Base: p.Branch, Title: "Bump terraform provider to " + target.To, Body: body,
		Labels: b.Labels(), Comments: selection.Comments(),
	}
	if cmd.DryRun {
		fmt.Printf("# %s\n\nLabels: %s\n\n%s\n%s\n", request.Title, strings.Join(request.Labels, ", "), request.Body, strings.Join(request.Comments, "\n"))
		return nil
	}
	github, err := forge.New(p.Owner(), p.Name(), cmd.Token)
	if err != nil {
		return err
	}
	if err := repo.Push(ctx, p.URL(), cmd.Token, head, request.Branch); err != nil {
		return err
	}
	pr, err := proposal.Open(ctx, github, request)
	if pr.URL != "" {
		fmt.Println(pr.URL)
	}
	return err
}

// pinned returns the bump that a branch makes, after checking it upstream. The
// worker could have changed the pins.
func (cmd openCmd) pinned(ctx context.Context, p profile.Profile, repo *git.Repo, base, head string) (bump.Target, error) {
	var none bump.Target
	before, err := repo.Show(ctx, base, "Makefile")
	if err != nil {
		return none, err
	}
	after, err := repo.Show(ctx, head, "Makefile")
	if err != nil {
		return none, err
	}
	owner, name, _ := strings.Cut(p.TerraformProvider.Repository, "/")
	upstream, err := forge.New(owner, name, "")
	if err != nil {
		return none, err
	}
	releases, err := upstream.Releases(ctx)
	if err != nil {
		return none, err
	}
	tag := "v" + impact.Variable(after, p.TerraformProvider.VersionVariable)
	// A release that appeared while the worker ran belongs to the next bump.
	releases = slices.DeleteFunc(releases, func(r string) bool { return semver.Compare(r, tag) > 0 })
	target, err := bump.Next(impact.Variable(before, p.TerraformProvider.VersionVariable), releases)
	if err != nil {
		return none, err
	}
	if "v"+target.To != tag {
		return none, fmt.Errorf("the branch pins %s, which isn't the next version", tag)
	}
	if target.Commit, err = upstream.Tag(ctx, tag); err != nil {
		return none, err
	}
	if v := p.TerraformProvider.CommitVariable; v != "" && impact.Variable(after, v) != target.Commit {
		return none, fmt.Errorf("the branch pins commit %s, but %s is %s", impact.Variable(after, v), tag, target.Commit)
	}
	return target, nil
}
