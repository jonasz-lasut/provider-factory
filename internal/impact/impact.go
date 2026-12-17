// Package impact finds out what the changes between two commits of a provider
// mean for its users.
package impact

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/jonasz-lasut/provider-factory/internal/crd"
	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
)

// Impact is the result of an assessment.
type Impact struct {
	// Files are the changed files that are part of the package.
	Files             []string     `json:"files,omitempty"`
	TerraformProvider *Bump        `json:"terraformProvider,omitempty"`
	CRDs              []crd.Change `json:"crds,omitempty"`
}

// Any reports whether users can notice the changes.
func (i Impact) Any() bool { return len(i.Files) > 0 || i.TerraformProvider != nil }

// Bump is a version change of the Terraform provider.
type Bump struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Breaking returns the CRD changes that break users.
func (i Impact) Breaking() []crd.Change {
	return slices.DeleteFunc(slices.Clone(i.CRDs), func(c crd.Change) bool { return !c.Breaking })
}

const crdDirectory = "package/crds/"

// Files below these paths aren't part of the published package. The inputs of
// the code generator are listed because their effect shows in its output.
var (
	unpublishedDirectories = []string{
		"build/", "cluster/local/", "cluster/test/", "docs/", "examples/",
		"examples-generated/", "extensions/", "scripts/",
	}
	unpublishedFiles = []string{
		"CODEOWNERS", "LICENSE", "Makefile", "build",
		"config/generated.lst", "config/provider-metadata.yaml", "config/schema.json",
	}
)

func published(file string) bool {
	// Settings of tools, such as .github and .factory.
	if strings.HasPrefix(file, ".") {
		return false
	}
	if slices.Contains(unpublishedFiles, file) || strings.HasSuffix(file, ".md") || strings.HasSuffix(file, "_test.go") {
		return false
	}
	if strings.Contains("/"+path.Dir(file)+"/", "/testdata/") {
		return false
	}
	return !slices.ContainsFunc(unpublishedDirectories, func(d string) bool { return strings.HasPrefix(file, d) })
}

// Assess compares two commits of a provider repository.
func Assess(ctx context.Context, repo *git.Repo, p profile.Profile, base, head string) (Impact, error) {
	var result Impact
	files, err := repo.Changed(ctx, base, head)
	if err != nil {
		return result, err
	}
	for _, f := range files {
		if strings.HasPrefix(f.Path, crdDirectory) {
			changes, err := compareCRD(ctx, repo, f.Path, base, head)
			if err != nil {
				return result, err
			}
			result.CRDs = append(result.CRDs, changes...)
		}
		if published(f.Path) {
			result.Files = append(result.Files, f.Path)
		}
	}

	from, to, err := both(ctx, repo, "Makefile", base, head)
	if err != nil {
		return result, err
	}
	before, after := Variable(from, p.TerraformProvider.VersionVariable), Variable(to, p.TerraformProvider.VersionVariable)
	if before != after {
		result.TerraformProvider = &Bump{From: before, To: after}
	}
	return result, nil
}

func compareCRD(ctx context.Context, repo *git.Repo, file, base, head string) ([]crd.Change, error) {
	before, after, err := both(ctx, repo, file, base, head)
	if err != nil {
		return nil, err
	}
	changes, err := crd.Compare(before, after)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return changes, nil
}

func both(ctx context.Context, repo *git.Repo, file, base, head string) (before, after string, err error) {
	if before, err = repo.Show(ctx, base, file); err != nil {
		return "", "", err
	}
	after, err = repo.Show(ctx, head, file)
	return before, after, err
}

// Variable returns the value that a Makefile assigns to a variable.
func Variable(makefile, name string) string {
	m := regexp.MustCompile(`(?m)^(?:export\s+)?` + regexp.QuoteMeta(name) + `\s*[?:]?=\s*(\S+)`).FindStringSubmatch(makefile)
	if m == nil {
		return ""
	}
	return m[1]
}
