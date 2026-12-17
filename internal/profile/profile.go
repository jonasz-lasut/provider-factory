// Package profile reads the description of a provider repository.
package profile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sigs.k8s.io/yaml"
)

// Profile describes one provider repository that the factory works on.
type Profile struct {
	Repository        string            `json:"repository"`
	Branch            string            `json:"branch"`
	Package           string            `json:"package"`
	CIWorkflow        string            `json:"ciWorkflow"`
	PublishWorkflow   string            `json:"publishWorkflow"`
	TerraformProvider TerraformProvider `json:"terraformProvider"`
}

// TerraformProvider says where the upstream provider lives and how the
// repository pins it. CommitVariable is empty if only the version is pinned.
type TerraformProvider struct {
	Name            string `json:"name"`
	Repository      string `json:"repository"`
	Module          string `json:"module"`
	VersionVariable string `json:"versionVariable"`
	CommitVariable  string `json:"commitVariable,omitempty"`
}

// Load reads <dir>/<name>/profile.yaml.
func Load(dir, name string) (Profile, error) {
	path := filepath.Join(dir, name, "profile.yaml")
	raw, err := os.ReadFile(path) //nolint:gosec // the path is the argument of a local command
	if err != nil {
		return Profile{}, fmt.Errorf("cannot read profile: %w", err)
	}
	var p Profile
	if err := yaml.UnmarshalStrict(raw, &p); err != nil {
		return Profile{}, fmt.Errorf("cannot parse %s: %w", path, err)
	}
	if err := p.validate(); err != nil {
		return Profile{}, fmt.Errorf("invalid profile %s: %w", path, err)
	}
	return p, nil
}

func (p Profile) validate() error {
	var errs []error
	for field, value := range map[string]string{
		"branch":                            p.Branch,
		"package":                           p.Package,
		"ciWorkflow":                        p.CIWorkflow,
		"publishWorkflow":                   p.PublishWorkflow,
		"terraformProvider.name":            p.TerraformProvider.Name,
		"terraformProvider.repository":      p.TerraformProvider.Repository,
		"terraformProvider.module":          p.TerraformProvider.Module,
		"terraformProvider.versionVariable": p.TerraformProvider.VersionVariable,
	} {
		if value == "" {
			errs = append(errs, fmt.Errorf("%s is empty", field))
		}
	}
	if strings.Count(p.Repository, "/") != 1 {
		errs = append(errs, fmt.Errorf("repository %q is not owner/name", p.Repository))
	}
	return errors.Join(errs...)
}

// Owner is the account of the repository.
func (p Profile) Owner() string { owner, _, _ := strings.Cut(p.Repository, "/"); return owner }

// Name is the name of the repository.
func (p Profile) Name() string { _, name, _ := strings.Cut(p.Repository, "/"); return name }

// URL is the address of the repository, for a browser and for a clone.
func (p Profile) URL() string { return "https://github.com/" + p.Repository }
