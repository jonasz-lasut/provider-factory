package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/jonasz-lasut/provider-factory/internal/forge"
	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/notes"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
	"github.com/jonasz-lasut/provider-factory/internal/upjet"
	"github.com/jonasz-lasut/provider-factory/internal/version"
)

func (c cli) bugs() ([]notes.Note, error) { return notes.Load("", c.path("knowledge/upjet-bugs")) }

func cloneUpjet(ctx context.Context) (*git.Repo, func(), error) {
	dir, err := os.MkdirTemp("", "upjet-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	repo, err := git.Clone(ctx, "https://github.com/"+upjet.Repository, dir)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return repo, cleanup, nil
}

type bugsCmd struct {
	target
	Ref string `help:"Version, branch or commit of the provider, such as the version that an issue names. The default is the main branch." placeholder:"REF"`
}

func (cmd bugsCmd) Run(ctx context.Context, c *cli) error {
	p, repo, cleanup, err := cmd.open(ctx, c)
	if err != nil {
		return err
	}
	defer cleanup()
	if cmd.Ref == "" {
		cmd.Ref = p.Branch
	}
	pin, err := pinAt(ctx, repo, cmd.Ref)
	if err != nil {
		return err
	}
	all, err := c.bugs()
	if err != nil {
		return err
	}
	source, done, err := cloneUpjet(ctx)
	if err != nil {
		return err
	}
	defer done()
	bugs, err := upjet.Assess(ctx, source, all, pin)
	if err != nil {
		return err
	}
	upjet.Sort(bugs)
	return cmd.print(map[string]any{"upjet": pin, "bugs": bugs}, func() {
		fmt.Printf("%s at %s uses upjet %s\n", cmd.Provider, cmd.Ref, pin)
		for _, b := range bugs {
			fix := ""
			if b.FixedBy != "" {
				fix = fmt.Sprintf(" (fixed by %.12s, ", b.FixedBy)
				if b.Release == "" {
					fix += "not in a release yet)"
				} else {
					fix += "first release " + b.Release + ")"
				}
			}
			fmt.Printf("%-8s  %s  %s%s\n", b.State, upjet.Number(b.Issue), b.Description, fix)
		}
	})
}

func pinAt(ctx context.Context, repo *git.Repo, ref string) (string, error) {
	commit, err := repo.Commit(ctx, ref)
	if err != nil {
		return "", err
	}
	gomod, err := repo.Show(ctx, commit, "go.mod")
	if err != nil {
		return "", err
	}
	return upjet.Pin(gomod)
}

// dropSolved leaves out the notes about bugs that the provider doesn't have.
func dropSolved(ctx context.Context, repo *git.Repo, ref string, all []notes.Note) ([]notes.Note, error) {
	fixed := func(n notes.Note) bool { return n.Status == notes.Fixed }
	if !slices.ContainsFunc(all, fixed) {
		return all, nil
	}
	pin, err := pinAt(ctx, repo, ref)
	if err != nil {
		return nil, err
	}
	source, done, err := cloneUpjet(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	bugs, err := upjet.Assess(ctx, source, slices.DeleteFunc(slices.Clone(all), func(n notes.Note) bool { return !fixed(n) }), pin)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(n notes.Note) bool {
		return slices.ContainsFunc(bugs, func(b upjet.Bug) bool { return b.State == upjet.Solved && b.Issue == n.Issue })
	}), nil
}

type syncCmd struct {
	Token string `env:"GITHUB_TOKEN,GH_TOKEN" required:"" help:"GitHub token, only to read." placeholder:"TOKEN"`
	Days  int    `default:"30" help:"List bugs without a note only if they were opened in the last days."`
}

// Run updates the notes in place. Somebody else commits the result.
func (cmd syncCmd) Run(ctx context.Context, c *cli) error {
	all, err := c.bugs()
	if err != nil {
		return err
	}
	github, err := forge.New("crossplane", "upjet", cmd.Token)
	if err != nil {
		return err
	}
	open, err := github.OpenBugs(ctx, time.Now().AddDate(0, 0, -cmd.Days))
	if err != nil {
		return err
	}
	for i, n := range all {
		number, err := strconv.Atoi(upjet.Number(n.Issue))
		if err != nil {
			return fmt.Errorf("%s: %q isn't the address of an issue", n.Path, n.Issue)
		}
		delete(open, number)
		remote, err := github.Bug(ctx, number)
		if err != nil {
			return err
		}
		status, fixedBy, message := upjet.Sync(n, remote)
		if message != "" {
			fmt.Printf("look at %d: %s\n", number, message)
		}
		if status == n.Status && fixedBy == n.FixedBy {
			continue
		}
		raw, err := os.ReadFile(n.Path)
		if err != nil {
			return err
		}
		text, err := upjet.Rewrite(string(raw), status, fixedBy, time.Now().UTC().Format(time.DateOnly))
		if err != nil {
			return fmt.Errorf("%s: %w", n.Path, err)
		}
		if err := os.WriteFile(n.Path, []byte(text), 0o600); err != nil {
			return err
		}
		all[i].Status, all[i].FixedBy = status, fixedBy
		fmt.Printf("%d: %s -> %s %s\n", number, n.Status, status, fixedBy)
	}
	if err := c.deleteSolved(ctx, all); err != nil {
		return err
	}
	for _, number := range slices.Sorted(maps.Keys(open)) {
		fmt.Printf("no note for %d: %s\n", number, open[number])
	}
	return nil
}

// deleteSolved removes the notes about bugs that users of every provider are rid
// of, also those who are one minor version behind.
func (c cli) deleteSolved(ctx context.Context, all []notes.Note) error {
	entries, err := os.ReadDir(c.path("providers"))
	if err != nil {
		return err
	}
	var pins []string
	for _, e := range entries {
		pin, ok, err := c.oldestPin(ctx, e.Name())
		if err != nil {
			return fmt.Errorf("%s: %w", e.Name(), err)
		}
		if !ok {
			return nil
		}
		pins = append(pins, pin)
	}
	source, done, err := cloneUpjet(ctx)
	if err != nil {
		return err
	}
	defer done()
	solved := map[string]int{}
	for _, pin := range pins {
		bugs, err := upjet.Assess(ctx, source, all, pin)
		if err != nil {
			return err
		}
		for _, b := range bugs {
			if b.State == upjet.Solved {
				solved[b.Issue]++
			}
		}
	}
	for _, n := range all {
		if len(pins) == 0 || solved[n.Issue] != len(pins) {
			continue
		}
		if err := os.Remove(n.Path); err != nil {
			return err
		}
		fmt.Printf("%s: deleted %s, the last two minor versions of every provider have the fix\n", upjet.Number(n.Issue), filepath.Base(n.Path))
	}
	return nil
}

// oldestPin is the upjet version in the first release of the previous minor
// version. It reports false for a provider without one.
func (c cli) oldestPin(ctx context.Context, provider string) (string, bool, error) {
	p, err := profile.Load(c.path("providers"), provider)
	if err != nil {
		return "", false, err
	}
	dir, err := os.MkdirTemp("", "factory-")
	if err != nil {
		return "", false, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	repo, err := git.Clone(ctx, p.URL(), dir)
	if err != nil {
		return "", false, err
	}
	tags, err := repo.Tags(ctx)
	if err != nil {
		return "", false, err
	}
	var history version.History
	for tag := range tags {
		if v, ok := version.Parse(tag); ok {
			history = append(history, v)
		}
	}
	previous, ok := history.PreviousMinor()
	if !ok {
		return "", false, nil
	}
	pin, err := pinAt(ctx, repo, previous.String())
	return pin, err == nil, err
}
