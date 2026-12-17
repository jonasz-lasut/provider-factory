package examples

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/jonasz-lasut/provider-factory/internal/git/gittest"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
)

const (
	widget = "apiVersion: shop.example.org/v1alpha1\nkind: Widget\nmetadata:\n  name: widget\nspec:\n  forProvider: {name: one}\n"
	// A gadget that needs a widget of its own.
	gadget = "apiVersion: shop.example.org/v1alpha1\nkind: Gadget\nmetadata:\n  name: gadget\nspec:\n  forProvider: {}\n---\n" + widget
	random = "apiVersion: shop.example.org/v1alpha1\nkind: Gizmo\nmetadata:\n  name: gizmo-${Rand.RFC1123Subdomain}\nspec:\n  forProvider: {name: \"${Rand.RFC1123Subdomain}\"}\n"
	manual = "apiVersion: shop.example.org/v1alpha1\nkind: Tunnel\nmetadata:\n  name: tunnel\nspec:\n  forProvider: {}\n---\n" +
		"apiVersion: v1\nkind: Secret\nmetadata:\n  name: cert\n  annotations:\n    upjet.upbound.io/manual-intervention: \"Needs a\n      certificate.\"\n"
)

func crd(kind, fields string) string {
	return "spec:\n  group: shop.example.org\n  names: {kind: " + kind + "}\n  versions:\n  - name: v1alpha1\n    served: true\n" +
		"    schema: {openAPIV3Schema: {properties: {spec: {type: object, properties: {" + fields + "}}}}}\n"
}

func terraformed(kind, body string) string {
	return "func (mg *" + kind + ") GetTerraformResourceType() string {\n\treturn \"x\"\n}\n// " + body + "\n"
}

func TestSelect(t *testing.T) {
	base := map[string]string{
		"examples/cluster/shop/widget.yaml": widget, "examples/cluster/shop/widget-large.yaml": widget,
		"examples/cluster/shop/gadget.yaml": gadget, "examples/cluster/shop/gizmo.yaml": random,
		"examples/cluster/shop/tunnel.yaml": manual, "examples/namespaced/shop/widget.yaml": widget,
		"package/crds/widget.yaml": crd("Widget", "size: {type: string}"), "package/crds/gadget.yaml": crd("Gadget", "size: {type: string}"),
		"package/crds/orphan.yaml": crd("Orphan", "size: {type: string}"), "package/crds/tunnel.yaml": crd("Tunnel", "size: {type: string}"),
		"apis/cluster/shop/v1alpha1/zz_gizmo_terraformed.go": terraformed("Gizmo", "a"), "README.md": "a",
	}
	const denyLarge = "examples:\n- path: examples/cluster/shop/widget-large.yaml\n  reason: It's expensive.\n"
	type args struct {
		denylist string
		change   map[string]string
		extra    []string
	}
	cases := map[string]struct {
		reason string
		args   args
		want   Selection
	}{
		"NothingToTest": {args: args{change: map[string]string{"README.md": "b"}}},
		"EveryExampleOfTheKind": {
			reason: "Both define the same object, so they can't run together.",
			args:   args{change: map[string]string{"package/crds/widget.yaml": crd("Widget", "size: {type: integer}")}},
			want:   Selection{Runs: [][]string{{"examples/cluster/shop/widget-large.yaml"}, {"examples/cluster/shop/widget.yaml"}}},
		},
		"SharedDependency": {
			reason: "The gadget's widget collides with the widget's own example.",
			args: args{denylist: denyLarge, change: map[string]string{
				"package/crds/widget.yaml": crd("Widget", "color: {type: string}"), "package/crds/gadget.yaml": crd("Gadget", "color: {type: string}"),
				"apis/cluster/shop/v1alpha1/zz_gizmo_terraformed.go": terraformed("Gizmo", "b"),
			}},
			want: Selection{Runs: [][]string{
				{"examples/cluster/shop/gadget.yaml", "examples/cluster/shop/gizmo.yaml"}, {"examples/cluster/shop/widget.yaml"},
			}},
		},
		"ReconcilerSettings": {
			reason: "Late initialization changes the generated code, but no CRD.",
			args:   args{change: map[string]string{"apis/cluster/shop/v1alpha1/zz_gizmo_terraformed.go": terraformed("Gizmo", "b")}},
			want:   Selection{Runs: [][]string{{"examples/cluster/shop/gizmo.yaml"}}},
		},
		"ChangedExample": {
			args: args{change: map[string]string{"examples/cluster/shop/gizmo.yaml": random + "# new\n"}},
			want: Selection{Runs: [][]string{{"examples/cluster/shop/gizmo.yaml"}}},
		},
		"NamedResource": {
			args: args{change: map[string]string{"README.md": "b"}, extra: []string{"Gizmo.shop"}},
			want: Selection{Runs: [][]string{{"examples/cluster/shop/gizmo.yaml"}}},
		},
		"ManualIntervention": {
			reason: "The annotation counts on any object of the file.",
			args:   args{change: map[string]string{"package/crds/tunnel.yaml": crd("Tunnel", "size: {type: integer}")}},
			want: Selection{Untested: []Untested{{
				Resource: "Tunnel.shop", Example: "examples/cluster/shop/tunnel.yaml", Reason: "manual intervention: Needs a certificate.",
			}}},
		},
		"NoExample": {
			args: args{change: map[string]string{"package/crds/orphan.yaml": crd("Orphan", "size: {type: integer}")}},
			want: Selection{Untested: []Untested{{Resource: "Orphan.shop", Reason: "there's no example for it"}}},
		},
		"RemovedKind": {args: args{change: map[string]string{"package/crds/orphan.yaml": ""}}},
		"DeniedDirectory": {
			args: args{
				denylist: "examples:\n- path: examples/*/shop/\n  reason: It's expensive.\n",
				change:   map[string]string{"apis/cluster/shop/v1alpha1/zz_gizmo_terraformed.go": terraformed("Gizmo", "b")},
			},
			want: Selection{Untested: []Untested{{Resource: "Gizmo.shop", Example: "examples/cluster/shop/gizmo.yaml", Reason: "denylist: It's expensive."}}},
		},
		"DeniedExampleChanged": {
			reason: "Another example covers the kind, but nothing tests the changed file.",
			args:   args{denylist: denyLarge, change: map[string]string{"examples/cluster/shop/widget-large.yaml": widget + "# new\n"}},
			want: Selection{
				Runs:     [][]string{{"examples/cluster/shop/widget.yaml"}},
				Untested: []Untested{{Resource: "Widget.shop", Example: "examples/cluster/shop/widget-large.yaml", Reason: "denylist: It's expensive."}},
			},
		},
		"ChangeLiftsItsOwnBan": {
			reason: "The denylist of the main branch counts.",
			args: args{denylist: denyLarge, change: map[string]string{
				DenylistPath: "examples: []\n", "package/crds/widget.yaml": crd("Widget", "size: {type: integer}"),
			}},
			want: Selection{Runs: [][]string{{"examples/cluster/shop/widget.yaml"}}},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := gittest.New(t)
			before := r.Commit(base)
			if tc.args.denylist != "" {
				before = r.Commit(map[string]string{DenylistPath: tc.args.denylist})
			}
			r.Git("checkout", "--quiet", "-b", "change")
			after := r.Commit(tc.args.change)
			got, err := Select(t.Context(), r.Repo, profile.Profile{Branch: "main"}, before, after, tc.args.extra)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.want, got, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s", tc.reason, diff)
			}
		})
	}
}

func TestComments(t *testing.T) {
	got := Selection{Runs: [][]string{{"a.yaml", "b.yaml"}, {"c.yaml"}}}.Comments()
	want := []string{`/test-examples="a.yaml,b.yaml"`, `/test-examples="c.yaml"`}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("-want, +got:\n%s", diff)
	}
}

func TestParseDenylist(t *testing.T) {
	cases := map[string]struct {
		args string
		want bool
	}{
		"NoFile":       {want: true},
		"Entry":        {args: "examples: [{path: examples/cluster/kafka/, reason: It's expensive.}]", want: true},
		"NoReason":     {args: "examples: [{path: examples/cluster/kafka/}]"},
		"UnknownField": {args: "example: []"},
		"BadGlob":      {args: "examples: [{path: 'examples/[', reason: x}]"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseDenylist(tc.args)
			if diff := cmp.Diff(tc.want, err == nil); diff != "" {
				t.Errorf("-want, +got:\n%s\nerror: %v", diff, err)
			}
		})
	}
}
