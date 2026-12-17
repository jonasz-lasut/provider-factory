package bump

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/jonasz-lasut/provider-factory/internal/profile"
)

func TestPin(t *testing.T) {
	const gomod = "module example.org/provider\n\ngo 1.27\n\nrequire (\n\texample.org/other v1.0.0\n\texample.org/terraform-provider-x v0.1.0\n)\n\n" +
		"replace example.org/terraform-provider-x => ./xpprovider\n"
	target := Target{From: "0.1.0", To: "0.3.0", Commit: "c3"}
	type args struct {
		makefile string
		commit   string
		target   Target
	}
	type want struct {
		Makefile, GoMod string
		Err             bool
	}
	cases := map[string]struct {
		args args
		want want
	}{
		"VersionAndCommit": {
			args: args{makefile: "export TF_VERSION ?= 0.1.0\n# TF_VERSION is pinned.\nexport TF_SHA ?= c1\nOTHER := $(TF_VERSION)\n", commit: "TF_SHA", target: target},
			want: want{
				Makefile: "export TF_VERSION ?= 0.3.0\n# TF_VERSION is pinned.\nexport TF_SHA ?= c3\nOTHER := $(TF_VERSION)\n",
				GoMod: "module example.org/provider\n\ngo 1.27\n\nrequire (\n\texample.org/other v1.0.0\n\texample.org/terraform-provider-x v0.3.0\n)\n\n" +
					"replace example.org/terraform-provider-x => ./xpprovider\n",
			},
		},
		"MissingVariable": {args: args{makefile: "export TF_VERSION ?= 0.1.0\n", commit: "TF_SHA", target: target}, want: want{Err: true}},
		"SetTwice":        {args: args{makefile: "TF_VERSION = 0.1.0\nTF_VERSION = 0.2.0\n", target: target}, want: want{Err: true}},
		"NothingToDo":     {args: args{makefile: "TF_VERSION = 0.1.0\n", target: Target{From: "0.1.0"}}, want: want{Err: true}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, content := range map[string]string{"Makefile": tc.args.makefile, "go.mod": gomod} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			p := profile.TerraformProvider{Module: "example.org/terraform-provider-x", VersionVariable: "TF_VERSION", CommitVariable: tc.args.commit}
			err := Pin(dir, p, tc.args.target)
			got := want{Err: err != nil}
			if err == nil {
				for file, content := range map[string]*string{"Makefile": &got.Makefile, "go.mod": &got.GoMod} {
					raw, err := os.ReadFile(filepath.Join(dir, file)) //nolint:gosec // a test file
					if err != nil {
						t.Fatal(err)
					}
					*content = string(raw)
				}
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("-want, +got:\n%s\nerror: %v", diff, err)
			}
		})
	}
}
