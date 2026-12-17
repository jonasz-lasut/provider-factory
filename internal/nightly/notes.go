package nightly

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/jonasz-lasut/provider-factory/internal/crd"
	"github.com/jonasz-lasut/provider-factory/internal/forge"
	"github.com/jonasz-lasut/provider-factory/internal/render"
	"github.com/jonasz-lasut/provider-factory/internal/version"
)

// TemplateName is the file with the layout of the notes.
const TemplateName = "nightly-notes.md.tmpl"

// PullRequests is what the notes need from GitHub.
type PullRequests interface {
	PullRequestNotes(ctx context.Context, tag, previous, commit string) (string, error)
	PullRequestOf(ctx context.Context, commit string) (forge.PullRequest, error)
}

// Writer renders release notes. Without PullRequests, the notes don't mention
// any.
type Writer struct {
	Template     string
	Repository   string
	Package      string
	PullRequests PullRequests
}

// Data is what the template can use.
type Data struct {
	Version         string
	Next            string
	Since           string
	PreviousNightly string
	Package         string
	BothScopes      bool
	Breaking        []crd.ResourceChanges
	Fields          []crd.ResourceChanges
	Resources       []NewResources
	Dependencies    []Dependency
	Security        []Module
	PullRequests    string

	repository string
}

// CompareURL is the page that compares an earlier release with this one.
func (d Data) CompareURL(since string) string {
	return fmt.Sprintf("%s/compare/%s...%s", d.repository, since, d.Version)
}

// NewResources are the kinds that one pull request added to a group.
type NewResources struct {
	Group       string
	Kinds       []string
	Terraform   []string
	PullRequest *forge.PullRequest
}

// Module is a Go module at a version.
type Module struct{ Path, Version string }

// Write renders the notes of a plan.
func (w Writer) Write(ctx context.Context, p Plan) (string, error) {
	next, _, _ := strings.Cut(p.Version, "-")
	d := Data{
		Version: p.Version, Next: next, Since: p.Notes.Since,
		Package: w.Package, Dependencies: p.Notes.Dependencies, repository: w.Repository,
	}
	if version.IsNightly(p.Previous) {
		d.PreviousNightly = p.Previous
	}
	var fields []crd.Change
	for _, c := range p.Notes.Impact.CRDs {
		d.BothScopes = d.BothScopes || strings.Contains(c.Group, ".m.")
		if !c.Breaking && (c.Path != "" || c.Version != "") {
			fields = append(fields, c)
		}
	}
	d.Breaking, d.Fields = crd.Group(p.Notes.Impact.Breaking()), crd.Group(fields)

	if w.PullRequests != nil {
		var err error
		if d.PullRequests, err = w.PullRequests.PullRequestNotes(ctx, p.Version, p.Notes.Since, p.Commit); err != nil {
			return "", err
		}
		d.Security = securityUpdates(d.PullRequests)
	}
	var err error
	if d.Resources, err = w.resources(ctx, p.Notes.Resources); err != nil {
		return "", err
	}

	return render.Text(w.Template, d)
}

// resources puts the kinds of a group that came with the same pull request into
// one row.
func (w Writer) resources(ctx context.Context, added []Resource) ([]NewResources, error) {
	var rows []NewResources
	for _, r := range added {
		var pr forge.PullRequest
		if w.PullRequests != nil {
			var err error
			if pr, err = w.PullRequests.PullRequestOf(ctx, r.Commit); err != nil {
				return nil, err
			}
		}
		i := slices.IndexFunc(rows, func(row NewResources) bool {
			return row.Group == r.Group && (row.PullRequest == nil && pr.Number == 0 || row.PullRequest != nil && *row.PullRequest == pr)
		})
		if i < 0 {
			i = len(rows)
			rows = append(rows, NewResources{Group: r.Group})
			if pr.Number != 0 {
				rows[i].PullRequest = &pr
			}
		}
		rows[i].Kinds = append(rows[i].Kinds, r.Kind)
		rows[i].Terraform = append(rows[i].Terraform, r.Terraform)
	}
	return rows, nil
}

// securityTitle is how Renovate names a pull request that closes a finding.
var securityTitle = regexp.MustCompile(`(?m)^\* Update module (\S+) to (v\S+) \[SECURITY\]`)

func securityUpdates(pullRequests string) []Module {
	latest := map[string]string{}
	for _, m := range securityTitle.FindAllStringSubmatch(pullRequests, -1) {
		if semver.Compare(m[2], latest[m[1]]) > 0 {
			latest[m[1]] = m[2]
		}
	}
	var modules []Module
	for path, version := range latest {
		modules = append(modules, Module{Path: path, Version: version})
	}
	slices.SortFunc(modules, func(a, b Module) int { return cmp.Compare(a.Path, b.Path) })
	return modules
}
