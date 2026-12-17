// Package git reads a provider repository with the git command.
package git

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os"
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

// Files lists the files below a directory at a commit.
func (r *Repo) Files(ctx context.Context, commit, dir string) ([]string, error) {
	out, err := r.run(ctx, "ls-tree", "-r", "-z", "--name-only", commit, "--", dir)
	if err != nil || out == "" {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(out, "\x00"), "\x00"), nil
}

// Added returns the commit between base and head that added a file.
func (r *Repo) Added(ctx context.Context, base, head, path string) (string, error) {
	out, err := r.run(ctx, "log", "--diff-filter=A", "--max-count=1", "--format=%H", base+".."+head, "--", path)
	return strings.TrimSpace(out), err
}

// Commit is the metadata of a commit.
type Commit struct {
	ID        string
	Parents   int
	Author    string
	Committer string
	Message   string
}

// Log lists the commits of head that base doesn't have, oldest first. Author
// and committer are e-mail addresses.
func (r *Repo) Log(ctx context.Context, base, head string) ([]Commit, error) {
	out, err := r.run(ctx, "log", "--reverse", "--format=%H%x1f%P%x1f%ae%x1f%ce%x1f%B%x00", base+".."+head)
	if err != nil {
		return nil, err
	}
	var commits []Commit
	for entry := range strings.SplitSeq(out, "\x00") {
		f := strings.Split(strings.TrimSpace(entry), "\x1f")
		if len(f) != 5 {
			continue
		}
		commits = append(commits, Commit{ID: f[0], Parents: len(strings.Fields(f[1])), Author: f[2], Committer: f[3], Message: strings.TrimSpace(f[4])})
	}
	return commits, nil
}

// Contains reports whether the history of a commit has a change, either itself or
// as a cherry-pick. Release branches get fixes as cherry-picks, whose message
// names the original. For a merge, all commits that it brought have to be there.
func (r *Repo) Contains(ctx context.Context, commit, change string) (bool, error) {
	base, err := r.MergeBase(ctx, commit, change)
	if err != nil {
		return false, err
	}
	if base == change {
		return true, nil
	}
	out, err := r.run(ctx, "log", "--no-merges", "--format=%H", change+"^1.."+change)
	if err != nil {
		return false, err
	}
	originals := strings.Fields(out)
	for _, original := range originals {
		picked, err := r.run(ctx, "log", "--max-count=1", "--format=%H", "--fixed-strings", "--grep=cherry picked from commit "+original, commit)
		if err != nil {
			return false, err
		}
		if picked == "" {
			return false, nil
		}
	}
	return len(originals) > 0, nil
}

// MergeBase returns the newest common commit.
func (r *Repo) MergeBase(ctx context.Context, a, b string) (string, error) {
	out, err := r.run(ctx, "merge-base", a, b)
	return strings.TrimSpace(out), err
}

// Push creates a branch in a repository on GitHub, or adds commits to it. It never
// overwrites commits. The token is passed through the environment, so it isn't in the process list.
func (r *Repo) Push(ctx context.Context, url, token, commit, branch string) error {
	cmd := exec.CommandContext(ctx, "git", "-C", r.dir, "push", "--quiet", url, commit+":refs/heads/"+branch) //nolint:gosec // no shell
	basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=http."+url+".extraheader", "GIT_CONFIG_VALUE_0=Authorization: Basic "+basic)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("cannot push %s: %w: %s", branch, err, strings.TrimSpace(string(out)))
	}
	return nil
}
