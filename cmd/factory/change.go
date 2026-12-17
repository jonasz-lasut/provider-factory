package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jonasz-lasut/provider-factory/internal/bump"
	"github.com/jonasz-lasut/provider-factory/internal/examples"
	"github.com/jonasz-lasut/provider-factory/internal/forge"
	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/issue"
	"github.com/jonasz-lasut/provider-factory/internal/notes"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
	"github.com/jonasz-lasut/provider-factory/internal/proposal"
	"github.com/jonasz-lasut/provider-factory/internal/render"
	"github.com/jonasz-lasut/provider-factory/internal/review"
)

const (
	kindIssue       = "issue"
	kindPullRequest = "pull-request"
)

type changeNextCmd struct {
	target
	Kind   string `arg:"" enum:"issue,pull-request" help:"What to work on: issue or pull-request."`
	Number int    `arg:"" help:"Number of the issue or the pull request."`
	App    string `env:"FACTORY_APP_SLUG" required:"" help:"Slug of the GitHub App that the factory works as." placeholder:"SLUG"`
	Token  string `env:"GITHUB_TOKEN,GH_TOKEN" help:"GitHub token. A public repository needs none to read." placeholder:"TOKEN"`
	RunID  int64  `name:"run" env:"GITHUB_RUN_ID" help:"Workflow run that does the work. Its own claim doesn't stop it." placeholder:"ID"`
}

func (cmd changeNextCmd) bot() string { return cmd.App + "[bot]" }

// work is an issue to solve or a pull request to revise.
type work struct {
	Ready  bool   `json:"ready"`
	Reason string `json:"reason"`
	// Branch is the one to push to, and Start the branch to begin with.
	Branch string `json:"branch"`
	Start  string `json:"start"`

	profile     profile.Profile
	github      *forge.GitHub
	maintainers issue.Maintainers
	issue       issue.Issue
	pull        review.PullRequest
	review      review.Decision
}

func (cmd changeNextCmd) read(ctx context.Context, c *cli) (w work, err error) {
	if w.profile, err = profile.Load(c.path("providers"), cmd.Provider); err != nil {
		return w, err
	}
	if w.github, err = forge.New(w.profile.Owner(), w.profile.Name(), cmd.Token); err != nil {
		return w, err
	}
	if w.maintainers, err = w.github.Maintainers(ctx, w.profile.Branch); err != nil {
		return w, err
	}
	if cmd.Kind == kindIssue {
		if w.issue, err = w.github.Issue(ctx, cmd.Number); err != nil {
			return w, err
		}
		d := issue.Decide(w.issue, w.maintainers, cmd.bot())
		w.Ready, w.Reason = d.Action == issue.Implement, d.Reason
		w.Branch, w.Start = issue.Branch(cmd.Number), w.profile.Branch
		if run, ok := w.issue.ClaimedBy(cmd.bot(), cmd.RunID, time.Now()); ok && w.Ready {
			w.Ready, w.Reason = false, "run "+run+" works on it"
		}
		return w, nil
	}
	if w.pull, err = w.github.Review(ctx, cmd.Number); err != nil {
		return w, err
	}
	w.review = review.Decide(w.pull, w.maintainers, cmd.bot())
	w.Ready, w.Reason = w.review.Action == review.Revise, w.review.Reason
	w.Branch, w.Start = w.review.Branch, w.review.Branch
	return w, nil
}

func (cmd changeNextCmd) Run(ctx context.Context, c *cli) error {
	w, err := cmd.read(ctx, c)
	if err != nil {
		return err
	}
	return cmd.print(w, func() { fmt.Printf("ready: %t, %s\n", w.Ready, w.Reason) })
}

type changeClaimCmd struct {
	changeNextCmd
	Server     string `env:"GITHUB_SERVER_URL" default:"https://github.com" help:"Address of GitHub." placeholder:"URL"`
	Repository string `env:"GITHUB_REPOSITORY" required:"" help:"Repository with the workflows of the factory." placeholder:"OWNER/NAME"`
	Commit     string `env:"GITHUB_SHA" required:"" help:"Commit of the factory that does the work." placeholder:"COMMIT"`
}

func (cmd changeClaimCmd) Run(ctx context.Context, c *cli) error {
	w, err := cmd.read(ctx, c)
	if err != nil {
		return err
	}
	if cmd.Kind != kindIssue || cmd.RunID == 0 {
		return errors.New("a claim needs an issue and the ID of a run")
	}
	if !w.Ready {
		return fmt.Errorf("there's nothing to claim: %s", w.Reason)
	}
	request, _ := w.issue.Request(w.maintainers, cmd.bot())
	home := cmd.Server + "/" + cmd.Repository
	return w.github.Comment(ctx, cmd.Number, issue.Claim{
		Run: cmd.RunID, RunURL: fmt.Sprintf("%s/actions/runs/%d", home, cmd.RunID),
		Commit: cmd.Commit, CommitURL: home + "/commit/" + cmd.Commit,
		Request: request.URL, Started: time.Now(),
	}.Text())
}

type changeFinishCmd struct {
	changeNextCmd
	Outcome string `required:"" enum:"success,failure,cancelled,skipped" help:"How the run ended: success, failure, cancelled or skipped."`
}

func (cmd changeFinishCmd) Run(ctx context.Context, c *cli) error {
	w, err := cmd.read(ctx, c)
	if err != nil {
		return err
	}
	claimed, ok := w.issue.ClaimOf(cmd.bot(), cmd.RunID)
	if !ok {
		return fmt.Errorf("run %d has no claim on issue %d", cmd.RunID, cmd.Number)
	}
	return w.github.EditComment(ctx, claimed.ID, w.issue.Finish(claimed, cmd.RunID, issue.Outcome(cmd.Outcome), time.Now()))
}

type changePromptCmd struct {
	changeNextCmd
	Work string `required:"" help:"Directory with the upstream clone. The conversation and its state are written to it." type:"existingdir" placeholder:"DIR"`
}

func (cmd changePromptCmd) Run(ctx context.Context, c *cli) error {
	if cmd.Checkout == "" {
		return errors.New("--checkout is required: the worker changes it")
	}
	w, err := cmd.read(ctx, c)
	if err != nil {
		return err
	}
	if !w.Ready {
		return fmt.Errorf("there's nothing to do: %s", w.Reason)
	}
	repo := git.Open(cmd.Checkout)
	start, err := repo.Commit(ctx, "HEAD")
	if err != nil {
		return err
	}
	conversation, seen := issue.Text(w.issue, w.maintainers, cmd.bot()), issue.Digest(w.issue)
	if cmd.Kind == kindPullRequest {
		if start != w.pull.Head {
			return fmt.Errorf("the checkout is at %s, but the pull request is at %s", start, w.pull.Head)
		}
		conversation = review.Text(w.pull, w.review, w.maintainers, cmd.bot())
		seen = w.review.Seen().UTC().Format(time.RFC3339)
		if err := os.WriteFile(filepath.Join(cmd.Work, "description.md"), []byte(w.pull.Body), 0o600); err != nil {
			return err
		}
	}
	for name, text := range map[string]string{"conversation.md": conversation, "seen": seen, "start": start} {
		if err := os.WriteFile(filepath.Join(cmd.Work, name), []byte(text), 0o600); err != nil {
			return err
		}
	}
	all, err := changeNotes(ctx, c, cmd.Provider, w.Branch, repo)
	if err != nil {
		return err
	}
	makefile, err := repo.Show(ctx, "HEAD", "Makefile")
	if err != nil {
		return err
	}
	template, err := os.ReadFile(filepath.Join(c.path("prompts"), "change.md.tmpl"))
	if err != nil {
		return fmt.Errorf("cannot read the prompt: %w", err)
	}
	upstream := w.profile.TerraformProvider
	text, err := render.Text(string(template), map[string]any{
		"Provider": cmd.Provider, "Revise": cmd.Kind == kindPullRequest, "Title": w.pull.Title, "Branch": w.Branch, "Base": w.profile.Branch,
		"Start": start, "Work": cmd.Work, "Upstream": upstream.Repository, "Pinned": "v" + impact.Variable(makefile, upstream.VersionVariable),
		"Notes": notes.Text(all),
	})
	if err != nil {
		return err
	}
	fmt.Print(text)
	return nil
}

// changeNotes loads what helps with a change. A bump has notes of its own.
func changeNotes(ctx context.Context, c *cli, provider, branch string, repo *git.Repo) ([]notes.Note, error) {
	tasks := []string{"config", "review"}
	if strings.HasPrefix(branch, bump.BranchPrefix) {
		tasks = append(tasks, "bump")
	}
	var all []notes.Note
	for _, task := range tasks {
		found, err := notes.Load(task, c.path("knowledge"), filepath.Join(c.path("providers"), provider, "knowledge"))
		if err != nil {
			return nil, err
		}
		for _, n := range found {
			if !slices.ContainsFunc(all, func(o notes.Note) bool { return o.Path == n.Path }) {
				all = append(all, n)
			}
		}
	}
	return dropSolved(ctx, repo, "HEAD", all)
}

type changePublishCmd struct {
	changeNextCmd
	Author string `env:"FACTORY_COMMIT_EMAIL" required:"" help:"E-mail address that all commits must have." placeholder:"EMAIL"`
	Head   string `default:"HEAD" help:"Commit or branch with the work."`
	Start  string `required:"" help:"Commit that the worker began with." placeholder:"COMMIT"`
	Seen   string `required:"" help:"State of the conversation that the worker read." placeholder:"STATE"`
	Report string `required:"" help:"JSON file with the report of the worker." type:"existingfile" placeholder:"FILE"`
	DryRun bool   `help:"Print what would be published."`
}

func (cmd changePublishCmd) Run(ctx context.Context, c *cli) error {
	written, err := proposal.LoadWritten(cmd.Report)
	if err != nil {
		return err
	}
	w, err := cmd.read(ctx, c)
	if err != nil {
		return err
	}
	if !w.Ready {
		return fmt.Errorf("there's nothing to do any more: %s", w.Reason)
	}
	_, repo, cleanup, err := cmd.open(ctx, c)
	if err != nil {
		return err
	}
	defer cleanup()
	if cmd.Kind == kindIssue {
		return cmd.solve(ctx, c, w, repo, written)
	}
	return cmd.revise(ctx, c, w, repo, written)
}

// solve opens the pull request for an issue.
func (cmd changePublishCmd) solve(ctx context.Context, c *cli, w work, repo *git.Repo, written proposal.Written) error {
	if cmd.Seen != issue.Digest(w.issue) {
		return errors.New("the issue changed while the worker solved it")
	}
	if written.GiveUp != "" {
		return cmd.giveUp(ctx, c, w, written.GiveUp)
	}
	if written.Title == "" {
		return errors.New("the report has no title")
	}
	base, head, err := checkCmd{target: cmd.target, Author: cmd.Author, Head: cmd.Head}.check(ctx, w.profile, repo)
	if err != nil {
		return err
	}
	d, body, err := describe(ctx, c, cmd.Provider, w.profile, repo, base, head, w.Branch, written)
	if err != nil {
		return err
	}
	request := proposal.Request{
		Branch: w.Branch, Base: w.profile.Branch, Title: written.Title, Body: body,
		Labels: d.Labels(), Comments: d.Examples.Comments(),
	}
	return publish(ctx, w.profile, w.github, repo, cmd.Token, head, request, cmd.DryRun)
}

// giveUp corrects the triage, so that the issue waits for a maintainer.
func (cmd changePublishCmd) giveUp(ctx context.Context, c *cli, w work, reason string) error {
	report := issue.Report{Findings: issue.Findings{Result: issue.Low}, Comment: "The proposed change doesn't work out.\n\n" + reason}
	template, err := render.Load(issue.TemplateName, c.path("templates"), c.path("providers"), cmd.Provider)
	if err != nil {
		return err
	}
	text, err := report.Text(template, w.issue)
	if err != nil {
		return err
	}
	add, remove := issue.Labels(w.issue, report.Findings)
	if cmd.DryRun {
		fmt.Printf("add labels: %s\nremove labels: %s\n\n%s", strings.Join(add, ", "), strings.Join(remove, ", "), text)
		return nil
	}
	if err := w.github.RemoveLabels(ctx, cmd.Number, remove...); err != nil {
		return err
	}
	if err := w.github.AddLabels(ctx, cmd.Number, add...); err != nil {
		return err
	}
	return w.github.Comment(ctx, cmd.Number, text)
}

// revise answers the comments on a pull request, and adds commits if there are any.
func (cmd changePublishCmd) revise(ctx context.Context, c *cli, w work, repo *git.Repo, written proposal.Written) error {
	if w.pull.Head != cmd.Start {
		return errors.New("the branch changed while the worker revised it")
	}
	seen, err := time.Parse(time.RFC3339, cmd.Seen)
	if err != nil {
		return fmt.Errorf("cannot read the state: %w", err)
	}
	d := w.review.Until(seen)
	if err := review.Match(d, written.Replies); err != nil {
		return err
	}
	head, err := repo.Commit(ctx, cmd.Head)
	if err != nil {
		return err
	}
	u := proposal.Update{Number: cmd.Number, Decision: d, Replies: written.Replies}
	if head != cmd.Start {
		// Maintainers can push to the branch too, so only the new commits count.
		problems, err := proposal.Check(ctx, repo, cmd.Start, head, cmd.Author)
		if err != nil {
			return err
		}
		if len(problems) > 0 {
			return fmt.Errorf("the branch isn't ready:\n- %s", strings.Join(problems, "\n- "))
		}
		commits, err := repo.Log(ctx, cmd.Start, head)
		if err != nil {
			return err
		}
		for _, commit := range commits {
			subject, _, _ := strings.Cut(commit.Message, "\n")
			u.Commits = append(u.Commits, subject)
		}
	}
	base, err := repo.MergeBase(ctx, w.profile.Branch, head)
	if err != nil {
		return err
	}
	description, body, err := describe(ctx, c, cmd.Provider, w.profile, repo, base, head, w.Branch, written)
	if err != nil {
		return err
	}
	u.Body, u.Labels, u.Tests = body, description.Labels(), description.Examples.Comments()
	if cmd.DryRun {
		fmt.Printf("%s\n---\n\n%s", u.Body, review.Answer(d, u.Replies, seen, u.Commits))
		return nil
	}
	if len(u.Commits) > 0 {
		if err := repo.Push(ctx, w.profile.URL(), cmd.Token, head, w.Branch); err != nil {
			return err
		}
	}
	return u.Publish(ctx, w.github)
}

// describe collects the facts about a branch and renders the description of its
// pull request.
func describe(ctx context.Context, c *cli, provider string, p profile.Profile, repo *git.Repo, base, head, branch string, written proposal.Written) (proposal.Description, string, error) {
	var none proposal.Description
	changes, err := impact.Assess(ctx, repo, p, base, head)
	if err != nil {
		return none, "", err
	}
	selection, err := examples.Select(ctx, repo, p, base, head, written.Resources)
	if err != nil {
		return none, "", err
	}
	d := proposal.Describe(changes, written, selection)
	d.Issue = issue.FromBranch(branch)
	isBump := strings.HasPrefix(branch, bump.BranchPrefix)
	if isBump != (changes.TerraformProvider != nil) {
		return none, "", errors.New("the version of the Terraform provider changes in a bump, and only there")
	}
	if isBump {
		target, err := pinned(ctx, p, repo, base, head)
		if err != nil {
			return none, "", err
		}
		d.Upstream, d.Releases = p.TerraformProvider.Repository, target.Releases
	}
	template, err := render.Load(proposal.TemplateName, c.path("templates"), c.path("providers"), provider)
	if err != nil {
		return none, "", err
	}
	body, err := d.Text(template)
	return d, body, err
}

// publish pushes a branch and opens its pull request.
func publish(ctx context.Context, p profile.Profile, github *forge.GitHub, repo *git.Repo, token, head string, r proposal.Request, dryRun bool) error {
	if dryRun {
		fmt.Printf("# %s\n\nLabels: %s\n\n%s\n%s\n", r.Title, strings.Join(r.Labels, ", "), r.Body, strings.Join(r.Comments, "\n"))
		return nil
	}
	if err := repo.Push(ctx, p.URL(), token, head, r.Branch); err != nil {
		return err
	}
	pr, err := proposal.Open(ctx, github, r)
	if pr.URL != "" {
		fmt.Println(pr.URL)
	}
	return err
}
