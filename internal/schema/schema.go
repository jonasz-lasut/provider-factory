// Package schema compares two versions of a Terraform provider schema.
package schema

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Change is one difference. The path starts with the name of the resource.
type Change struct {
	Path    string `json:"path"`
	Summary string `json:"summary"`
}

// Diff is the difference between two schemas.
type Diff struct {
	// Changes are the differences of generated resources.
	Changes []Change `json:"changes,omitempty"`
	// New and Removed are resources. They're listed whether the provider
	// generates them or not.
	New     []string `json:"new,omitempty"`
	Removed []string `json:"removed,omitempty"`
	// Provider are the differences of the provider configuration.
	Provider []Change `json:"provider,omitempty"`
}

type document struct {
	Providers map[string]struct {
		Provider  resource            `json:"provider"`
		Resources map[string]resource `json:"resource_schemas"`
	} `json:"provider_schemas"`
}

type resource struct {
	Version int   `json:"version"`
	Block   block `json:"block"`
}

type block struct {
	Attributes map[string]attribute `json:"attributes"`
	Blocks     map[string]struct {
		Mode  string `json:"nesting_mode"`
		Min   int    `json:"min_items"`
		Max   int    `json:"max_items"`
		Block block  `json:"block"`
	} `json:"block_types"`
	Deprecated bool `json:"deprecated"`
}

type attribute struct {
	Type       json.RawMessage `json:"type"`
	Nested     *nested         `json:"nested_type"`
	Required   bool            `json:"required"`
	Optional   bool            `json:"optional"`
	Computed   bool            `json:"computed"`
	Sensitive  bool            `json:"sensitive"`
	WriteOnly  bool            `json:"write_only"`
	Deprecated bool            `json:"deprecated"`
}

type nested struct {
	Attributes map[string]attribute `json:"attributes"`
	Mode       string               `json:"nesting_mode"`
}

// field is what's compared at a path.
type field struct{ kind, use, flags string }

// Compare lists the differences between two files that "terraform providers
// schema -json" wrote. Only the named resources are compared field by field.
func Compare(before, after []byte, generated []string) (Diff, error) {
	old, err := parse(before)
	if err != nil {
		return Diff{}, fmt.Errorf("cannot parse the old schema: %w", err)
	}
	current, err := parse(after)
	if err != nil {
		return Diff{}, fmt.Errorf("cannot parse the new schema: %w", err)
	}
	d := Diff{Provider: compare(old.provider.fields("provider"), current.provider.fields("provider"))}
	for _, name := range slices.Sorted(maps.Keys(current.resources)) {
		if _, ok := old.resources[name]; !ok {
			d.New = append(d.New, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(old.resources)) {
		next, ok := current.resources[name]
		switch {
		case !ok:
			d.Removed = append(d.Removed, name)
		case slices.Contains(generated, name):
			d.Changes = append(d.Changes, compare(old.resources[name].fields(name), next.fields(name))...)
		}
	}
	return d, nil
}

// SingletonLists lists the blocks of each resource that hold at most one
// element. Terraform doesn't export that for terraform-plugin-framework, where
// it's a validator in the source.
func SingletonLists(raw []byte) (map[string][]string, error) {
	p, err := parse(raw)
	if err != nil {
		return nil, err
	}
	found := map[string][]string{}
	for name, r := range p.resources {
		var visit func(path string, b block)
		visit = func(path string, b block) {
			for child, c := range b.Blocks {
				if c.Max == 1 && (c.Mode == "list" || c.Mode == "set") {
					found[name] = append(found[name], path+child)
				}
				visit(path+child+".", c.Block)
			}
		}
		visit("", r.Block)
		slices.Sort(found[name])
	}
	return found, nil
}

type parsed struct {
	provider  resource
	resources map[string]resource
}

func parse(raw []byte) (parsed, error) {
	var doc document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return parsed{}, err
	}
	if len(doc.Providers) != 1 {
		return parsed{}, fmt.Errorf("it has %d providers, want one", len(doc.Providers))
	}
	for _, p := range doc.Providers {
		return parsed{provider: p.Provider, resources: p.Resources}, nil
	}
	return parsed{}, nil
}

func (r resource) fields(name string) map[string]field {
	all := map[string]field{name: {kind: fmt.Sprintf("schema version %d", r.Version), flags: flags(false, false, r.Block.Deprecated)}}
	r.Block.walk(name, all)
	return all
}

func (b block) walk(path string, all map[string]field) {
	attributes(path, b.Attributes, all)
	for name, child := range b.Blocks {
		f := field{kind: fmt.Sprintf("%s block (min %d, max %d)", child.Mode, child.Min, child.Max)}
		all[path+"."+name] = f
		child.Block.walk(path+"."+name, all)
	}
}

func attributes(path string, children map[string]attribute, all map[string]field) {
	for name, a := range children {
		f := field{kind: strings.ReplaceAll(string(a.Type), `"`, ""), use: a.use(), flags: flags(a.Sensitive, a.WriteOnly, a.Deprecated)}
		if a.Nested != nil {
			f.kind = a.Nested.Mode + " object"
			attributes(path+"."+name, a.Nested.Attributes, all)
		}
		all[path+"."+name] = f
	}
}

func (a attribute) use() string {
	switch {
	case a.Required:
		return "required"
	case a.Optional && a.Computed:
		return "optional, computed"
	case a.Optional:
		return "optional"
	default:
		return "computed only"
	}
}

func flags(sensitive, writeOnly, deprecated bool) string {
	var set []string
	for name, on := range map[string]bool{"sensitive": sensitive, "write-only": writeOnly, "deprecated": deprecated} {
		if on {
			set = append(set, name)
		}
	}
	slices.Sort(set)
	return cmp.Or(strings.Join(set, ", "), "no flags")
}

func (f field) String() string {
	parts := []string{f.kind}
	if f.use != "" {
		parts = append(parts, f.use)
	}
	if f.flags != "no flags" {
		parts = append(parts, f.flags)
	}
	return strings.Join(parts, ", ")
}

func compare(before, after map[string]field) []Change {
	var changes []Change
	for path, old := range before {
		next, ok := after[path]
		if !ok {
			if !gone(path, after, before) {
				changes = append(changes, Change{path, "removed, was " + old.String()})
			}
			continue
		}
		var parts []string
		for _, c := range [][2]string{{old.kind, next.kind}, {old.use, next.use}, {old.flags, next.flags}} {
			if c[0] != c[1] {
				parts = append(parts, c[0]+" -> "+c[1])
			}
		}
		if len(parts) > 0 {
			changes = append(changes, Change{path, strings.Join(parts, "; ")})
		}
	}
	for path, next := range after {
		if _, ok := before[path]; !ok && !gone(path, before, after) {
			changes = append(changes, Change{path, "added, " + next.String()})
		}
	}
	slices.SortFunc(changes, func(a, b Change) int { return cmp.Compare(a.Path, b.Path) })
	return changes
}

// gone reports whether the parent of a path is missing as well, so that a
// removed or added object is listed once and not with all its fields.
func gone(path string, missing, has map[string]field) bool {
	parent := path[:max(strings.LastIndex(path, "."), 0)]
	_, inHas := has[parent]
	_, inMissing := missing[parent]
	return inHas && !inMissing
}
