package bump

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"golang.org/x/mod/modfile"

	"github.com/jonasz-lasut/provider-factory/internal/profile"
)

// Pin writes the target version to the Makefile and to go.mod of a checkout.
func Pin(dir string, p profile.TerraformProvider, t Target) error {
	if t.To == "" || t.Commit == "" {
		return fmt.Errorf("the target has no version or no commit: %+v", t)
	}
	values := map[string]string{p.VersionVariable: t.To}
	if p.CommitVariable != "" {
		values[p.CommitVariable] = t.Commit
	}
	if err := edit(filepath.Join(dir, "Makefile"), func(raw []byte) ([]byte, error) {
		for name, value := range values {
			line := regexp.MustCompile(`(?m)^((?:export\s+)?` + regexp.QuoteMeta(name) + `\s*[?:]?=[ \t]*)\S+[ \t]*$`)
			if n := len(line.FindAll(raw, -1)); n != 1 {
				return nil, fmt.Errorf("%s is set %d times, want once", name, n)
			}
			raw = line.ReplaceAll(raw, []byte("${1}"+value))
		}
		return raw, nil
	}); err != nil {
		return err
	}
	return edit(filepath.Join(dir, "go.mod"), func(raw []byte) ([]byte, error) {
		f, err := modfile.Parse("go.mod", raw, nil)
		if err != nil {
			return nil, err
		}
		if err := f.AddRequire(p.Module, "v"+t.To); err != nil {
			return nil, err
		}
		return f.Format()
	})
}

func edit(path string, change func([]byte) ([]byte, error)) error {
	raw, err := os.ReadFile(path) //nolint:gosec // a fixed file in the checkout
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", path, err)
	}
	if raw, err = change(raw); err != nil {
		return fmt.Errorf("cannot update %s: %w", path, err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("cannot write %s: %w", path, err)
	}
	return nil
}
