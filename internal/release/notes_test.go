package release

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/forge"
	"github.com/jonasz-lasut/provider-factory/internal/git/gittest"
)

const widget = `
spec:
  group: shop.example.m.org
  names: {kind: Widget}
  versions:
  - name: v1alpha1
    served: true
    schema: {openAPIV3Schema: {properties: {spec: {type: object, properties: {forProvider: {type: object, properties: {FIELDS}}}}}}}
`

func crds(fields string) map[string]string {
	return map[string]string{"package/crds/widget.yaml": strings.Replace(widget, "FIELDS", fields, 1)}
}

func gadget(kind string) map[string]string {
	files := map[string]string{}
	for _, scope := range []string{"cluster", "namespaced"} {
		files["apis/"+scope+"/shop/v1alpha1/zz_"+strings.ToLower(kind)+"_terraformed.go"] =
			"func (mg *" + kind + ") GetTerraformResourceType() string {\n\treturn \"example_" + strings.ToLower(kind) + "\"\n}\n"
	}
	return files
}

// pullRequests says that every commit came with the same pull request.
type pullRequests struct{ since string }

func (p *pullRequests) PullRequestNotes(_ context.Context, _, previous, _ string) (string, error) {
	p.since = previous
	return "## What's Changed\n* Update module golang.org/x/net to v0.9.0 [SECURITY] by @renovate[bot] in u\n" +
		"* Update module golang.org/x/net to v0.10.0 [SECURITY] by @renovate[bot] in u\n* Update module example.org/other to v1.0.0 by @renovate[bot] in u\n", nil
}

func (p *pullRequests) PullRequestOf(context.Context, string) (forge.PullRequest, error) {
	return forge.PullRequest{Number: 7, URL: "https://example.org/r/pull/7"}, nil
}

// minor is a history with two nightlies after v0.2.0 and its patch. The first
// nightly changed a type and bumped the Terraform provider. The second one
// added a field and two kinds.
func minor(t *testing.T) *gittest.Repo {
	t.Helper()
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
	r.Git("checkout", "--quiet", "main")
	r.Commit(crds("size: {type: object}, color: {type: string}"))
	r.Commit(gadget("Gadget"))
	r.Commit(gadget("Gizmo"))
	return r
}

func TestWrite(t *testing.T) {
	shared, err := LoadTemplate("../../templates", "../../providers", "none")
	if err != nil {
		t.Fatal(err)
	}
	r := minor(t)
	cases := map[string]struct {
		channel Channel
		written Written
		since   string
	}{
		"nightly": {channel: Nightly, since: "v0.2.0"},
		"patch":   {channel: Patch, since: "v0.2.0", written: Written{BugFixes: "- **`shop.Widget`**: a fix."}},
		"minor": {channel: Minor, since: "v0.2.0", written: Written{
			Summary: "It adds two kinds.", UpgradeNotes: "### `Widget.shop`: change `size`\n\nSteps.", KnownLimitations: "- `Gizmo` wasn't tested.",
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			published := func(context.Context, string) (bool, error) { return true, nil }
			plan, err := NewPlan(t.Context(), r.Repo, testProfile, published, tc.channel)
			if err != nil {
				t.Fatal(err)
			}
			prs := &pullRequests{}
			w := Writer{Template: shared, Repository: "https://example.org/r", Package: "example.org/provider", Written: tc.written, PullRequests: prs}
			got, err := w.Write(t.Context(), plan)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.since, prs.since); diff != "" {
				t.Errorf("pull requests since: -want, +got:\n%s", diff)
			}
			golden := filepath.Join("testdata", name+".md")
			if os.Getenv("UPDATE_GOLDEN") != "" {
				if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden) //nolint:gosec // a fixed set of names
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), got); diff != "" {
				t.Errorf("run with UPDATE_GOLDEN=1 to accept: -want, +got:\n%s", diff)
			}
		})
	}
}

func TestLoadTemplate(t *testing.T) {
	dir := t.TempDir()
	for path, content := range map[string]string{"templates": "shared", "providers/own": "own", "providers/other": ""} {
		if err := os.MkdirAll(filepath.Join(dir, path), 0o750); err != nil {
			t.Fatal(err)
		}
		if content != "" {
			if err := os.WriteFile(filepath.Join(dir, path, templateName), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	cases := map[string]struct{ args, want string }{
		"Override": {args: "own", want: "own"},
		"Shared":   {args: "other", want: "shared"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := LoadTemplate(filepath.Join(dir, "templates"), filepath.Join(dir, "providers"), tc.args)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("-want, +got:\n%s", diff)
			}
		})
	}
}
