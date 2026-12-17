// Package impact decides what kind of release the changes between two commits
// of a provider need.
package impact

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"

	"github.com/jonasz-lasut/provider-factory/internal/crd"
	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
)

// Level is the smallest release that the changes need.
type Level string

// Levels, from the smallest to the largest.
const (
	None  Level = "none"
	Patch Level = "patch"
	Minor Level = "minor"
)

// Impact is the result of an assessment.
type Impact struct {
	Level             Level        `json:"level"`
	Reasons           []string     `json:"reasons,omitempty"`
	TerraformProvider *Bump        `json:"terraformProvider,omitempty"`
	CRDs              []crd.Change `json:"crds,omitempty"`
}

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
		".github/", "build/", "cluster/local/", "cluster/test/", "docs/", "examples/",
		"examples-generated/", "extensions/", "scripts/",
	}
	unpublishedFiles = []string{
		".gitignore", ".gitmodules", ".golangci.yml", "CODEOWNERS", "LICENSE", "Makefile", "build",
		"config/generated.lst", "config/provider-metadata.yaml", "config/schema.json",
	}
)

// Modules whose minor updates change generated code or the runtime.
var runtimeModules = []string{"github.com/crossplane/upjet/", "github.com/crossplane/crossplane-runtime/"}

func published(file string) bool {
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
	result := Impact{Level: None}
	files, err := repo.Changed(ctx, base, head)
	if err != nil {
		return result, err
	}

	var other int
	for _, f := range files {
		switch {
		case strings.HasPrefix(f.Path, crdDirectory):
			changes, err := compareCRD(ctx, repo, f.Path, base, head)
			if err != nil {
				return result, err
			}
			result.CRDs = append(result.CRDs, changes...)
			other++
		case published(f.Path):
			other++
		}
	}
	if other > 0 {
		result.raise(Patch, fmt.Sprintf("files of the package changed: %d", other))
	}
	if len(result.CRDs) > 0 {
		result.raise(Minor, fmt.Sprintf("CRD changes: %d, breaking: %d", len(result.CRDs), len(result.Breaking())))
	}

	from, to, err := both(ctx, repo, "Makefile", base, head)
	if err != nil {
		return result, err
	}
	before, after := Variable(from, p.TerraformProvider.VersionVariable), Variable(to, p.TerraformProvider.VersionVariable)
	if before != after {
		result.TerraformProvider = &Bump{From: before, To: after}
		result.raise(Minor, fmt.Sprintf("Terraform provider %s -> %s", before, after))
	}

	if from, to, err = both(ctx, repo, "go.mod", base, head); err != nil {
		return result, err
	}
	updates, err := runtimeUpdates(from, to)
	if err != nil {
		return result, err
	}
	for _, u := range updates {
		result.raise(Minor, u)
	}
	return result, nil
}

func (i *Impact) raise(to Level, reason string) {
	order := []Level{None, Patch, Minor}
	if slices.Index(order, to) > slices.Index(order, i.Level) {
		i.Level = to
	}
	i.Reasons = append(i.Reasons, reason)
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

func runtimeUpdates(before, after string) ([]string, error) {
	if before == "" || after == "" {
		return nil, nil
	}
	o, err := runtimeVersions(before)
	if err != nil {
		return nil, err
	}
	n, err := runtimeVersions(after)
	if err != nil {
		return nil, err
	}
	var updates []string
	for _, module := range runtimeModules {
		if semver.MajorMinor(o[module]) != semver.MajorMinor(n[module]) {
			updates = append(updates, fmt.Sprintf("%s %s -> %s", strings.Trim(module, "/"), o[module], n[module]))
		}
	}
	return updates, nil
}

func runtimeVersions(gomod string) (map[string]string, error) {
	f, err := modfile.ParseLax("go.mod", []byte(gomod), nil)
	if err != nil {
		return nil, fmt.Errorf("cannot parse go.mod: %w", err)
	}
	versions := map[string]string{}
	for _, r := range f.Require {
		for _, module := range runtimeModules {
			if strings.HasPrefix(r.Mod.Path+"/", module) {
				versions[module] = r.Mod.Version
			}
		}
	}
	return versions, nil
}
