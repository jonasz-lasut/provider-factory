package crd

import (
	"slices"
	"strings"
)

// ResourceChanges are the changes of one kind, named Kind.group.
type ResourceChanges struct {
	Resource string
	Changes  []FieldChange
}

// FieldChange is a change that can occur in the spec, in the status or in both.
type FieldChange struct {
	Field   string
	Summary string
	places  []string
}

// Where names the places of the change.
func (c FieldChange) Where() string { return strings.Join(c.places, ", ") }

var places = []struct{ prefix, name string }{
	{"spec.forProvider.", "spec"}, {"spec.initProvider.", "spec"}, {"status.atProvider.", "status"},
}

// Group collects changes by kind. Both scopes of a kind have the same fields,
// and a field is usually in the spec as well as in the status.
func Group(changes []Change) []ResourceChanges {
	var resources []ResourceChanges
	for _, c := range changes {
		short, _, _ := strings.Cut(c.Group, ".")
		name := c.Kind + "." + short
		i := slices.IndexFunc(resources, func(r ResourceChanges) bool { return r.Resource == name })
		if i < 0 {
			i = len(resources)
			resources = append(resources, ResourceChanges{Resource: name})
		}

		f, in := FieldChange{Field: c.Path, Summary: c.Summary}, ""
		if c.Path == "" && c.Version != "" {
			f.Field = c.Version
		}
		for _, p := range places {
			if rest, ok := strings.CutPrefix(c.Path, p.prefix); ok {
				f.Field, in = rest, p.name
			}
		}
		r := &resources[i]
		j := slices.IndexFunc(r.Changes, func(o FieldChange) bool { return o.Field == f.Field && o.Summary == f.Summary })
		if j < 0 {
			j = len(r.Changes)
			r.Changes = append(r.Changes, f)
		}
		if in != "" && !slices.Contains(r.Changes[j].places, in) {
			r.Changes[j].places = append(r.Changes[j].places, in)
		}
	}
	return resources
}
