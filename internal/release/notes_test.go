package release

import (
	"context"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/git/gittest"
)

const widget = `
spec:
  group: example.org
  names: {kind: Widget}
  versions:
  - name: v1alpha1
    served: true
    schema: {openAPIV3Schema: {properties: {spec: {type: object, properties: {forProvider: {type: object, properties: {FIELDS}}}}}}}
`

func crds(fields string) map[string]string {
	return map[string]string{"package/crds/widget.yaml": strings.Replace(widget, "FIELDS", fields, 1)}
}

// Two nightlies follow v0.2.0 and its patch. The first one changed a type and
// bumped the Terraform provider, and the second one added a field.
func TestNotesCoverTheWholeMinor(t *testing.T) {
	r := gittest.New(t)
	r.Commit(bump("0.1.0"))
	r.Commit(crds("size: {type: string}"))
	r.Git("tag", "v0.2.0")
	r.Git("branch", "release-0.2")
	r.Commit(bump("0.3.0"))
	r.Commit(crds("size: {type: object}"))
	r.Git("tag", "v0.3.0-nightly.1")
	r.Git("checkout", "--quiet", "release-0.2")
	r.Commit(fix("patch"))
	r.Git("tag", "v0.2.1")
	r.Git("checkout", "--quiet", "main")
	r.Commit(crds("size: {type: object}, color: {type: string}"))

	type want struct {
		Version, Since string
		Contains       []string
		Lacks          []string
	}
	all := []string{"every change since v0.2.0.", "updated from v0.1.0 to v0.3.0", "| `Widget` | `size` | spec | type changed from string to object |", "| `Widget` | `color` | spec | added |"}
	cases := map[string]struct {
		channel Channel
		want    want
	}{
		"Nightly": {channel: Nightly, want: want{Version: "v0.3.0-nightly.2", Since: "v0.2.0",
			Contains: append([]string{"on the way to v0.3.0.", "https://example.org/r/compare/v0.3.0-nightly.1...v0.3.0-nightly.2"}, all...)}},
		"Minor": {channel: Minor, want: want{Version: "v0.3.0", Since: "v0.2.0", Contains: append([]string{"Minor release."}, all...), Lacks: []string{"nightly"}}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			published := func(context.Context, string) (bool, error) { return true, nil }
			plan, err := NewPlan(t.Context(), r.Repo, testProfile, published, tc.channel)
			if err != nil {
				t.Fatal(err)
			}
			notes := Notes(plan, "https://example.org/r", "example.org/provider", "")
			got := want{Version: plan.Version, Since: plan.Notes.Since}
			for _, s := range tc.want.Contains {
				if strings.Contains(notes, s) {
					got.Contains = append(got.Contains, s)
				}
			}
			for _, s := range tc.want.Lacks {
				if !strings.Contains(notes, s) {
					got.Lacks = append(got.Lacks, s)
				}
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("-want, +got:\n%s\nnotes:\n%s", diff, notes)
			}
		})
	}
}
