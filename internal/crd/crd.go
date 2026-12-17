// Package crd compares two versions of a CustomResourceDefinition and tells
// which differences break users.
package crd

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"sigs.k8s.io/yaml"
)

// Upjet doesn't list Terraform's required arguments in the OpenAPI schema. It
// writes a validation rule with this message instead.
var requiredRule = regexp.MustCompile(`^(spec\.forProvider\.\S+) is a required parameter$`)

// Change is one difference between two versions of a kind.
type Change struct {
	Group    string `json:"group"`
	Kind     string `json:"kind"`
	Version  string `json:"version,omitempty"`
	Path     string `json:"path,omitempty"`
	Summary  string `json:"summary"`
	Breaking bool   `json:"breaking"`
}

type definition struct {
	Spec struct {
		Group string `json:"group"`
		Names struct {
			Kind string `json:"kind"`
		} `json:"names"`
		Versions []struct {
			Name   string `json:"name"`
			Served bool   `json:"served"`
			Schema struct {
				Root *schema `json:"openAPIV3Schema"`
			} `json:"schema"`
		} `json:"versions"`
	} `json:"spec"`
}

type schema struct {
	Type                 string             `json:"type"`
	Enum                 []any              `json:"enum"`
	Pattern              string             `json:"pattern"`
	Required             []string           `json:"required"`
	Properties           map[string]*schema `json:"properties"`
	Items                *schema            `json:"items"`
	AdditionalProperties any                `json:"additionalProperties"`
	Validations          []struct {
		Message string `json:"message"`
	} `json:"x-kubernetes-validations"`
}

type field struct {
	kind     string
	enum     []string
	pattern  string
	required bool
}

// Compare returns the differences between two manifests of a kind. An empty
// manifest means that the kind doesn't exist on that side. Differences in
// descriptions aren't reported.
func Compare(before, after string) ([]Change, error) {
	if before == "" || after == "" {
		d, err := parse(before + after)
		if err != nil {
			return nil, err
		}
		c := Change{Group: d.Spec.Group, Kind: d.Spec.Names.Kind, Summary: "new kind"}
		if after == "" {
			c.Summary, c.Breaking = "kind removed", true
		}
		return []Change{c}, nil
	}
	o, err := parse(before)
	if err != nil {
		return nil, err
	}
	n, err := parse(after)
	if err != nil {
		return nil, err
	}

	var changes []Change
	report := func(version, path, summary string, breaking bool) {
		changes = append(changes, Change{Group: n.Spec.Group, Kind: n.Spec.Names.Kind, Version: version, Path: path, Summary: summary, Breaking: breaking})
	}
	newVersions, oldVersions := n.served(), o.served()
	for _, version := range slices.Sorted(maps.Keys(oldVersions)) {
		fields, ok := newVersions[version]
		if !ok {
			report(version, "", "version no longer served", true)
			continue
		}
		compareFields(oldVersions[version], fields, func(path, summary string, breaking bool) {
			report(version, path, summary, breaking)
		})
	}
	for _, version := range slices.Sorted(maps.Keys(newVersions)) {
		if _, ok := oldVersions[version]; !ok {
			report(version, "", "new version", false)
		}
	}
	return changes, nil
}

func parse(manifest string) (definition, error) {
	var d definition
	if err := yaml.Unmarshal([]byte(manifest), &d); err != nil {
		return d, fmt.Errorf("cannot parse CRD: %w", err)
	}
	if d.Spec.Names.Kind == "" {
		return d, fmt.Errorf("not a CRD: no spec.names.kind")
	}
	return d, nil
}

func (d definition) served() map[string]map[string]field {
	versions := map[string]map[string]field{}
	for _, v := range d.Spec.Versions {
		if !v.Served {
			continue
		}
		fields := map[string]field{}
		root := cmp.Or(v.Schema.Root, &schema{})
		for _, top := range []string{"spec", "status"} {
			if s := root.Properties[top]; s != nil {
				s.flatten(top, slices.Contains(root.Required, top), fields)
				s.requireByRule(fields)
			}
		}
		versions[v.Name] = fields
	}
	return versions
}

func (s *schema) flatten(path string, required bool, out map[string]field) {
	f := field{kind: s.Type, pattern: s.Pattern, required: required}
	for _, e := range s.Enum {
		f.enum = append(f.enum, fmt.Sprint(e))
	}
	out[path] = f
	for name, p := range s.Properties {
		p.flatten(path+"."+name, slices.Contains(s.Required, name), out)
	}
	if s.Items != nil {
		s.Items.flatten(path+"[]", false, out)
	}
	if values, ok := s.AdditionalProperties.(map[string]any); ok {
		raw, err := yaml.Marshal(values)
		if err != nil {
			return
		}
		var v schema
		if yaml.Unmarshal(raw, &v) == nil {
			v.flatten(path+"{}", false, out)
		}
	}
}

func (s *schema) requireByRule(out map[string]field) {
	for _, rule := range s.Validations {
		if m := requiredRule.FindStringSubmatch(rule.Message); m != nil {
			if f, ok := out[m[1]]; ok {
				f.required = true
				out[m[1]] = f
			}
		}
	}
}

func compareFields(before, after map[string]field, report func(path, summary string, breaking bool)) {
	var retyped []string
	for _, path := range slices.Sorted(maps.Keys(before)) {
		o := before[path]
		n, ok := after[path]
		if !ok {
			continue
		}
		if o.kind != n.kind {
			report(path, fmt.Sprintf("type changed from %s to %s", cmp.Or(o.kind, "any"), cmp.Or(n.kind, "any")), true)
			retyped = append(retyped, path)
		}
		if !o.required && n.required {
			report(path, "now required", true)
		}
		if o.required && !n.required {
			report(path, "now optional", false)
		}
		if gone := missing(o.enum, n.enum); len(n.enum) > 0 && (len(o.enum) == 0 || len(gone) > 0) {
			report(path, "accepts fewer values", true)
		} else if len(o.enum) > 0 && (len(n.enum) == 0 || len(missing(n.enum, o.enum)) > 0) {
			report(path, "accepts more values", false)
		}
		if o.pattern != n.pattern {
			report(path, "pattern changed", n.pattern != "")
		}
	}
	// The type change already covers the fields below it.
	covered := func(path string) bool {
		return slices.ContainsFunc(retyped, func(p string) bool { return below(path, p) })
	}
	for _, path := range slices.DeleteFunc(topmost(before, after), covered) {
		report(path, "removed", true)
	}
	for _, path := range slices.DeleteFunc(topmost(after, before), covered) {
		if after[path].required && parentExisted(path, before) {
			report(path, "new required field", true)
			continue
		}
		report(path, "added", false)
	}
}

// topmost returns the paths of a that b doesn't have, without the paths below
// another one of them.
func topmost(a, b map[string]field) []string {
	var paths []string
	for _, path := range slices.Sorted(maps.Keys(a)) {
		if _, ok := b[path]; !ok && !slices.ContainsFunc(paths, func(p string) bool { return below(path, p) }) {
			paths = append(paths, path)
		}
	}
	return paths
}

func below(path, parent string) bool {
	rest, ok := strings.CutPrefix(path, parent)
	return ok && rest != "" && strings.ContainsRune(".[{", rune(rest[0]))
}

func parentExisted(path string, before map[string]field) bool {
	i := strings.LastIndex(path, ".")
	if i < 0 {
		return false
	}
	_, ok := before[path[:i]]
	return ok
}

func missing(from, in []string) []string {
	var gone []string
	for _, v := range from {
		if !slices.Contains(in, v) {
			gone = append(gone, v)
		}
	}
	return gone
}
