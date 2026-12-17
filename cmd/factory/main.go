// Command factory runs the steps of the provider factory that always work the
// same way.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alecthomas/kong"

	"github.com/jonasz-lasut/provider-factory/internal/bump"
	"github.com/jonasz-lasut/provider-factory/internal/examples"
	"github.com/jonasz-lasut/provider-factory/internal/forge"
	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/issue"
	"github.com/jonasz-lasut/provider-factory/internal/nightly"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
	"github.com/jonasz-lasut/provider-factory/internal/registry"
)

type cli struct {
	Profiles  string `default:"providers" help:"Directory with one profile per provider."`
	Templates string `default:"templates" help:"Directory with the shared templates."`

	Nightly struct {
		Plan  planCmd  `cmd:"" help:"Show whether the main branch needs a nightly. Changes nothing."`
		Notes notesCmd `cmd:"" help:"Print the release notes of the next nightly. Changes nothing."`
		Cut   cutCmd   `cmd:"" help:"Tag, release and publish the next nightly."`
	} `cmd:"" help:"Release nightly builds."`
	Bump struct {
		Next nextCmd `cmd:"" help:"Show which version of the Terraform provider comes next. Changes nothing."`
		Pin  pinCmd  `cmd:"" help:"Write the next version to the Makefile and go.mod of a checkout."`
	} `cmd:"" help:"Update the Terraform provider."`
	Issue struct {
		Next issueCmd `cmd:"" help:"Show what the factory does with an issue, and why. Changes nothing."`
	} `cmd:"" help:"Triage and solve issues."`
	Examples struct {
		Select selectCmd `cmd:"" help:"Show which examples test the changes between two commits, and what they can't test."`
	} `cmd:"" help:"Test changes end to end."`
	Diff diffCmd `cmd:"" help:"Show what changed for users between two commits of a provider."`
}

type target struct {
	Provider string `arg:"" help:"Name of the provider's directory in the profiles directory."`
	Checkout string `help:"Use this local repository instead of a fresh clone." type:"existingdir" placeholder:"DIR"`
	JSON     bool   `help:"Print JSON."`
}

func (t target) open(ctx context.Context, c *cli) (profile.Profile, *git.Repo, func(), error) {
	p, err := profile.Load(c.Profiles, t.Provider)
	if err != nil {
		return p, nil, nil, err
	}
	if t.Checkout != "" {
		return p, git.Open(t.Checkout), func() {}, nil
	}
	dir, err := os.MkdirTemp("", "factory-")
	if err != nil {
		return p, nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	repo, err := git.Clone(ctx, p.URL(), dir)
	if err != nil {
		cleanup()
		return p, nil, nil, err
	}
	return p, repo, cleanup, nil
}

func (t target) plan(ctx context.Context, c *cli) (profile.Profile, nightly.Plan, error) {
	p, repo, cleanup, err := t.open(ctx, c)
	if err != nil {
		return p, nightly.Plan{}, err
	}
	defer cleanup()
	published := func(ctx context.Context, version string) (bool, error) {
		digest, err := registry.Registry{}.Digest(ctx, p.Package+":"+version)
		return digest != "", err
	}
	plan, err := nightly.NewPlan(ctx, repo, p, published)
	return p, plan, err
}

func (t target) print(v any, text func()) error {
	if !t.JSON {
		text()
		return nil
	}
	e := json.NewEncoder(os.Stdout)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

type planCmd struct{ target }

func (cmd planCmd) Run(ctx context.Context, c *cli) error {
	_, plan, err := cmd.plan(ctx, c)
	if err != nil {
		return err
	}
	return cmd.print(plan, func() { printPlan(plan) })
}

func printPlan(p nightly.Plan) {
	if !p.Cut {
		fmt.Printf("nothing to release: %s\n", p.Reason)
		return
	}
	fmt.Printf("%s: %s\n  commit    %s (%s)\n  previous  %s\n", p.Version, p.Reason, p.Commit, p.Branch, p.Previous)
	fmt.Printf("since %s:\n", p.Notes.Since)
	printImpact(p.Notes.Impact)
}

func printImpact(i impact.Impact) {
	fmt.Printf("  files of the package  %d\n  CRD changes           %d\n", len(i.Files), len(i.CRDs))
	if i.TerraformProvider != nil {
		fmt.Printf("  Terraform provider    %s -> %s\n", i.TerraformProvider.From, i.TerraformProvider.To)
	}
	for _, change := range i.Breaking() {
		fmt.Printf("  breaking: %s.%s %s: %s\n", change.Kind, change.Group, change.Path, change.Summary)
	}
}

func notesWriter(c *cli, provider string, p profile.Profile, github *forge.GitHub) (nightly.Writer, error) {
	w := nightly.Writer{Repository: p.URL(), Package: p.Package}
	if github != nil {
		w.PullRequests = github
	}
	var err error
	w.Template, err = nightly.LoadTemplate(c.Templates, c.Profiles, provider)
	return w, err
}

type notesCmd struct {
	target
	Token string `env:"GITHUB_TOKEN,GH_TOKEN" help:"GitHub token with write access to contents. Without it, the notes list no pull requests." placeholder:"TOKEN"`
}

func (cmd notesCmd) Run(ctx context.Context, c *cli) error {
	p, plan, err := cmd.plan(ctx, c)
	if err != nil {
		return err
	}
	if !plan.Cut {
		return fmt.Errorf("there's nothing to release: %s", plan.Reason)
	}
	var github *forge.GitHub
	if cmd.Token != "" {
		if github, err = forge.New(p.Owner(), p.Name(), cmd.Token); err != nil {
			return err
		}
	}
	w, err := notesWriter(c, cmd.Provider, p, github)
	if err != nil {
		return err
	}
	notes, err := w.Write(ctx, plan)
	if err != nil {
		return err
	}
	fmt.Print(notes)
	return nil
}

type cutCmd struct {
	target
	Token   string        `env:"GITHUB_TOKEN,GH_TOKEN" required:"" help:"GitHub token with write access to contents and actions." placeholder:"TOKEN"`
	Timeout time.Duration `default:"45m" help:"How long to wait for the publish workflow."`
}

func (cmd cutCmd) Run(ctx context.Context, c *cli) error {
	p, plan, err := cmd.plan(ctx, c)
	if err != nil {
		return err
	}
	if !cmd.JSON {
		printPlan(plan)
	}
	if !plan.Cut {
		return cmd.print(plan, func() {})
	}
	github, err := forge.New(p.Owner(), p.Name(), cmd.Token)
	if err != nil {
		return err
	}
	notes, err := notesWriter(c, cmd.Provider, p, github)
	if err != nil {
		return err
	}
	cutter := nightly.Cutter{
		Forge: github, Registry: registry.Registry{}, Package: p.Package, Notes: notes,
		CIWorkflow: p.CIWorkflow, PublishWorkflow: p.PublishWorkflow,
		Log:      func(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) },
		Interval: 20 * time.Second, Timeout: cmd.Timeout,
	}
	if err := cutter.Cut(ctx, plan); err != nil {
		return err
	}
	return cmd.print(plan, func() {})
}

type nextCmd struct {
	target
	Token string `env:"GITHUB_TOKEN,GH_TOKEN" help:"GitHub token, only to raise the rate limit." placeholder:"TOKEN"`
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
	return cmd.print(next, func() {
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

type commits struct {
	target
	Base string `arg:"" help:"Commit, branch or tag to compare with."`
	Head string `arg:"" help:"Commit, branch or tag to look at."`
}

func (cmd commits) resolve(ctx context.Context, repo *git.Repo) (base, head string, err error) {
	if base, err = repo.Commit(ctx, cmd.Base); err != nil {
		return "", "", err
	}
	head, err = repo.Commit(ctx, cmd.Head)
	return base, head, err
}

type diffCmd struct{ commits }

func (cmd diffCmd) Run(ctx context.Context, c *cli) error {
	p, repo, cleanup, err := cmd.open(ctx, c)
	if err != nil {
		return err
	}
	defer cleanup()
	base, head, err := cmd.resolve(ctx, repo)
	if err != nil {
		return err
	}
	i, err := impact.Assess(ctx, repo, p, base, head)
	if err != nil {
		return err
	}
	return cmd.print(i, func() { printImpact(i) })
}

type issueCmd struct {
	Provider string `arg:"" help:"Name of the provider's directory in the profiles directory."`
	Number   int    `arg:"" help:"Number of the issue."`
	App      string `env:"FACTORY_APP_SLUG" required:"" help:"Slug of the GitHub App that the factory comments as." placeholder:"SLUG"`
	Token    string `env:"GITHUB_TOKEN,GH_TOKEN" help:"GitHub token. A public repository needs none." placeholder:"TOKEN"`
	JSON     bool   `help:"Print JSON."`
}

func (cmd issueCmd) Run(ctx context.Context, c *cli) error {
	p, err := profile.Load(c.Profiles, cmd.Provider)
	if err != nil {
		return err
	}
	github, err := forge.New(p.Owner(), p.Name(), cmd.Token)
	if err != nil {
		return err
	}
	maintainers, err := github.Maintainers(ctx, p.Branch)
	if err != nil {
		return err
	}
	i, err := github.Issue(ctx, cmd.Number)
	if err != nil {
		return err
	}
	d := issue.Decide(i, maintainers, cmd.App+"[bot]")
	return target{JSON: cmd.JSON}.print(d, func() { fmt.Printf("%s: %s\n", d.Action, d.Reason) })
}

type selectCmd struct {
	commits
	Resource []string `help:"Test this resource as well, such as Agent.managedagents." placeholder:"KIND.GROUP"`
}

func (cmd selectCmd) Run(ctx context.Context, c *cli) error {
	p, repo, cleanup, err := cmd.open(ctx, c)
	if err != nil {
		return err
	}
	defer cleanup()
	base, head, err := cmd.resolve(ctx, repo)
	if err != nil {
		return err
	}
	s, err := examples.Select(ctx, repo, p, base, head, cmd.Resource)
	if err != nil {
		return err
	}
	return cmd.print(s, func() {
		for _, comment := range s.Comments() {
			fmt.Println(comment)
		}
		for _, u := range s.Untested {
			fmt.Printf("not tested: %s: %s\n", strings.TrimSpace(u.Resource+" "+u.Example), u.Reason)
		}
	})
}

func main() {
	var c cli
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	k := kong.Parse(&c, kong.Name("factory"), kong.Description("Runs the steps of the provider factory that always work the same way."),
		kong.UsageOnError(), kong.BindTo(ctx, (*context.Context)(nil)))
	k.FatalIfErrorf(k.Run(&c))
}
