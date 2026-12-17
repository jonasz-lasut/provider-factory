package nightly

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
)

// Scope is what the release notes cover: everything since the last minor
// release. Each nightly repeats the notes of the earlier ones, so one page tells
// the users of a stable version what changed.
type Scope struct {
	Since        string        `json:"since,omitempty"`
	Impact       impact.Impact `json:"impact"`
	Resources    []Resource    `json:"resources,omitempty"`
	Dependencies []Dependency  `json:"dependencies,omitempty"`
}

// Resource is a new managed resource and the commit that added it.
type Resource struct {
	Group     string `json:"group"`
	Kind      string `json:"kind"`
	Terraform string `json:"terraform"`
	Commit    string `json:"commit"`
}

// Dependency is a version change that users care about.
type Dependency struct {
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`
	URL  string `json:"url,omitempty"`
}

func newScope(ctx context.Context, repo *git.Repo, p profile.Profile, since, base, head string) (Scope, error) {
	s := Scope{Since: since}
	var err error
	if s.Impact, err = impact.Assess(ctx, repo, p, base, head); err != nil {
		return s, err
	}
	if s.Resources, err = newResources(ctx, repo, base, head); err != nil {
		return s, err
	}
	s.Dependencies, err = dependencies(ctx, repo, p, s.Impact.TerraformProvider, base, head)
	return s, err
}

var terraformType = regexp.MustCompile(`func \(\w+ \*(\w+)\) GetTerraformResourceType\(\) string \{\s*return "([^"]+)"`)

// newResources finds the kinds that upjet generated for the first time. The
// path of a generated file is apis/<scope>/<group>/<version>/<file>, and a
// provider with one scope has no scope directory.
func newResources(ctx context.Context, repo *git.Repo, base, head string) ([]Resource, error) {
	files, err := repo.Changed(ctx, base, head)
	if err != nil {
		return nil, err
	}
	var resources []Resource
	seen := map[string]bool{}
	for _, f := range files {
		if f.Status != "A" || !strings.HasSuffix(f.Path, "_terraformed.go") {
			continue
		}
		source, err := repo.Show(ctx, head, f.Path)
		if err != nil {
			return nil, err
		}
		m := terraformType.FindStringSubmatch(source)
		if m == nil {
			continue
		}
		r := Resource{Group: path.Base(path.Dir(path.Dir(f.Path))), Kind: m[1], Terraform: m[2]}
		if key := r.Group + "/" + r.Kind; seen[key] {
			continue
		} else {
			seen[key] = true
		}
		if r.Commit, err = repo.Added(ctx, base, head, f.Path); err != nil {
			return nil, err
		}
		resources = append(resources, r)
	}
	return resources, nil
}

var modules = []struct{ name, prefix string }{
	{"Upjet", "github.com/crossplane/upjet/"},
	{"crossplane-runtime", "github.com/crossplane/crossplane-runtime/"},
	{"crossplane/crossplane APIs", "github.com/crossplane/crossplane/apis/"},
}

func dependencies(ctx context.Context, repo *git.Repo, p profile.Profile, bump *impact.Bump, base, head string) ([]Dependency, error) {
	var changed []Dependency
	if bump != nil {
		to := "v" + strings.TrimPrefix(bump.To, "v")
		changed = append(changed, Dependency{
			Name: p.TerraformProvider.Name, From: "v" + strings.TrimPrefix(bump.From, "v"), To: to,
			URL: fmt.Sprintf("https://github.com/%s/releases/tag/%s", p.TerraformProvider.Repository, to),
		})
	}
	before, err := moduleVersions(ctx, repo, base)
	if err != nil {
		return nil, err
	}
	after, err := moduleVersions(ctx, repo, head)
	if err != nil {
		return nil, err
	}
	for _, name := range append([]string{modules[0].name, modules[1].name, modules[2].name}, "Go") {
		if before[name] != after[name] && before[name] != "" && after[name] != "" {
			changed = append(changed, Dependency{Name: name, From: before[name], To: after[name]})
		}
	}
	return changed, nil
}

func moduleVersions(ctx context.Context, repo *git.Repo, commit string) (map[string]string, error) {
	gomod, err := repo.Show(ctx, commit, "go.mod")
	if err != nil || gomod == "" {
		return nil, err
	}
	f, err := modfile.ParseLax("go.mod", []byte(gomod), nil)
	if err != nil {
		return nil, fmt.Errorf("cannot parse go.mod: %w", err)
	}
	versions := map[string]string{}
	if f.Go != nil {
		versions["Go"] = f.Go.Version
	}
	for _, r := range f.Require {
		for _, m := range modules {
			if strings.HasPrefix(r.Mod.Path+"/", m.prefix) {
				versions[m.name] = r.Mod.Version
			}
		}
	}
	return versions, nil
}
