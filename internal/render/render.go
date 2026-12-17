// Package render loads and renders the Markdown templates of the factory.
package render

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
)

// Load returns the template of a provider, or the shared one if the provider
// has none.
func Load(name, templates, profiles, provider string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(profiles, provider, name)) //nolint:gosec // the directories belong to the factory
	if errors.Is(err, fs.ErrNotExist) {
		raw, err = os.ReadFile(filepath.Join(templates, name)) //nolint:gosec // as above
	}
	if err != nil {
		return "", fmt.Errorf("cannot read template: %w", err)
	}
	return string(raw), nil
}

var blankLines = regexp.MustCompile(`\n{3,}`)

// Text renders a template and removes the blank lines of empty sections.
func Text(text string, data any) (string, error) {
	t, err := template.New("text").Option("missingkey=error").Funcs(template.FuncMap{"join": strings.Join}).Parse(text)
	if err != nil {
		return "", fmt.Errorf("cannot parse template: %w", err)
	}
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil {
		return "", fmt.Errorf("cannot render template: %w", err)
	}
	return strings.TrimSpace(blankLines.ReplaceAllString(b.String(), "\n\n")) + "\n", nil
}
