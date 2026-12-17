// Command factory runs the steps of the provider factory that always work the
// same way.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alecthomas/kong"

	"github.com/jonasz-lasut/provider-factory/internal/bump"
	"github.com/jonasz-lasut/provider-factory/internal/forge"
	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
	"github.com/jonasz-lasut/provider-factory/internal/registry"
	"github.com/jonasz-lasut/provider-factory/internal/release"
)

type cli struct {
	Profiles  string `default:"providers" help:"Directory with one profile per provider."`
	Templates string `default:"templates" help:"Directory with the shared templates."`

	Release struct {
		Plan  planCmd  `cmd:"" help:"Show which release the changes on the main branch need. Changes nothing."`
		Notes notesCmd `cmd:"" help:"Print the release notes of what the plan shows. Changes nothing."`
		Cut   cutCmd   `cmd:"" help:"Tag, release and publish what the plan shows."`
	} `cmd:"" help:"Release a provider."`
	Bump struct {
		Next nextCmd `cmd:"" help:"Show which version of the Terraform provider comes next. Changes nothing."`
	} `cmd:"" help:"Update the Terraform provider."`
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

type releaseTarget struct {
	target
	Channel release.Channel `default:"auto" enum:"auto,nightly,patch,minor" help:"Kind of release (${enum}). auto picks nightly or patch."`
}

func (t releaseTarget) plan(ctx context.Context, c *cli) (profile.Profile, release.Plan, error) {
	p, repo, cleanup, err := t.open(ctx, c)
	if err != nil {
		return p, release.Plan{}, err
	}
	defer cleanup()
	published := func(ctx context.Context, version string) (bool, error) {
		digest, err := registry.Registry{}.Digest(ctx, p.Package+":"+version)
		return digest != "", err
	}
	plan, err := release.NewPlan(ctx, repo, p, published, t.Channel)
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

type planCmd struct{ releaseTarget }

func (cmd planCmd) Run(ctx context.Context, c *cli) error {
	_, plan, err := cmd.plan(ctx, c)
	if err != nil {
		return err
	}
	return cmd.print(plan, func() { printPlan(plan) })
}

func printPlan(p release.Plan) {
	fmt.Printf("%s: %s\n", p.Action, p.Reason)
	if p.Action != release.Nothing {
		fmt.Printf("  version   %s (%s)\n  previous  %s\n  branch    %s\n  commit    %s\n", p.Version, p.Channel, p.Previous, p.Branch, p.Commit)
	}
	printImpact(p.Impact)
	if len(p.Commits) > 0 {
		fmt.Printf("  commits that %s doesn't have:\n    %s\n", p.Branch, strings.Join(p.Commits, "\n    "))
	}
}

func printImpact(i impact.Impact) {
	for _, r := range i.Reasons {
		fmt.Printf("  - %s\n", r)
	}
	for _, change := range i.Breaking() {
		fmt.Printf("  breaking: %s.%s %s: %s\n", change.Kind, change.Group, change.Path, change.Summary)
	}
}

type writer struct {
	Written string `help:"JSON file with the parts of the notes that can't be computed: summary, upgradeNotes, features, bugFixes, knownLimitations." type:"existingfile" placeholder:"FILE"`
}

func (w writer) new(c *cli, provider string, p profile.Profile, github *forge.GitHub) (release.Writer, error) {
	out := release.Writer{Repository: p.URL(), Package: p.Package}
	if github != nil {
		out.PullRequests = github
	}
	var err error
	if out.Template, err = release.LoadTemplate(c.Templates, c.Profiles, provider); err != nil {
		return out, err
	}
	out.Written, err = release.LoadWritten(w.Written)
	return out, err
}

type notesCmd struct {
	releaseTarget
	writer
	Token string `env:"GITHUB_TOKEN,GH_TOKEN" help:"GitHub token with write access to contents. Without it, the notes list no pull requests." placeholder:"TOKEN"`
}

func (cmd notesCmd) Run(ctx context.Context, c *cli) error {
	p, plan, err := cmd.plan(ctx, c)
	if err != nil {
		return err
	}
	if plan.Action != release.Cut {
		return fmt.Errorf("there is no release to write notes for: %s", plan.Reason)
	}
	var github *forge.GitHub
	if cmd.Token != "" {
		if github, err = forge.New(p.Owner(), p.Name(), cmd.Token); err != nil {
			return err
		}
	}
	w, err := cmd.new(c, cmd.Provider, p, github)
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
	releaseTarget
	writer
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
	if plan.Action == release.Nothing {
		return cmd.print(plan, func() {})
	}
	github, err := forge.New(p.Owner(), p.Name(), cmd.Token)
	if err != nil {
		return err
	}
	notes, err := cmd.new(c, cmd.Provider, p, github)
	if err != nil {
		return err
	}
	cutter := release.Cutter{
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

func (cmd nextCmd) Run(ctx context.Context, c *cli) error {
	p, repo, cleanup, err := cmd.open(ctx, c)
	if err != nil {
		return err
	}
	defer cleanup()
	makefile, err := repo.Show(ctx, p.Branch, "Makefile")
	if err != nil {
		return err
	}
	owner, name, _ := strings.Cut(p.TerraformProvider.Repository, "/")
	upstream, err := forge.New(owner, name, cmd.Token)
	if err != nil {
		return err
	}
	releases, err := upstream.Releases(ctx)
	if err != nil {
		return err
	}
	next, err := bump.Next(impact.Variable(makefile, p.TerraformProvider.VersionVariable), releases)
	if err != nil {
		return err
	}
	if next.To != "" {
		if next.Commit, err = upstream.Tag(ctx, next.Releases[len(next.Releases)-1]); err != nil {
			return err
		}
	}
	return cmd.print(next, func() {
		if next.To == "" {
			fmt.Printf("nothing: %s is the latest version\n", next.From)
			return
		}
		fmt.Printf("%s -> %s\n  commit    %s\n  releases  %s\n  major     %t\n", next.From, next.To, next.Commit, strings.Join(next.Releases, ", "), next.Major)
	})
}

type diffCmd struct {
	target
	Base string `arg:"" help:"Commit, branch or tag to compare with."`
	Head string `arg:"" help:"Commit, branch or tag to look at."`
}

func (cmd diffCmd) Run(ctx context.Context, c *cli) error {
	p, repo, cleanup, err := cmd.open(ctx, c)
	if err != nil {
		return err
	}
	defer cleanup()
	base, err := repo.Commit(ctx, cmd.Base)
	if err != nil {
		return err
	}
	head, err := repo.Commit(ctx, cmd.Head)
	if err != nil {
		return err
	}
	i, err := impact.Assess(ctx, repo, p, base, head)
	if err != nil {
		return err
	}
	return cmd.print(i, func() { fmt.Println("level:", i.Level); printImpact(i) })
}

func main() {
	var c cli
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	k := kong.Parse(&c, kong.Name("factory"), kong.Description("Runs the steps of the provider factory that always work the same way."),
		kong.UsageOnError(), kong.BindTo(ctx, (*context.Context)(nil)))
	k.FatalIfErrorf(k.Run(&c))
}
