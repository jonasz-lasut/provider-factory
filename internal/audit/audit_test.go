package audit

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/git/gittest"
)

func crd(group, fields string) string {
	return "spec:\n  group: " + group + "\n  names: {kind: Widget}\n  versions:\n  - name: v1alpha1\n    storage: true\n" +
		"    schema: {openAPIV3Schema: {properties: {spec: {properties: {forProvider: {properties: {" + fields + "}}}}}}}\n"
}

// provider has the kind Widget with the given fields in both scopes.
func provider(fields string) map[string]string {
	const schema = `{"provider_schemas":{"x":{"resource_schemas":{"x_widget":{"block":{"block_types":{
		"disk_spec":{"nesting_mode":"list","max_items":1,"block":{"block_types":{"sub_net":{"nesting_mode":"set","max_items":1,"block":{}}}}},
		"rule":{"nesting_mode":"list","block":{}}}}}}}}}`
	files := map[string]string{"config/schema.json": schema}
	for scope, group := range map[string]string{"cluster": "shop.example.org", "namespaced": "shop.example.m.org"} {
		files["package/crds/"+group+".yaml"] = crd(group, fields)
		files["apis/"+scope+"/shop/v1alpha1/zz_widget_terraformed.go"] = "func (mg *Widget) GetTerraformResourceType() string {\n\treturn \"x_widget\"\n}\n"
		files["examples/"+scope+"/widget.yaml"] = "# A widget.\napiVersion: " + group + "/v1alpha1\nkind: Widget\n"
	}
	return files
}

func TestRun(t *testing.T) {
	const (
		reference = "looks like the ID of another object, but has no reference"
		plain     = "looks like a secret, but is stored in plain text"
		singleton = "holds at most one element in Terraform, but is a list"
	)
	with := func(files map[string]string, path, content string) map[string]string {
		files[path] = content
		return files
	}
	finding := func(field, problem string) Finding {
		return Finding{Resource: "Widget.shop", Field: field, Problem: problem}
	}
	type args struct{ base, head map[string]string }
	cases := map[string]struct {
		reason string
		args   args
		want   []Finding
	}{
		"Complete": {args: args{head: provider(`vpcId: {type: string}, vpcIdRef: {type: object, properties: {name: {type: string}}}, vpcIdSelector: {type: object},
			groupIds: {type: array, items: {type: string}}, groupIdsRefs: {type: array}, passwordSecretRef: {type: object, properties: {key: {type: string}}},
			diskSpec: {type: object, properties: {subNet: {type: object}}}, rule: {type: array, items: {type: object}}, valid: {type: string}`)}},
		"MissingReferences": {
			args: args{head: provider(`vpcId: {type: string}, groupIds: {type: array, items: {type: string}}, agent: {type: object, properties: {id: {type: string}}}, roleArn: {type: string}`)},
			want: []Finding{finding("agent.id", reference), finding("groupIds", reference), finding("roleArn", reference), finding("vpcId", reference)},
		},
		"OnlyTheParentIsAnObject": {
			reason: "The nested block is easily forgotten when its parent is converted.",
			args:   args{head: provider(`diskSpec: {type: object, properties: {subNet: {type: array, items: {type: object}}}}`)},
			want:   []Finding{finding("diskSpec.subNet", singleton)},
		},
		"PlainSecret": {args: args{head: provider(`apiKey: {type: string}, tokenCount: {type: number}`)}, want: []Finding{finding("apiKey", plain)}},
		"LostDescription": {
			args: args{head: provider(`size: {type: string, description: "Size. <no value>"}`)},
			want: []Finding{finding("size", "the description is missing")},
		},
		"NoNamespacedExample": {
			args: args{head: with(provider(""), "examples/namespaced/widget.yaml", "apiVersion: v1\nkind: Secret\n---\napiVersion: shop.example.org/v1alpha1\nkind: Widget\n")},
			want: []Finding{{Resource: "Widget.shop", Problem: "no example in the namespaced scope"}},
		},
		"OldFields": {
			reason: "Only what the change adds is listed.",
			args:   args{base: provider(`vpcId: {type: string}`), head: provider(`vpcId: {type: string}, groupId: {type: string}`)},
			want:   []Finding{finding("groupId", reference)},
		},
		"NotAManagedResource": {args: args{head: map[string]string{"package/crds/config.yaml": "spec: {group: example.org, names: {kind: ProviderConfig}, versions: [{name: v1, storage: true}]}\n"}}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := gittest.New(t)
			base := r.Commit(map[string]string{"README.md": "a"})
			if tc.args.base != nil {
				base = r.Commit(tc.args.base)
			}
			got, err := Run(t.Context(), r.Repo, base, r.Commit(tc.args.head))
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s", tc.reason, diff)
			}
		})
	}
}
