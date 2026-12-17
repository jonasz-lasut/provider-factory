package examples

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/impact"
	"github.com/jonasz-lasut/provider-factory/internal/profile"
)

// Selection says how to test a change.
type Selection struct {
	// Runs are the lists of examples to start, one comment per run. Examples that
	// define the same object are in different runs.
	Runs [][]string `json:"runs,omitempty"`
	// Untested are the changed resources that a maintainer has to look at.
	Untested []Untested `json:"untested,omitempty"`
}

// Untested is a changed resource without a test.
type Untested struct {
	Resource string `json:"resource"`
	Example  string `json:"example,omitempty"`
	Reason   string `json:"reason"`
}

// Comments are the comments that start the runs.
func (s Selection) Comments() []string {
	var comments []string
	for _, run := range s.Runs {
		comments = append(comments, fmt.Sprintf("/test-examples=%q", strings.Join(run, ",")))
	}
	return comments
}

const manualIntervention = "upjet.upbound.io/manual-intervention"

type object struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Metadata   struct {
		Name        string            `json:"name"`
		Namespace   string            `json:"namespace"`
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
	Spec struct {
		ForProvider map[string]any `json:"forProvider"`
	} `json:"spec"`
}

// resource names a kind like the release notes do: Kind.group, with the first
// label of the API group.
func (o object) resource() string {
	group, _, _ := strings.Cut(o.APIVersion, ".")
	return o.Kind + "." + group
}

type example struct {
	path    string
	objects []object
}

var (
	separator = regexp.MustCompile(`(?m)^---\s*$`)
	// Upjet writes one file with the reconciler settings per kind. It changes
	// when a setting such as late initialization changes, which no CRD shows.
	generated = regexp.MustCompile(`^apis/.*_terraformed\.go$`)
	receiver  = regexp.MustCompile(`func \(\w+ \*(\w+)\) GetTerraformResourceType\(\)`)
)

// Select picks every example of the resources that changed between two commits.
// The denylist comes from the branch that the change goes to, so a change can't
// lift its own ban. Extra resources are tested as well, for changes that generated code
// doesn't show.
func Select(ctx context.Context, repo *git.Repo, p profile.Profile, base, head string, extra []string) (Selection, error) {
	var s Selection
	raw, err := repo.Show(ctx, p.Branch, DenylistPath)
	if err != nil {
		return s, err
	}
	denied, err := ParseDenylist(raw)
	if err != nil {
		return s, err
	}
	all, err := load(ctx, repo, head)
	if err != nil {
		return s, err
	}
	files, err := repo.Changed(ctx, base, head)
	if err != nil {
		return s, err
	}
	resources, err := changedResources(ctx, repo, p, base, head, files, all)
	if err != nil {
		return s, err
	}
	for _, r := range extra {
		if !slices.Contains(resources, r) {
			resources = append(resources, r)
		}
	}
	slices.Sort(resources)

	var chosen []example
	for _, r := range resources {
		allowed, blocked := false, []Untested{}
		for _, e := range all {
			if e.objects[0].resource() != r {
				continue
			}
			reason, ok := denied.Reason(e.path)
			if ok {
				reason = "denylist: " + reason
			} else if reason, ok = e.manual(); ok {
				reason = "manual intervention: " + reason
			}
			if ok {
				blocked = append(blocked, Untested{Resource: r, Example: e.path, Reason: reason})
				continue
			}
			allowed = true
			chosen = append(chosen, e)
		}
		if !allowed && len(blocked) == 0 {
			s.Untested = append(s.Untested, Untested{Resource: r, Reason: "there's no example for it"})
		}
		for _, u := range blocked {
			// Another example covers the resource, unless this one changed itself.
			if !allowed || slices.ContainsFunc(files, func(f git.File) bool { return f.Path == u.Example }) {
				s.Untested = append(s.Untested, u)
			}
		}
	}
	s.Runs = runs(chosen)
	return s, nil
}

// load reads the cluster-scoped examples. The namespaced ones are the same apart
// from the scope.
func load(ctx context.Context, repo *git.Repo, commit string) ([]example, error) {
	paths, err := repo.Files(ctx, commit, "examples")
	if err != nil {
		return nil, err
	}
	var all []example
	for _, file := range paths {
		if path.Ext(file) != ".yaml" || strings.HasPrefix(file, "examples/namespaced/") {
			continue
		}
		raw, err := repo.Show(ctx, commit, file)
		if err != nil {
			return nil, err
		}
		e := example{path: file}
		for _, document := range separator.Split(raw, -1) {
			var o object
			if err := yaml.Unmarshal([]byte(document), &o); err != nil {
				return nil, fmt.Errorf("cannot parse %s: %w", file, err)
			}
			if o.Kind != "" {
				e.objects = append(e.objects, o)
			}
		}
		if len(e.objects) > 0 {
			all = append(all, e)
		}
	}
	return all, nil
}

// manual reports whether any object of the example needs a person. uptest skips
// only that object and tests the rest, which looks like a pass.
func (e example) manual() (string, bool) {
	for _, o := range e.objects {
		if reason, ok := o.Metadata.Annotations[manualIntervention]; ok {
			return strings.Join(strings.Fields(reason), " "), true
		}
	}
	return "", false
}

func changedResources(ctx context.Context, repo *git.Repo, p profile.Profile, base, head string, files []git.File, all []example) ([]string, error) {
	var resources []string
	add := func(r string) {
		if !slices.Contains(resources, r) {
			resources = append(resources, r)
		}
	}
	changes, err := impact.Assess(ctx, repo, p, base, head)
	if err != nil {
		return nil, err
	}
	for _, c := range changes.CRDs {
		// A removed kind can't be tested.
		if c.Breaking && c.Path == "" && c.Version == "" {
			continue
		}
		group, _, _ := strings.Cut(c.Group, ".")
		add(c.Kind + "." + group)
	}
	for _, f := range files {
		if f.Status == "D" {
			continue
		}
		if i := slices.IndexFunc(all, func(e example) bool { return e.path == f.Path }); i >= 0 && managed(all[i].objects[0]) {
			add(all[i].objects[0].resource())
		}
		if generated.MatchString(f.Path) {
			source, err := repo.Show(ctx, head, f.Path)
			if err != nil {
				return nil, err
			}
			if m := receiver.FindStringSubmatch(source); m != nil {
				add(m[1] + "." + path.Base(path.Dir(path.Dir(f.Path))))
			}
		}
	}
	return resources, nil
}

func managed(o object) bool { return o.Spec.ForProvider != nil }

// runs puts the examples into as few runs as possible. All files of one run are
// applied together, so no two of them may define the same object.
func runs(chosen []example) [][]string {
	var result [][]string
	var taken []map[string]bool
	for _, e := range chosen {
		keys := e.keys()
		i := slices.IndexFunc(taken, func(used map[string]bool) bool {
			return !slices.ContainsFunc(keys, func(k string) bool { return used[k] })
		})
		if i < 0 {
			i = len(result)
			result, taken = append(result, nil), append(taken, map[string]bool{})
		}
		result[i] = append(result[i], e.path)
		for _, k := range keys {
			taken[i][k] = true
		}
	}
	return result
}

// keys identifies the objects of an example in the cluster and in the API. A
// value with a placeholder is different in every run.
func (e example) keys() []string {
	var keys []string
	for _, o := range e.objects {
		name, _ := o.Spec.ForProvider["name"].(string)
		for what, value := range map[string]string{
			"object":   o.Metadata.Namespace + "/" + o.Metadata.Name,
			"external": o.Metadata.Annotations["crossplane.io/external-name"],
			"api":      name,
		} {
			if value != "" && !strings.Contains(value, "${") {
				keys = append(keys, what+" "+o.resource()+" "+value)
			}
		}
	}
	return keys
}
