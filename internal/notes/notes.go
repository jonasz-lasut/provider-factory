// Package notes loads the knowledge notes for a task.
package notes

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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
	if n.Description == "" || len(n.Tags) == 0 || n.Verified == "" {
		return n, errors.New("a description, tags and the date of the last check are required")
	}
	n.Body = strings.TrimSpace(string(body))
	return n, nil
}

// Text joins notes into one Markdown document.
func Text(all []Note) string {
	var b strings.Builder
	for _, n := range all {
		fmt.Fprintf(&b, "## %s\n\n%s\n\n%s\n\n", strings.TrimSuffix(filepath.Base(n.Path), ".md"), n.Description, n.Body)
	}
	return b.String()
}
