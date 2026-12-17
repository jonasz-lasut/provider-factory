package proposal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/crd"
	"github.com/jonasz-lasut/provider-factory/internal/examples"
	"github.com/jonasz-lasut/provider-factory/internal/forge"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/render"
)

func TestBumpText(t *testing.T) {
	const group = "shop.example.org"
	breaking := []crd.Change{
		{Group: group, Kind: "Widget", Version: "v1", Path: "spec.forProvider.size", Summary: "type changed from string to object", Breaking: true},
		{Group: group, Kind: "Widget", Version: "v1", Path: "status.atProvider.size", Summary: "type changed from string to object", Breaking: true},
	}
	kind := crd.Change{Group: group, Kind: "Gadget", Summary: "new kind"}
	type args struct {
		changes  []crd.Change
		written  Written
		examples examples.Selection
	}
	cases := map[string]struct {
		args args
		want []string // labels
	}{
		"breaking": {
			args: args{
				changes: append(breaking, kind),
				written: Written{Summary: "Updates the Terraform provider.", Upgrade: "Set `size` as an object.", Tested: "The unit tests pass.", Open: []string{"Keep the old name?"}},
				examples: examples.Selection{
					Runs:     [][]string{{"examples/widget.yaml", "examples/other.yaml"}, {"examples/widget-large.yaml"}},
					Untested: []examples.Untested{{Resource: "Gadget.shop", Reason: "there's no example for it"}},
				},
			},
			want: []string{"automated", "needs:maintainer-intervention"},
		},
		"quiet": {
			args: args{written: Written{Summary: "Updates the Terraform provider.", Tested: "The unit tests pass."}},
			want: []string{"automated"},
		},
	}
	template, err := render.Load(TemplateName, "../../templates", "../../providers", "none")
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			i := impact.Impact{TerraformProvider: &impact.Bump{From: "0.1.0", To: "0.3.0"}, CRDs: tc.args.changes}
			b, err := NewBump("o/terraform-provider-x", i, []string{"v0.2.0", "v0.3.0"}, tc.args.written, tc.args.examples)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.want, b.Labels()); diff != "" {
				t.Errorf("labels: -want, +got:\n%s", diff)
			}
			got, err := b.Text(template)
			if err != nil {
				t.Fatal(err)
			}
			golden := filepath.Join("testdata", name+".md")
			if os.Getenv("UPDATE_GOLDEN") != "" {
				if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden) //nolint:gosec // a fixed name
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(want), got); diff != "" {
				t.Errorf("run with UPDATE_GOLDEN=1 to accept: -want, +got:\n%s", diff)
			}
		})
	}
}

type fakeForge struct {
	calls []string
	fail  string
}

func (f *fakeForge) call(parts ...string) error {
	f.calls = append(f.calls, strings.Join(parts, " "))
	if f.fail == parts[0] {
		return errors.New(f.fail)
	}
	return nil
}

func (f *fakeForge) CreatePullRequest(_ context.Context, branch, base, title, _ string) (forge.PullRequest, error) {
	return forge.PullRequest{Number: 7}, f.call("create", branch, base, title)
}

func (f *fakeForge) AddLabels(_ context.Context, _ int, labels ...string) error {
	return f.call(append([]string{"label"}, labels...)...)
}

func (f *fakeForge) Comment(_ context.Context, _ int, body string) error {
	return f.call("comment", body)
}

func TestOpen(t *testing.T) {
	type want struct {
		Calls []string
		Err   bool
	}
	all := []string{"create b main t", "label automated", "comment one", "comment two"}
	cases := map[string]struct {
		reason, fail string
		want         want
	}{
		"Success":    {want: want{Calls: all}},
		"NotCreated": {fail: "create", want: want{Calls: all[:1], Err: true}},
		"NoLabel":    {reason: "The tests start anyway.", fail: "label", want: want{Calls: all, Err: true}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := &fakeForge{fail: tc.fail}
			_, err := Open(t.Context(), f, Request{Branch: "b", Base: "main", Title: "t", Labels: []string{"automated"}, Comments: []string{"one", "two"}})
			if diff := cmp.Diff(tc.want, want{Calls: f.calls, Err: err != nil}); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s", tc.reason, diff)
			}
		})
	}
}

func TestLoadWritten(t *testing.T) {
	cases := map[string]struct {
		args string
		want bool
	}{
		"Complete":     {args: `{"summary":"s","tested":"t","open":["q"]}`, want: true},
		"NoTests":      {args: `{"summary":"s"}`},
		"UnknownField": {args: `{"summary":"s","tested":"t","merge":true}`},
		"NoJSON":       {args: "Done."},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "report.json")
			if err := os.WriteFile(path, []byte(tc.args), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := LoadWritten(path)
			if diff := cmp.Diff(tc.want, err == nil); diff != "" {
				t.Errorf("-want, +got:\n%s\nerror: %v", diff, err)
			}
		})
	}
}
