package release

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"golang.org/x/mod/semver"

	"github.com/jonasz-lasut/provider-factory/internal/crd"
	"github.com/jonasz-lasut/provider-factory/internal/forge"
)

// Written is the part of the notes that needs judgment, in Markdown.
type Written struct {
	Summary          string `json:"summary,omitempty"`
	UpgradeNotes     string `json:"upgradeNotes,omitempty"`
	Features         string `json:"features,omitempty"`
	BugFixes         string `json:"bugFixes,omitempty"`
	KnownLimitations string `json:"knownLimitations,omitempty"`
}

// LoadWritten reads the written part from a JSON file.
func LoadWritten(path string) (Written, error) {
	var w Written
	if path == "" {
		return w, nil
	}
	f, err := os.Open(path) //nolint:gosec // the path is the argument of a local command
	if err != nil {
		return w, fmt.Errorf("cannot read written notes: %w", err)
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err := d.Decode(&w); err != nil {
		return w, fmt.Errorf("cannot parse written notes %s: %w", path, err)
	}
	return w, nil
}

const templateName = "release-notes.md.tmpl"

// LoadTemplate returns the template of a provider, or the shared one if the
// provider has none.
func LoadTemplate(templates, profiles, provider string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(profiles, provider, templateName)) //nolint:gosec // as above
	if errors.Is(err, fs.ErrNotExist) {
		raw, err = os.ReadFile(filepath.Join(templates, templateName)) //nolint:gosec // as above
	}
	if err != nil {
		return "", fmt.Errorf("cannot read template: %w", err)
	}
	return string(raw), nil
}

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
	Written      Written
	PullRequests PullRequests
}

// Data is what the template can use.
type Data struct {
	Version         string
	Next            string
	Channel         Channel
	Nightly         bool
	Since           string
	PreviousNightly string
	Package         string
	BothScopes      bool
	Breaking        []ResourceChanges
	Fields          []ResourceChanges
	Resources       []NewResources
	Dependencies    []Dependency
	Security        []Module
	Written         Written
	PullRequests    string

	repository string
}

// CompareURL is the page that compares an earlier release with this one.
func (d Data) CompareURL(since string) string {
	return fmt.Sprintf("%s/compare/%s...%s", d.repository, since, d.Version)
}

// ResourceChanges are the changes of one kind, named Kind.group.
type ResourceChanges struct {
	Resource string
	Changes  []FieldChange
}

// FieldChange is a change that can occur in the spec, in the status or in both.
type FieldChange struct {
	Field   string
	Summary string
	places  []string
}

// Where names the places of the change.
func (c FieldChange) Where() string { return strings.Join(c.places, ", ") }

// NewResources are the kinds that one pull request added to a group.
type NewResources struct {
	Group       string
	Kinds       []string
	Terraform   []string
	PullRequest *forge.PullRequest
}

// Module is a Go module at a version.
type Module struct{ Path, Version string }

var blankLines = regexp.MustCompile(`\n{3,}`)

// Write renders the notes of a plan.
func (w Writer) Write(ctx context.Context, p Plan) (string, error) {
	next, _, nightly := strings.Cut(p.Version, "-")
	d := Data{
		Version: p.Version, Next: next, Channel: p.Channel, Nightly: nightly, Since: p.Notes.Since,
		Package: w.Package, Dependencies: p.Notes.Dependencies, Written: w.Written, repository: w.Repository,
	}
	if nightly && p.Previous != p.Notes.Since {
		d.PreviousNightly = p.Previous
	}
	var fields []crd.Change
	for _, c := range p.Notes.Impact.CRDs {
		d.BothScopes = d.BothScopes || strings.Contains(c.Group, ".m.")
		if !c.Breaking && (c.Path != "" || c.Version != "") {
			fields = append(fields, c)
		}
	}
	d.Breaking, d.Fields = group(p.Notes.Impact.Breaking()), group(fields)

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

	t, err := template.New(templateName).Funcs(template.FuncMap{"join": strings.Join}).Parse(w.Template)
	if err != nil {
		return "", fmt.Errorf("cannot parse template: %w", err)
	}
	var b strings.Builder
	if err := t.Execute(&b, d); err != nil {
		return "", fmt.Errorf("cannot render template: %w", err)
	}
	return strings.TrimSpace(blankLines.ReplaceAllString(b.String(), "\n\n")) + "\n", nil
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

var places = []struct{ prefix, name string }{
	{"spec.forProvider.", "spec"}, {"spec.initProvider.", "spec"}, {"status.atProvider.", "status"},
}

// group collects changes by kind. Both scopes of a kind have the same fields,
// and a field is usually in the spec as well as in the status.
func group(changes []crd.Change) []ResourceChanges {
	var resources []ResourceChanges
	for _, c := range changes {
		short, _, _ := strings.Cut(c.Group, ".")
		name := c.Kind + "." + short
		i := slices.IndexFunc(resources, func(r ResourceChanges) bool { return r.Resource == name })
		if i < 0 {
			i = len(resources)
			resources = append(resources, ResourceChanges{Resource: name})
		}

		f, in := FieldChange{Field: c.Path, Summary: c.Summary}, ""
		if c.Path == "" && c.Version != "" {
			f.Field = c.Version
		}
		for _, p := range places {
			if rest, ok := strings.CutPrefix(c.Path, p.prefix); ok {
				f.Field, in = rest, p.name
			}
		}
		r := &resources[i]
		j := slices.IndexFunc(r.Changes, func(o FieldChange) bool { return o.Field == f.Field && o.Summary == f.Summary })
		if j < 0 {
			j = len(r.Changes)
			r.Changes = append(r.Changes, f)
		}
		if in != "" && !slices.Contains(r.Changes[j].places, in) {
			r.Changes[j].places = append(r.Changes[j].places, in)
		}
	}
	return resources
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
