// Package git reads a provider repository with the git command.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Repo is a local repository, bare or with a working tree.
type Repo struct{ dir string }

// Open uses the repository in dir.
func Open(dir string) *Repo { return &Repo{dir: dir} }

// Clone makes a bare clone of url in dir.
func Clone(ctx context.Context, url, dir string) (*Repo, error) {
	r := &Repo{dir: "."}
	if _, err := r.run(ctx, "clone", "--quiet", "--bare", "--", url, dir); err != nil {
		return nil, err
	}
	return Open(dir), nil
}

func (r *Repo) run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", r.dir}, args...)...) //nolint:gosec // fixed command, no shell
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// Commit resolves a ref to the commit it points at.
func (r *Repo) Commit(ctx context.Context, ref string) (string, error) {
	out, err := r.run(ctx, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	return strings.TrimSpace(out), err
}

// HasBranch reports whether the repository has the branch.
func (r *Repo) HasBranch(ctx context.Context, name string) (bool, error) {
	out, err := r.run(ctx, "for-each-ref", "--format=%(refname)", "refs/heads/"+name)
	return strings.TrimSpace(out) == "refs/heads/"+name, err
}

// Tags maps every tag to its commit.
func (r *Repo) Tags(ctx context.Context) (map[string]string, error) {
	out, err := r.run(ctx, "for-each-ref", "refs/tags",
		"--format=%(refname:strip=2) %(if)%(*objectname)%(then)%(*objectname)%(else)%(objectname)%(end)")
	if err != nil {
		return nil, err
	}
	tags := map[string]string{}
	for line := range strings.Lines(out) {
		if name, commit, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			tags[name] = commit
		}
	}
	return tags, nil
}

// File is a file that differs between two commits. Status is A, M or D.
type File struct {
	Status string
	Path   string
}

// Changed lists the files that differ between two commits.
func (r *Repo) Changed(ctx context.Context, base, head string) ([]File, error) {
	out, err := r.run(ctx, "diff", "--name-status", "--no-renames", "-z", base, head, "--")
	if err != nil {
		return nil, err
	}
	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	var files []File
	for i := 0; i+1 < len(fields); i += 2 {
		files = append(files, File{Status: fields[i][:1], Path: fields[i+1]})
	}
	return files, nil
}

// Show returns the content of a file at a commit, or an empty string if the
// commit doesn't have it.
func (r *Repo) Show(ctx context.Context, commit, path string) (string, error) {
	out, err := r.run(ctx, "ls-tree", "--name-only", commit, "--", path)
	if err != nil || strings.TrimSpace(out) == "" {
		return "", err
	}
	return r.run(ctx, "show", commit+":"+path)
}

// Added returns the commit between base and head that added a file.
func (r *Repo) Added(ctx context.Context, base, head, path string) (string, error) {
	out, err := r.run(ctx, "log", "--diff-filter=A", "--max-count=1", "--format=%H", base+".."+head, "--", path)
	return strings.TrimSpace(out), err
}

// IsAncestor reports whether a is an ancestor of b, or the same commit.
func (r *Repo) IsAncestor(ctx context.Context, a, b string) (bool, error) {
	_, err := r.run(ctx, "merge-base", "--is-ancestor", a, b)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

// Missing lists the commits of head whose change upstream doesn't have, oldest
// first. A cherry-picked commit counts as present.
func (r *Repo) Missing(ctx context.Context, upstream, head string) ([]string, error) {
	out, err := r.run(ctx, "cherry", upstream, head)
	if err != nil {
		return nil, err
	}
	var commits []string
	for line := range strings.Lines(out) {
		if commit, ok := strings.CutPrefix(strings.TrimSpace(line), "+ "); ok {
			commits = append(commits, commit)
		}
	}
	return commits, nil
}
