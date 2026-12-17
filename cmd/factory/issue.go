package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jonasz-lasut/provider-factory/internal/forge"
	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/issue"
	"github.com/jonasz-lasut/provider-factory/internal/notes"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
	"github.com/jonasz-lasut/provider-factory/internal/render"
)

type issueNextCmd struct {
	Provider string `arg:"" help:"Name of the provider's directory in the profiles directory."`
	Number   int    `arg:"" help:"Number of the issue."`
	App      string `env:"FACTORY_APP_SLUG" required:"" help:"Slug of the GitHub App that the factory comments as." placeholder:"SLUG"`
	Token    string `env:"GITHUB_TOKEN,GH_TOKEN" help:"GitHub token. A public repository needs none to read." placeholder:"TOKEN"`
	JSON     bool   `help:"Print JSON."`
}

func (cmd issueNextCmd) bot() string { return cmd.App + "[bot]" }

// state is an issue with what's needed to decide about it.
type state struct {
	profile     profile.Profile
	github      *forge.GitHub
	issue       issue.Issue
	maintainers issue.Maintainers
	decision    issue.Decision
}

func (cmd issueNextCmd) read(ctx context.Context, c *cli) (s state, err error) {
	if s.profile, err = profile.Load(c.path("providers"), cmd.Provider); err != nil {
		return s, err
	}
	if s.github, err = forge.New(s.profile.Owner(), s.profile.Name(), cmd.Token); err != nil {
		return s, err
	}
	if s.maintainers, err = s.github.Maintainers(ctx, s.profile.Branch); err != nil {
		return s, err
	}
	if s.issue, err = s.github.Issue(ctx, cmd.Number); err != nil {
		return s, err
	}
	s.decision = issue.Decide(s.issue, s.maintainers, cmd.bot())
	return s, nil
}

func (cmd issueNextCmd) Run(ctx context.Context, c *cli) error {
	s, err := cmd.read(ctx, c)
	if err != nil {
		return err
	}
	return target{JSON: cmd.JSON}.print(s.decision, func() { fmt.Printf("%s: %s\n", s.decision.Action, s.decision.Reason) })
}

type issuePromptCmd struct {
	issueNextCmd
	Checkout string `required:"" help:"Checkout of the provider." type:"existingdir" placeholder:"DIR"`
	Work     string `required:"" help:"Directory with the upstream clone. The issue is written to issue.md in it." type:"existingdir" placeholder:"DIR"`
}

func (cmd issuePromptCmd) Run(ctx context.Context, c *cli) error {
	s, err := cmd.read(ctx, c)
	if err != nil {
		return err
	}
	all, err := notes.Load("triage", c.path("knowledge"), filepath.Join(c.path("providers"), cmd.Provider, "knowledge"))
	if err != nil {
		return err
	}
	commit, err := git.Open(cmd.Checkout).Commit(ctx, "HEAD")
	if err != nil {
		return err
	}
	makefile, err := os.ReadFile(filepath.Join(cmd.Checkout, "Makefile"))
	if err != nil {
		return err
	}
	template, err := os.ReadFile(filepath.Join(c.path("prompts"), "triage.md.tmpl"))
	if err != nil {
		return fmt.Errorf("cannot read the prompt: %w", err)
	}
	upstream := s.profile.TerraformProvider
	text, err := render.Text(string(template), map[string]any{
		"Provider": cmd.Provider, "Repository": s.profile.Repository, "Commit": commit, "Branch": s.profile.Branch, "Work": cmd.Work, "Upstream": upstream.Repository,
		"Pinned": "v" + impact.Variable(string(makefile), upstream.VersionVariable), "Notes": notes.Text(all),
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(cmd.Work, "issue.md"), []byte(issue.Text(s.issue, s.maintainers, cmd.bot())), 0o600); err != nil {
		return err
	}
	// The comment is only published if the text is still the same.
	if err := os.WriteFile(filepath.Join(cmd.Work, "issue.sha256"), []byte(issue.Digest(s.issue)), 0o600); err != nil {
		return err
	}
	fmt.Print(text)
	return nil
}

type issueCommentCmd struct {
	issueNextCmd
	Report string `required:"" help:"JSON file with the report of the worker." type:"existingfile" placeholder:"FILE"`
	Digest string `required:"" help:"Digest of the issue that the worker read." placeholder:"SHA256"`
	DryRun bool   `help:"Print the comment and the labels instead of publishing them."`
}

func (cmd issueCommentCmd) Run(ctx context.Context, c *cli) error {
	report, err := issue.LoadReport(cmd.Report)
	if err != nil {
		return err
	}
	s, err := cmd.read(ctx, c)
	if err != nil {
		return err
	}
	if s.decision.Action != issue.Triage {
		return fmt.Errorf("the issue doesn't need a triage any more: %s", s.decision.Reason)
	}
	if strings.TrimSpace(cmd.Digest) != issue.Digest(s.issue) {
		return errors.New("the issue changed while the worker read it")
	}
	template, err := render.Load(issue.TemplateName, c.path("templates"), c.path("providers"), cmd.Provider)
	if err != nil {
		return err
	}
	text, err := report.Text(template, s.issue, s.maintainers)
	if err != nil {
		return err
	}
	add, remove := issue.Labels(s.issue, report.Findings, s.maintainers)
	if cmd.DryRun {
		fmt.Printf("add labels: %s\nremove labels: %s\n\n%s", strings.Join(add, ", "), strings.Join(remove, ", "), text)
		return nil
	}
	// The labels come first, so that an approval is always newer than the comment.
	if err := s.github.RemoveLabels(ctx, cmd.Number, remove...); err != nil {
		return err
	}
	if err := s.github.AddLabels(ctx, cmd.Number, add...); err != nil {
		return err
	}
	return s.github.Comment(ctx, cmd.Number, text)
}
