package proposal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/jonasz-lasut/provider-factory/internal/crd"
	"github.com/jonasz-lasut/provider-factory/internal/examples"
	"github.com/jonasz-lasut/provider-factory/internal/forge"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/render"
)

// Written is what a worker reports about its branch. The values are Markdown.
type Written struct {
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
}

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
	texts := []*string{&w.Summary, &w.Upgrade, &w.Tested}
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
	return w, nil
}

// TemplateName is the file with the layout of a bump's pull request.
const TemplateName = "bump-pull-request.md.tmpl"

// Bump is what the text of a bump's pull request is made of.
type Bump struct {
	Upstream string
	From, To string
	Releases []string
	Written  Written
	Breaking []crd.ResourceChanges
	// Kinds are the new ones.
	Kinds    []string
	Examples examples.Selection
}

// NewBump collects the facts about a bump.
func NewBump(upstream string, i impact.Impact, releases []string, w Written, s examples.Selection) (Bump, error) {
	if i.TerraformProvider == nil {
		return Bump{}, errors.New("the branch doesn't change the version of the Terraform provider")
	}
	b := Bump{
		Upstream: upstream, From: i.TerraformProvider.From, To: i.TerraformProvider.To,
		Releases: releases, Written: w, Breaking: crd.Group(i.Breaking()), Examples: s,
	}
	for _, c := range i.CRDs {
		group, _, _ := strings.Cut(c.Group, ".")
		if kind := c.Kind + "." + group; !c.Breaking && c.Path == "" && c.Version == "" && !slices.Contains(b.Kinds, kind) {
			b.Kinds = append(b.Kinds, kind)
		}
	}
	return b, nil
}

// Text renders the description of the pull request.
func (b Bump) Text(template string) (string, error) { return render.Text(template, b) }

// Labels are the labels of the pull request.
func (b Bump) Labels() []string {
	labels := []string{"automated"}
	if len(b.Examples.Untested) > 0 || len(b.Written.Open) > 0 {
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
