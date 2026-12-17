// Package notes loads the knowledge notes for a task.
package notes

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"sigs.k8s.io/yaml"
)

// Note is one Markdown file with front matter.
type Note struct {
	Path        string   `json:"-"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Verified    string   `json:"verified"`
	Sources     []string `json:"sources,omitempty"`
	Body        string   `json:"-"`
	// Issue, Status and FixedBy describe a bug in another project. FixedBy is the
	// commit on the main branch of that project.
	Issue   string `json:"issue,omitempty"`
	Status  Status `json:"status,omitempty"`
	FixedBy string `json:"fixedBy,omitempty"`
}

// Status is the state of a bug in another project.
type Status string

// States of a bug.
const (
	Open     Status = "open"
	Fixed    Status = "fixed"
	Declined Status = "declined"
)

var commit = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (n Note) validate() error {
	if n.Description == "" || len(n.Tags) == 0 || n.Verified == "" {
		return errors.New("a description, tags and the date of the last check are required")
	}
	switch n.Status {
	case "":
		if n.Issue != "" || n.FixedBy != "" {
			return errors.New("an issue needs a status")
		}
	case Fixed:
		if !commit.MatchString(n.FixedBy) {
			return errors.New("a fixed bug needs the full ID of the commit")
		}
	case Open, Declined:
		if n.FixedBy != "" {
			return fmt.Errorf("a bug with the status %s can't have a commit", n.Status)
		}
	default:
		return fmt.Errorf("unknown status %q", n.Status)
	}
	if n.Status != "" && n.Issue == "" {
		return errors.New("a status needs an issue")
	}
	return nil
}

// Load reads the notes with the tag task/<task> from the directories, in the
// order of the directories and their files. An empty task loads all of them.
func Load(task string, dirs ...string) ([]Note, error) {
	var found []Note
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
				return err
			}
			raw, err := os.ReadFile(path) //nolint:gosec // the directories belong to the factory
			if err != nil {
				return err
			}
			n, err := parse(raw)
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			n.Path = path
			if task == "" || slices.Contains(n.Tags, "task/"+task) {
				found = append(found, n)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("cannot load notes: %w", err)
		}
	}
	return found, nil
}

func parse(raw []byte) (Note, error) {
	var n Note
	rest, ok := bytes.CutPrefix(raw, []byte("---\n"))
	if !ok {
		return n, errors.New("no front matter")
	}
	head, body, ok := bytes.Cut(rest, []byte("\n---\n"))
	if !ok {
		return n, errors.New("the front matter has no end")
	}
	if err := yaml.UnmarshalStrict(head, &n); err != nil {
		return n, err
	}
	n.Body = strings.TrimSpace(string(body))
	return n, n.validate()
}

// Text joins notes into one Markdown document.
func Text(all []Note) string {
	var b strings.Builder
	for _, n := range all {
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", strings.TrimSuffix(filepath.Base(n.Path), ".md"), n.Description)
		if n.Status != "" {
			fmt.Fprintf(&b, "Status: %s\n\n", strings.TrimSpace(fmt.Sprintf("%s %s", n.Status, n.FixedBy)))
		}
		fmt.Fprintf(&b, "%s\n\n", n.Body)
	}
	return b.String()
}
