package release

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jonasz-lasut/provider-factory/internal/forge"
)

// Forge is what cutting a release needs from GitHub.
type Forge interface {
	Branch(ctx context.Context, name string) (string, error)
	CreateBranch(ctx context.Context, name, commit string) error
	FastForward(ctx context.Context, name, commit string) error
	Tag(ctx context.Context, name string) (string, error)
	CreateTag(ctx context.Context, name, commit, message string) error
	LatestRun(ctx context.Context, workflow, commit string) (forge.Run, bool, error)
	HasRelease(ctx context.Context, tag string) (bool, error)
	PullRequestNotes(ctx context.Context, tag, previous string) (string, error)
	CreateRelease(ctx context.Context, tag, body string, prerelease bool) error
	Dispatch(ctx context.Context, workflow, ref string, inputs map[string]any) (int64, error)
	Run(ctx context.Context, id int64) (forge.Run, error)
	Cancel(ctx context.Context, id int64) error
}

// Registry looks up published packages.
type Registry interface {
	Digest(ctx context.Context, image string) (string, error)
}

// Cutter executes plans. Every step looks at what exists first, so a release
// that stopped half way is finished by cutting it again.
type Cutter struct {
	Forge           Forge
	Registry        Registry
	CIWorkflow      string
	PublishWorkflow string
	Package         string
	// Repository is the address of the repository, for links in the notes.
	Repository string
	Log        func(format string, args ...any)
	Interval   time.Duration
	Timeout    time.Duration
}

// Cut makes the release that the plan describes.
func (c Cutter) Cut(ctx context.Context, p Plan) error {
	if p.Action != Cut {
		return fmt.Errorf("the plan is to do %s: %s", p.Action, p.Reason)
	}
	image := c.Package + ":" + p.Version
	digest, err := c.Registry.Digest(ctx, image)
	if err != nil {
		return err
	}
	tagged, err := c.Forge.Tag(ctx, p.Version)
	if err != nil {
		return err
	}
	if tagged != "" && tagged != p.Commit {
		return fmt.Errorf("tag %s exists at %s, not at %s", p.Version, tagged, p.Commit)
	}
	if digest != "" && tagged == "" {
		return fmt.Errorf("%s exists without a tag in the repository: it's not from this provider, or the tag was deleted", image)
	}

	if digest == "" {
		if err := c.requireGreen(ctx, p.Commit); err != nil {
			return err
		}
		if err := c.prepareBranch(ctx, p); err != nil {
			return err
		}
	}
	if tagged == "" {
		c.Log("tagging %s as %s", p.Commit, p.Version)
		if err := c.Forge.CreateTag(ctx, p.Version, p.Commit, "Release "+p.Version); err != nil {
			return err
		}
	}
	if err := c.release(ctx, p); err != nil {
		return err
	}
	if digest != "" {
		c.Log("%s is already published: %s", image, digest)
		return nil
	}
	if err := c.publish(ctx, p); err != nil {
		return err
	}
	if digest, err = c.Registry.Digest(ctx, image); err != nil {
		return err
	}
	if digest == "" {
		return fmt.Errorf("the publish workflow succeeded, but %s doesn't exist", image)
	}
	c.Log("published %s: %s", image, digest)
	return nil
}

func (c Cutter) requireGreen(ctx context.Context, commit string) error {
	run, ok, err := c.Forge.LatestRun(ctx, c.CIWorkflow, commit)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s has no run for commit %s", c.CIWorkflow, commit)
	}
	if run.Conclusion != "success" {
		return fmt.Errorf("commit %s isn't green: %s is %s", commit, run.URL, cmp.Or(run.Conclusion, run.Status))
	}
	c.Log("commit %s is green: %s", commit, run.URL)
	return nil
}

func (c Cutter) prepareBranch(ctx context.Context, p Plan) error {
	head, err := c.Forge.Branch(ctx, p.Branch)
	if err != nil {
		return err
	}
	switch {
	case head == p.Commit:
		return nil
	case p.Channel == Nightly:
		return fmt.Errorf("%s moved to %s after the plan was made", p.Branch, head)
	case head == "":
		c.Log("creating %s at %s", p.Branch, p.Commit)
		return c.Forge.CreateBranch(ctx, p.Branch, p.Commit)
	case p.Channel == Minor:
		return fmt.Errorf("%s already exists at %s", p.Branch, head)
	default:
		c.Log("moving %s from %s to %s", p.Branch, head, p.Commit)
		return c.Forge.FastForward(ctx, p.Branch, p.Commit)
	}
}

func (c Cutter) release(ctx context.Context, p Plan) error {
	exists, err := c.Forge.HasRelease(ctx, p.Version)
	if err != nil {
		return err
	}
	if exists {
		c.Log("release %s exists", p.Version)
		return nil
	}
	pullRequests, err := c.Forge.PullRequestNotes(ctx, p.Version, p.Notes.Since)
	if err != nil {
		return err
	}
	c.Log("creating release %s", p.Version)
	return c.Forge.CreateRelease(ctx, p.Version, Notes(p, c.Repository, c.Package, pullRequests), p.Channel == Nightly)
}

func (c Cutter) publish(ctx context.Context, p Plan) error {
	id, err := c.Forge.Dispatch(ctx, c.PublishWorkflow, p.Branch, map[string]any{"version": p.Version})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()

	announced := false
	for {
		run, err := c.Forge.Run(ctx, id)
		if err != nil {
			return err
		}
		if run.Commit != p.Commit {
			return errors.Join(
				fmt.Errorf("%s builds %s instead of %s: %s moved", run.URL, run.Commit, p.Commit, p.Branch),
				c.Forge.Cancel(ctx, id))
		}
		if !announced {
			c.Log("publishing: %s", run.URL)
			announced = true
		}
		if run.Status == "completed" {
			if run.Conclusion != "success" {
				return fmt.Errorf("the publish workflow ended with %s: %s", run.Conclusion, run.URL)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the publish workflow didn't finish in %s: %s", c.Timeout, run.URL)
		case <-time.After(c.Interval):
		}
	}
}
