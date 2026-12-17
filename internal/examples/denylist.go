// Package examples picks the example manifests that test a change end to end.
package examples

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"sigs.k8s.io/yaml"
)

// DenylistPath is where a provider repository keeps its denylist.
const DenylistPath = ".factory/test-examples-denylist.yaml"

// Denylist names the examples that the factory never starts, such as those that
// create costly resources.
type Denylist struct {
	Examples []Denied `json:"examples"`
}

// Denied is one entry. The path is a glob, where * doesn't match a slash. A path
// that ends with a slash covers everything below that directory.
type Denied struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// ParseDenylist reads a denylist. An empty one allows everything.
func ParseDenylist(raw string) (Denylist, error) {
	var d Denylist
	if err := yaml.UnmarshalStrict([]byte(raw), &d); err != nil {
		return d, fmt.Errorf("cannot parse %s: %w", DenylistPath, err)
	}
	var errs []error
	for _, e := range d.Examples {
		if e.Path == "" || e.Reason == "" {
			errs = append(errs, fmt.Errorf("%s: entry %q needs a path and a reason", DenylistPath, e.Path))
		}
		if _, err := path.Match(e.Path, ""); err != nil {
			errs = append(errs, fmt.Errorf("%s: %q: %w", DenylistPath, e.Path, err))
		}
	}
	return d, errors.Join(errs...)
}

// Reason says why an example is denied. It reports false for an allowed one.
func (d Denylist) Reason(file string) (string, bool) {
	for _, e := range d.Examples {
		if e.matches(file) {
			return e.Reason, true
		}
	}
	return "", false
}

func (e Denied) matches(file string) bool {
	pattern, directory := strings.CutSuffix(e.Path, "/")
	if directory {
		segments := strings.Split(file, "/")
		depth := strings.Count(pattern, "/") + 1
		if len(segments) <= depth {
			return false
		}
		file = strings.Join(segments[:depth], "/")
	}
	ok, err := path.Match(pattern, file)
	return ok && err == nil
}
