package render

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	for path, content := range map[string]string{"templates": "shared", "providers/own": "own", "providers/other": ""} {
		if err := os.MkdirAll(filepath.Join(dir, path), 0o750); err != nil {
			t.Fatal(err)
		}
		if content != "" {
			if err := os.WriteFile(filepath.Join(dir, path, "x.tmpl"), []byte(content), 0o600); err != nil {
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
			got, err := Load("x.tmpl", filepath.Join(dir, "templates"), filepath.Join(dir, "providers"), tc.args)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("-want, +got:\n%s", diff)
			}
		})
	}
}
