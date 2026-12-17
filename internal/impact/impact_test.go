package impact

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/jonasz-lasut/provider-factory/internal/git/gittest"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
)

const widget = `
spec:
  group: example.org
  names: {kind: Widget}
  versions:
  - name: v1alpha1
    served: true
    schema: {openAPIV3Schema: {properties: {spec: {type: object, properties: {size: {type: string}}}}}}
`

func gomod(upjet string) string {
	return "module example.org/provider\n\ngo 1.27\n\nrequire (\n\tgithub.com/crossplane/upjet/v2 " + upjet + "\n\tgolang.org/x/net v0.1.0\n)\n"
}

func TestAssess(t *testing.T) {
	base := map[string]string{
		"Makefile": "export TF_VERSION ?= 0.1.0\n", "go.mod": gomod("v2.4.0"), "internal/a.go": "a",
		"package/crds/widget.yaml": widget, "README.md": "a", "examples/a.yaml": "a", "config/schema.json": "a",
	}
	type want struct {
		Any      bool
		Bump     *Bump
		Breaking int
	}
	cases := map[string]struct {
		reason string
		files  map[string]string
		want   want
	}{
		"Unpublished": {
			files: map[string]string{"README.md": "b", "examples/a.yaml": "b", "internal/a_test.go": "b", "cmd/provider/testdata/x.yaml": "b", ".github/workflows/ci.yml": "b", ".factory/test-examples-denylist.yaml": "b", "config/schema.json": "b"},
			want:  want{Any: false},
		},
		"MakefileWithoutABump": {files: map[string]string{"Makefile": "export TF_VERSION ?= 0.1.0\nother = 1\n"}, want: want{Any: false}},
		"Code":                 {files: map[string]string{"internal/a.go": "b"}, want: want{Any: true}},
		"Dependency":           {files: map[string]string{"go.mod": gomod("v2.4.0") + "\nrequire golang.org/x/text v0.1.0\n"}, want: want{Any: true}},
		"UpjetPatch":           {files: map[string]string{"go.mod": gomod("v2.4.1")}, want: want{Any: true}},
		"UpjetMinor":           {files: map[string]string{"go.mod": gomod("v2.5.1-0.20261215150106-760f17e7ad31")}, want: want{Any: true}},
		"TerraformProvider":    {files: map[string]string{"Makefile": "export TF_VERSION ?= 0.3.0\n"}, want: want{Any: true, Bump: &Bump{From: "0.1.0", To: "0.3.0"}}},
		"CRDWithoutAFieldChange": {
			files: map[string]string{"package/crds/widget.yaml": widget + "# comment\n"},
			want:  want{Any: true},
		},
		"RemovedKind": {files: map[string]string{"package/crds/widget.yaml": ""}, want: want{Any: true, Breaking: 1}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := gittest.New(t)
			before := r.Commit(base)
			after := r.Commit(tc.files)
			i, err := Assess(t.Context(), r.Repo, profile.Profile{TerraformProvider: profile.TerraformProvider{VersionVariable: "TF_VERSION"}}, before, after)
			if err != nil {
				t.Fatal(err)
			}
			got := want{Any: i.Any(), Bump: i.TerraformProvider, Breaking: len(i.Breaking())}
			if diff := cmp.Diff(tc.want, got, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s\nfiles: %v", tc.reason, diff, i.Files)
			}
		})
	}
}
