package schema

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func doc(resources string) []byte {
	return []byte(`{"provider_schemas":{"registry/x":{"provider":{"block":{"attributes":{"key":{"type":"string","optional":true}}}},"resource_schemas":{` + resources + `}}}}`)
}

func widget(attributes string) string {
	return `"x_widget":{"version":0,"block":{"attributes":{` + attributes + `}}}`
}

func TestCompare(t *testing.T) {
	type want struct {
		Diff Diff
		Err  bool
	}
	changed := func(changes ...Change) want { return want{Diff: Diff{Changes: changes}} }
	type args struct{ before, after string }
	cases := map[string]struct {
		reason string
		args   args
		want   want
	}{
		"Same":        {args: args{before: widget(`"a":{"type":"string"}`), after: widget(`"a":{"type":"string"}`)}},
		"Description": {args: args{before: widget(`"a":{"type":"string"}`), after: widget(`"a":{"type":"string","description":"new"}`)}},
		"StringBecameObject": {
			reason: "The fields of the new object aren't listed on their own only if the object is new.",
			args: args{
				before: widget(`"a":{"type":"string","optional":true}`),
				after:  widget(`"a":{"nested_type":{"nesting_mode":"single","attributes":{"b":{"type":"bool","optional":true}}},"optional":true}`),
			},
			want: changed(Change{"x_widget.a", "string -> single object"}, Change{"x_widget.a.b", "added, bool, optional"}),
		},
		"AddedObject": {
			args: args{
				before: widget(""),
				after:  widget(`"a":{"nested_type":{"nesting_mode":"list","attributes":{"b":{"type":"bool","optional":true}}},"computed":true}`),
			},
			want: changed(Change{"x_widget.a", "added, list object, computed only"}),
		},
		"NestedFieldRemoved": {
			args: args{
				before: widget(`"a":{"nested_type":{"nesting_mode":"single","attributes":{"b":{"type":["list","string"],"computed":true}}},"optional":true}`),
				after:  widget(`"a":{"nested_type":{"nesting_mode":"single","attributes":{}},"optional":true}`),
			},
			want: changed(Change{"x_widget.a.b", "removed, was [list,string], computed only"}),
		},
		"UseAndFlags": {
			args: args{
				before: widget(`"a":{"type":"string","optional":true}`),
				after:  widget(`"a":{"type":"string","required":true,"sensitive":true,"deprecated":true}`),
			},
			want: changed(Change{"x_widget.a", "optional -> required; no flags -> deprecated, sensitive"}),
		},
		"SchemaVersion": {
			args: args{before: widget(""), after: `"x_widget":{"version":1,"block":{}}`},
			want: changed(Change{"x_widget", "schema version 0 -> schema version 1"}),
		},
		"Blocks": {
			args: args{
				before: `"x_widget":{"block":{"block_types":{"a":{"nesting_mode":"list","block":{"attributes":{"b":{"type":"string","optional":true}}}}}}}`,
				after:  `"x_widget":{"block":{"block_types":{"a":{"nesting_mode":"list","max_items":1,"block":{"attributes":{"b":{"type":"number","optional":true}}}}}}}`,
			},
			want: changed(Change{"x_widget.a", "list block (min 0, max 0) -> list block (min 0, max 1)"}, Change{"x_widget.a.b", "string -> number"}),
		},
		"Resources": {
			reason: "A resource that isn't generated is only compared by name.",
			args: args{
				before: widget("") + `,"x_old":{"block":{}},"x_other":{"block":{"attributes":{"a":{"type":"string"}}}}`,
				after:  widget("") + `,"x_new":{"block":{}},"x_other":{"block":{"attributes":{"a":{"type":"bool"}}}}`,
			},
			want: want{Diff: Diff{New: []string{"x_new"}, Removed: []string{"x_old"}}},
		},
		"Invalid": {args: args{before: widget(""), after: "}"}, want: want{Err: true}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d, err := Compare(doc(tc.args.before), doc(tc.args.after), []string{"x_widget", "x_old"})
			if diff := cmp.Diff(tc.want, want{Diff: d, Err: err != nil}); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s\nerror: %v", tc.reason, diff, err)
			}
		})
	}
}
