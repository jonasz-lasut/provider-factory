// Package upjet tracks known bugs of upjet and tells which provider versions
// have a fix.
package upjet

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"

	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/notes"
)

// Repository is where upjet lives.
const Repository = "crossplane/upjet"

// Pin returns the version of upjet that a go.mod file selects.
func Pin(gomod string) (string, error) {
	f, err := modfile.Parse("go.mod", []byte(gomod), nil)
	if err != nil {
		return "", fmt.Errorf("cannot parse go.mod: %w", err)
	}
	own := func(path string) bool { return strings.HasPrefix(path, "github.com/"+Repository) }
	for _, r := range f.Replace {
		if own(r.Old.Path) {
			if !own(r.New.Path) {
				return "", fmt.Errorf("upjet is replaced by %s, so its fixes can't be checked", r.New.Path)
			}
			return r.New.Version, nil
		}
	}
	for _, r := range f.Require {
		if own(r.Mod.Path) {
			return r.Mod.Version, nil
		}
	}
	return "", errors.New("go.mod doesn't require upjet")
}

// Commit resolves a version of the Go module to a commit of upjet.
func Commit(ctx context.Context, repo *git.Repo, version string) (string, error) {
	if !module.IsPseudoVersion(version) {
		return repo.Commit(ctx, "refs/tags/"+version)
	}
	rev, err := module.PseudoVersionRev(version)
	if err != nil {
		return "", fmt.Errorf("cannot read upjet version %s: %w", version, err)
	}
	return repo.Commit(ctx, rev)
}

// State says what a bug means for a provider.
type State string

// States of a bug for a provider.
const (
	Affected State = "affected" // There's no fix yet.
	Update   State = "update"   // A newer upjet has the fix.
	Solved   State = "solved"   // The provider's upjet has the fix.
)

// Bug is a known bug, seen from one version of a provider.
type Bug struct {
	Issue       string `json:"issue"`
	Description string `json:"description"`
	State       State  `json:"state"`
	FixedBy     string `json:"fixedBy,omitempty"`
	// Release is the first stable release of upjet with the fix. It's empty if
	// only the main branch has it.
	Release string `json:"release,omitempty"`
}

// Assess compares known bugs with the upjet version of a provider.
func Assess(ctx context.Context, repo *git.Repo, bugs []notes.Note, version string) ([]Bug, error) {
	pin, err := Commit(ctx, repo, version)
	if err != nil {
		return nil, err
	}
	tags, err := repo.Tags(ctx)
	if err != nil {
		return nil, err
	}
	var result []Bug
	for _, n := range bugs {
		b := Bug{Issue: n.Issue, Description: n.Description, State: Affected, FixedBy: n.FixedBy}
		if n.Status == notes.Fixed {
			solved, err := repo.Contains(ctx, pin, n.FixedBy)
			if err != nil {
				return nil, err
			}
			b.State = Update
			if solved {
				b.State = Solved
			}
			if b.Release, err = firstRelease(ctx, repo, tags, n.FixedBy); err != nil {
				return nil, err
			}
		}
		result = append(result, b)
	}
	return result, nil
}

// recent limits how many releases are searched, newest first.
const recent = 12

func firstRelease(ctx context.Context, repo *git.Repo, tags map[string]string, fix string) (string, error) {
	var stable []string
	for tag := range tags {
		if semver.IsValid(tag) && semver.Prerelease(tag) == "" {
			stable = append(stable, tag)
		}
	}
	slices.SortFunc(stable, func(a, b string) int { return semver.Compare(b, a) })
	first := ""
	for _, tag := range stable[:min(recent, len(stable))] {
		ok, err := repo.Contains(ctx, tags[tag], fix)
		if err != nil {
			return "", err
		}
		if ok {
			first = tag
		}
	}
	return first, nil
}

// Remote is the state of an issue or a pull request on GitHub.
type Remote struct {
	Title    string
	Closed   bool
	Declined bool
	// Commit is the one that closed it. It can be empty for a closed issue.
	Commit string
}

// Sync compares a bug with its issue and returns the new status. The message
// is set if a person has to look at it.
func Sync(n notes.Note, r Remote) (status notes.Status, fixedBy, message string) {
	switch {
	case !r.Closed:
		return notes.Open, "", ""
	case r.Declined:
		return notes.Declined, "", ""
	case r.Commit != "":
		return notes.Fixed, r.Commit, ""
	case n.Status == notes.Fixed:
		return n.Status, n.FixedBy, "" // Somebody looked the commit up.
	default:
		return n.Status, n.FixedBy, "closed without a commit: find the one that fixed it"
	}
}

var header = regexp.MustCompile(`(?m)^(status|fixedBy|verified):.*\n`)

// Rewrite writes a new status into the front matter of a note.
func Rewrite(raw string, status notes.Status, fixedBy, today string) (string, error) {
	end := strings.Index(raw, "\n---\n")
	if !strings.HasPrefix(raw, "---\n") || end < 0 {
		return "", errors.New("the note has no front matter")
	}
	head := header.ReplaceAllString(raw[:end+1], "") + "verified: " + today + "\nstatus: " + string(status) + "\n"
	if fixedBy != "" {
		head += "fixedBy: " + fixedBy + "\n"
	}
	return head + raw[end+1:], nil
}

// Number returns the number at the end of an issue or pull request URL.
func Number(url string) string { return url[strings.LastIndex(url, "/")+1:] }

// Sort orders bugs by what a provider can do about them.
func Sort(bugs []Bug) {
	order := []State{Update, Affected, Solved}
	slices.SortStableFunc(bugs, func(a, b Bug) int { return cmp.Compare(slices.Index(order, a.State), slices.Index(order, b.State)) })
}
