// Package audit looks for what's easily forgotten when a resource or a field is
// added to a provider. No test fails for these, and most of them are breaking to
// fix after a release.
package audit

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/jonasz-lasut/provider-factory/internal/git"
	"github.com/jonasz-lasut/provider-factory/internal/schema"
)

// Finding is something to look at. It isn't necessarily wrong.
type Finding struct {
	Resource string `json:"resource"`
	Field    string `json:"field,omitempty"`
	Problem  string `json:"problem"`
}

const crdDirectory = "package/crds/"

// Run audits the fields that head has and base doesn't. An empty base audits
// every field of every kind.
func Run(ctx context.Context, repo *git.Repo, base, head string) ([]Finding, error) {
	paths, err := repo.Files(ctx, head, strings.TrimSuffix(crdDirectory, "/"))
	if err != nil {
		return nil, err
	}
	singletons, err := singletonLists(ctx, repo, head)
	if err != nil {
		return nil, err
	}
	terraform, err := terraformNames(ctx, repo, head)
	if err != nil {
		return nil, err
	}
	examples, err := exampleKinds(ctx, repo, head)
	if err != nil {
		return nil, err
	}

	var found []Finding
	for _, path := range paths {
		raw, err := repo.Show(ctx, head, path)
		if err != nil {
			return nil, err
		}
		kind, err := parse(raw)
		if err != nil {
			return nil, fmt.Errorf("cannot parse %s: %w", path, err)
		}
		if kind.fields == nil {
			continue // Not a managed resource.
		}
		var before definition
		if base != "" {
			raw, err := repo.Show(ctx, base, path)
			if err != nil {
				return nil, err
			}
			if before, err = parse(raw); err != nil {
				return nil, fmt.Errorf("cannot parse the old %s: %w", path, err)
			}
		}
		if before.fields == nil && !examples[kind.group+"/"+kind.name] {
			found = append(found, Finding{Resource: kind.resource(), Problem: "no example in the " + kind.scope() + " scope"})
		}
		lists := singletons[terraform[kind.scope()+"/"+kind.resource()]]
		for _, name := range slices.Sorted(maps.Keys(kind.fields)) {
			if _, ok := before.fields[name]; ok {
				continue
			}
			for _, problem := range kind.check(name, lists) {
				f := Finding{Resource: kind.resource(), Field: name, Problem: problem}
				if !slices.Contains(found, f) { // Both scopes have the same fields.
					found = append(found, f)
				}
			}
		}
	}
	slices.SortStableFunc(found, func(a, b Finding) int { return cmp.Compare(a.Resource, b.Resource) })
	return found, nil
}

type field struct {
	Type        string           `json:"type"`
	Description string           `json:"description"`
	Properties  map[string]field `json:"properties"`
	Items       *field           `json:"items"`
}

type definition struct {
	group, name string
	// fields are the fields below spec.forProvider by their path.
	fields map[string]field
}

func (d definition) resource() string {
	group, _, _ := strings.Cut(d.group, ".")
	return d.name + "." + group
}

func (d definition) scope() string {
	if strings.Contains(d.group, ".m.") {
		return "namespaced"
	}
	return "cluster"
}

func parse(raw string) (definition, error) {
	var crd struct {
		Spec struct {
			Group string `json:"group"`
			Names struct {
				Kind string `json:"kind"`
			} `json:"names"`
			Versions []struct {
				Storage bool `json:"storage"`
				Schema  struct {
					Root field `json:"openAPIV3Schema"`
				} `json:"schema"`
			} `json:"versions"`
		} `json:"spec"`
	}
	if err := yaml.Unmarshal([]byte(raw), &crd); err != nil {
		return definition{}, err
	}
	d := definition{group: crd.Spec.Group, name: crd.Spec.Names.Kind}
	for _, v := range crd.Spec.Versions {
		if provider, ok := v.Schema.Root.Properties["spec"].Properties["forProvider"]; ok && v.Storage {
			d.fields = map[string]field{}
			walk("", provider, d.fields)
		}
	}
	return d, nil
}

func walk(path string, parent field, all map[string]field) {
	for name, child := range parent.Properties {
		all[path+name] = child
		walk(path+name+".", child, all)
		if child.Items != nil {
			walk(path+name+".", *child.Items, all)
		}
	}
}

var (
	// An ID of another object. A plain "id" inside an object counts as well.
	identifier = regexp.MustCompile(`(^|\.)ids?$|(Id|ID|Ids|IDs|Arn|ARN|Arns|ARNs)$`)
	secret     = regexp.MustCompile(`(?i)(password|passphrase|secret|token|private_?key|api_?key|credentials?)$`)
	// Upjet generates these next to a field.
	companion = regexp.MustCompile(`(Refs?|Selector|SecretRef)(\.|$)`)
)

// check returns what's suspicious about one field.
func (d definition) check(path string, singletons map[string]bool) []string {
	f := d.fields[path]
	if companion.MatchString(path) {
		return nil
	}
	var problems []string
	text := f.Type == "string" || f.Type == "array" && f.Items != nil && f.Items.Type == "string"
	_, one := d.fields[path+"Ref"]
	_, many := d.fields[path+"Refs"]
	if text && identifier.MatchString(path) && !one && !many {
		problems = append(problems, "looks like the ID of another object, but has no reference")
	}
	if text && secret.MatchString(path) {
		problems = append(problems, "looks like a secret, but is stored in plain text")
	}
	if f.Type == "array" && singletons[normal(path)] {
		problems = append(problems, "holds at most one element in Terraform, but is a list")
	}
	if strings.Contains(f.Description, "<no value>") {
		problems = append(problems, "the description is missing")
	}
	return problems
}

// normal makes Terraform and CRD names comparable: both my_vpc.ip_id and
// myVpc.ipID become myvpc.ipid.
func normal(path string) string { return strings.ToLower(strings.ReplaceAll(path, "_", "")) }

// singletonLists finds the blocks with max_items 1 by resource.
func singletonLists(ctx context.Context, repo *git.Repo, commit string) (map[string]map[string]bool, error) {
	raw, err := repo.Show(ctx, commit, "config/schema.json")
	if err != nil || raw == "" {
		return nil, err
	}
	blocks, err := schema.SingletonLists([]byte(raw))
	if err != nil {
		return nil, fmt.Errorf("cannot parse config/schema.json: %w", err)
	}
	found := map[string]map[string]bool{}
	for resource, paths := range blocks {
		found[resource] = map[string]bool{}
		for _, p := range paths {
			found[resource][normal(p)] = true
		}
	}
	return found, nil
}

var (
	terraformed = regexp.MustCompile(`^apis/(cluster|namespaced)/([^/]+)/[^/]+/zz_[^/]+_terraformed\.go$`)
	typeName    = regexp.MustCompile(`func \(\w+ \*(\w+)\) GetTerraformResourceType\(\) string \{\s*return "([^"]+)"`)
)

// terraformNames maps "<scope>/<Kind>.<group>" to the Terraform resource.
func terraformNames(ctx context.Context, repo *git.Repo, commit string) (map[string]string, error) {
	files, err := repo.Files(ctx, commit, "apis")
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, file := range files {
		m := terraformed.FindStringSubmatch(file)
		if m == nil {
			continue
		}
		source, err := repo.Show(ctx, commit, file)
		if err != nil {
			return nil, err
		}
		for _, t := range typeName.FindAllStringSubmatch(source, -1) {
			names[m[1]+"/"+t[1]+"."+m[2]] = t[2]
		}
	}
	return names, nil
}

var (
	apiVersion = regexp.MustCompile(`(?m)^apiVersion:\s*["']?([^/\s"']+)/`)
	kindLine   = regexp.MustCompile(`(?m)^kind:\s*["']?(\w+)`)
	separator  = regexp.MustCompile(`(?m)^---\s*$`)
)

// exampleKinds lists the kinds that an example starts with, as "<group>/<Kind>".
func exampleKinds(ctx context.Context, repo *git.Repo, commit string) (map[string]bool, error) {
	files, err := repo.Files(ctx, commit, "examples")
	if err != nil {
		return nil, err
	}
	kinds := map[string]bool{}
	for _, file := range files {
		if !strings.HasSuffix(file, ".yaml") {
			continue
		}
		raw, err := repo.Show(ctx, commit, file)
		if err != nil {
			return nil, err
		}
		for _, document := range separator.Split(raw, -1) {
			group, kind := apiVersion.FindStringSubmatch(document), kindLine.FindStringSubmatch(document)
			if group != nil && kind != nil {
				kinds[group[1]+"/"+kind[1]] = true
				break
			}
		}
	}
	return kinds, nil
}
