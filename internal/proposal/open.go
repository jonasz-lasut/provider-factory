package proposal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/jonasz-lasut/provider-factory/internal/crd"
	"github.com/jonasz-lasut/provider-factory/internal/examples"
	"github.com/jonasz-lasut/provider-factory/internal/forge"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/render"
	"github.com/jonasz-lasut/provider-factory/internal/review"
)

// Written is what a worker reports about its branch. The values are Markdown.
type Written struct {
	// Title is the title of a pull request that solves an issue.
	Title string `json:"title,omitempty"`
	// Summary says what changed, for a reviewer.
	Summary string `json:"summary"`
	// Upgrade says what users have to do. It's empty if they don't.
	Upgrade string `json:"upgrade,omitempty"`
	// Tested says what the worker ran and what it showed.
	Tested string `json:"tested"`
	// Open are questions that a maintainer has to decide.
	Open []string `json:"open,omitempty"`
	// Resources are kinds to test although no generated file shows a change.
	Resources []string `json:"resources,omitempty"`
	// GiveUp says why the approved change of an issue doesn't work.
	GiveUp string `json:"giveUp,omitempty"`
	// Replies answer the comments on a pull request.
	Replies []review.Reply `json:"replies,omitempty"`
}

var resource = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*\.[a-z0-9-]+$`)

// LoadWritten reads the report of a worker.
func LoadWritten(path string) (Written, error) {
	var w Written
	raw, err := os.ReadFile(path) //nolint:gosec // the path is the argument of a local command
	if err != nil {
		return w, fmt.Errorf("cannot read the report: %w", err)
	}
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if err := d.Decode(&w); err != nil {
		return w, fmt.Errorf("cannot parse the report: %w", err)
	}
	texts := []*string{&w.Title, &w.Summary, &w.Upgrade, &w.Tested, &w.GiveUp}
	for i := range w.Replies {
		texts = append(texts, &w.Replies[i].Text)
	}
	for i := range w.Open {
		texts = append(texts, &w.Open[i])
	}
	for _, text := range texts {
		if *text, err = render.Safe(*text); err != nil {
			return w, fmt.Errorf("cannot publish the report: %w", err)
		}
	}
	if w.Summary == "" || w.Tested == "" {
		return w, errors.New("the report needs a summary and what was tested")
	}
	for _, r := range w.Resources {
		if !resource.MatchString(r) {
			return w, fmt.Errorf("%q isn't a kind like Agent.managedagents", r)
		}
	}
	if len(w.Title) > longestSubject || strings.Contains(w.Title, "\n") {
		return w, fmt.Errorf("the title has to be one line of at most %d characters", longestSubject)
	}
	return w, nil
}

// TemplateName is the file with the layout of a pull request.
const TemplateName = "pull-request.md.tmpl"

// Description is what the text of a pull request is made of.
type Description struct {
	// Upstream and Releases are set for a bump of the Terraform provider.
	Upstream string
	Releases []string
	// Issue is the one that the pull request solves, or 0.
	Issue    int
	Written  Written
	Breaking []crd.ResourceChanges
	// Kinds are the new ones.
	Kinds    []string
	Examples examples.Selection
}

// Describe collects the facts about a branch.
func Describe(i impact.Impact, w Written, s examples.Selection) Description {
	d := Description{Written: w, Breaking: crd.Group(i.Breaking()), Examples: s}
	for _, c := range i.CRDs {
		group, _, _ := strings.Cut(c.Group, ".")
		if kind := c.Kind + "." + group; !c.Breaking && c.Path == "" && c.Version == "" && !slices.Contains(d.Kinds, kind) {
			d.Kinds = append(d.Kinds, kind)
		}
	}
	return d
}

// Text renders the description. The facts come from files that a worker wrote, so
// they need the same care as its report.
func (d Description) Text(template string) (string, error) {
	text, err := render.Text(template, d)
	return render.Quiet(text), err
}

// Labels are the labels of the pull request.
func (d Description) Labels() []string {
	labels := []string{"automated"}
	if len(d.Examples.Untested) > 0 || len(d.Written.Open) > 0 {
		labels = append(labels, "needs:maintainer-intervention")
	}
	return labels
}

// Forge is what opening a pull request needs from GitHub.
type Forge interface {
	CreatePullRequest(ctx context.Context, branch, base, title, body string) (forge.PullRequest, error)
	AddLabels(ctx context.Context, number int, labels ...string) error
	Comment(ctx context.Context, number int, body string) error
}

// Request is a pull request to open.
type Request struct {
	Branch, Base, Title, Body string
	Labels, Comments          []string
}

// Open creates the pull request for a pushed branch and starts its tests.
func Open(ctx context.Context, f Forge, r Request) (forge.PullRequest, error) {
	pr, err := f.CreatePullRequest(ctx, r.Branch, r.Base, r.Title, r.Body)
	if err != nil {
		return pr, err
	}
	// A failure after this point leaves a pull request that a person can go on
	// with, so all steps are tried.
	errs := []error{f.AddLabels(ctx, pr.Number, r.Labels...)}
	for _, c := range r.Comments {
		errs = append(errs, f.Comment(ctx, pr.Number, c))
	}
	return pr, errors.Join(errs...)
}

// Conversation is what answering comments needs from GitHub.
type Conversation interface {
	EditBody(ctx context.Context, number int, body string) error
	AddLabels(ctx context.Context, number int, labels ...string) error
	ReplyOnLine(ctx context.Context, number int, comment int64, body string) error
	Comment(ctx context.Context, number int, body string) error
}

// Update is a round of answers on a pull request.
type Update struct {
	Number   int
	Body     string
	Decision review.Decision
	Replies  []review.Reply
	// Commits are the subjects of the pushed commits. There can be none.
	Commits []string
	// Labels and Tests are only for new commits.
	Labels, Tests []string
}

// Publish answers the comments. The answer with the marker comes after the others:
// if something fails before it, the next round starts again.
func (u Update) Publish(ctx context.Context, f Conversation) error {
	if err := f.EditBody(ctx, u.Number, u.Body); err != nil {
		return err
	}
	for _, r := range u.Replies {
		if slices.ContainsFunc(u.Decision.New, func(c review.Comment) bool { return c.ID == r.Comment && c.OnLine() }) {
			if err := f.ReplyOnLine(ctx, u.Number, r.Comment, r.Text); err != nil {
				return err
			}
		}
	}
	if err := f.Comment(ctx, u.Number, review.Answer(u.Decision, u.Replies, u.Decision.Seen(), u.Commits)); err != nil {
		return err
	}
	if len(u.Commits) == 0 {
		return nil
	}
	errs := []error{f.AddLabels(ctx, u.Number, u.Labels...)}
	for _, c := range u.Tests {
		errs = append(errs, f.Comment(ctx, u.Number, c))
	}
	return errors.Join(errs...)
}
