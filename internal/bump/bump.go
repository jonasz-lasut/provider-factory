// Package bump picks the next version of a Terraform provider.
package bump

import (
	"fmt"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

// Target is the version to update to. To is empty if there's nothing newer.
type Target struct {
	From string `json:"from"`
	To   string `json:"to,omitempty"`
	// Commit is the commit of the upstream tag.
	Commit string `json:"commit,omitempty"`
	// Releases are the tags after From, up to and including To.
	Releases []string `json:"releases,omitempty"`
	// Major is set if To starts a new major version.
	Major bool `json:"major"`
}

// BranchPrefix is what the branches of all bumps start with.
const BranchPrefix = "factory/terraform-provider-"

// Branch is the name of the branch for a bump.
func (t Target) Branch() string { return BranchPrefix + t.To }

// Next returns the latest release of the current major version. If there's none
// after the current version, it returns the first release of the next one.
func Next(current string, tags []string) (Target, error) {
	from := "v" + strings.TrimPrefix(current, "v")
	if !semver.IsValid(from) {
		return Target{}, fmt.Errorf("current version %q isn't a semantic version", current)
	}
	var newer []string
	for _, tag := range tags {
		if semver.IsValid(tag) && semver.Prerelease(tag) == "" && semver.Compare(tag, from) > 0 {
			newer = append(newer, tag)
		}
	}
	semver.Sort(newer)

	t := Target{From: strings.TrimPrefix(from, "v")}
	if len(newer) == 0 {
		return t, nil
	}
	end := slices.IndexFunc(newer, func(tag string) bool { return semver.Major(tag) != semver.Major(from) })
	switch end {
	case -1:
		t.Releases = newer
	case 0:
		t.Releases, t.Major = newer[:1], true
	default:
		t.Releases = newer[:end]
	}
	t.To = strings.TrimPrefix(t.Releases[len(t.Releases)-1], "v")
	return t, nil
}
