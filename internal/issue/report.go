package issue

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/jonasz-lasut/provider-factory/internal/render"
)

// Report is what a worker found out about an issue. The texts are Markdown.
type Report struct {
	Findings
	// Comment is for the author of the issue.
	Comment string `json:"comment"`
	// Change says what a pull request would do. A maintainer can ask for it.
	Change string `json:"change,omitempty"`
	// Notes are for a maintainer, such as what's still open.
	Notes string `json:"notes,omitempty"`
}

// LoadReport reads the report of a worker.
func LoadReport(path string) (Report, error) {
	var r Report
	raw, err := os.ReadFile(path) //nolint:gosec // the path is the argument of a local command
	if err != nil {
		return r, fmt.Errorf("cannot read the report: %w", err)
	}
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return r, fmt.Errorf("cannot parse the report: %w", err)
	}
	for _, text := range []*string{&r.Comment, &r.Change, &r.Notes} {
		if *text, err = render.Safe(*text); err != nil {
			return r, fmt.Errorf("cannot publish the report: %w", err)
		}
	}
	switch {
	case !slices.Contains([]Result{High, Low, Information, Answer}, r.Result):
		return r, fmt.Errorf("unknown result %q", r.Result)
	case !slices.Contains([]Kind{Bug, Enhancement, Documentation, Question}, r.Kind):
		return r, fmt.Errorf("unknown kind %q", r.Kind)
	case r.Comment == "":
		return r, errors.New("the report has no comment")
	case r.Result == High && r.Change == "":
		return r, errors.New("high confidence needs a description of the change")
	}
	return r, nil
}

// TemplateName is the file with the layout of a triage comment.
const TemplateName = "triage-comment.md.tmpl"

// Text renders the triage comment. It starts with the marker.
func (r Report) Text(template string, i Issue) (string, error) {
	text, err := render.Text(template, map[string]any{"Report": r, "Command": Command})
	if err != nil {
		return "", err
	}
	return Marker(r.Result, i.Title, i.Body) + "\n" + text, nil
}

// Text is the issue as a worker reads it. Only the role of an author is said
// here, because a login can claim anything.
func Text(i Issue, maintainers Maintainers, bot string) string {
	role := func(login string) string {
		switch {
		case strings.EqualFold(login, bot):
			return "the factory"
		case maintainers.Has(login):
			return "a maintainer"
		case strings.EqualFold(login, i.Author):
			return "the author of the issue"
		default:
			return "somebody else"
		}
	}
	by := "the community"
	if maintainers.Has(i.Author) {
		by = "a maintainer"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\nOpened by %s. Labels: %s\n\n%s\n", i.Title, by, strings.Join(i.Labels, ", "), i.Body)
	for _, c := range i.Comments {
		if claim.MatchString(c.Body) && strings.EqualFold(c.Author, bot) {
			continue
		}
		fmt.Fprintf(&b, "\n---\nComment by %s:\n\n%s\n", role(c.Author), c.Body)
	}
	return b.String()
}
