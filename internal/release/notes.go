package release

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jonasz-lasut/provider-factory/internal/crd"
)

// maxRows keeps the notes of a large bump readable, and below GitHub's limit.
const maxRows = 60

// Notes writes the release notes that follow from the plan.
func Notes(p Plan, repository, pkg, pullRequests string) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	switch p.Channel {
	case Nightly:
		next, _, _ := strings.Cut(p.Version, "-")
		line("Nightly build on the way to %s. It isn't meant for production.", next)
	case Patch:
		line("Patch release with fixes only.")
	default:
		line("Minor release.")
	}
	if p.Channel != Patch && p.Notes.Since != "" {
		line("")
		line("These notes cover every change since %s.", p.Notes.Since)
	}
	if p.Previous != "" && p.Previous != p.Notes.Since {
		line("")
		line("[Changes since %s only](%s/compare/%s...%s)", p.Previous, repository, p.Previous, p.Version)
	}
	if bump := p.Notes.Impact.TerraformProvider; bump != nil {
		line("")
		line("The Terraform provider is updated from v%s to v%s.", bump.From, bump.To)
	}
	line("")
	line("```yaml\napiVersion: pkg.crossplane.io/v1\nkind: Provider\nmetadata:\n  name: %s\nspec:\n  package: %s:%s\n```",
		pkg[strings.LastIndex(pkg, "/")+1:], pkg, p.Version)

	breaking := p.Notes.Impact.Breaking()
	if len(breaking) > 0 {
		line("")
		line("## Before you upgrade")
		line("")
		line("> [!CAUTION]")
		line("> This release changes existing API versions in place. Objects of these kinds that were stored in the old shape may have to be converted.")
		line("")
		table(line, breaking)
	}
	if others := slices.DeleteFunc(slices.Clone(p.Notes.Impact.CRDs), func(c crd.Change) bool { return c.Breaking }); len(others) > 0 {
		line("")
		line("## API changes")
		line("")
		table(line, others)
	}
	if pullRequests = strings.TrimSpace(pullRequests); pullRequests != "" {
		line("")
		line("%s", pullRequests)
	}
	return b.String()
}

type row struct{ kind, field, summary string }

var places = []struct{ prefix, name string }{
	{"spec.forProvider.", "spec"}, {"spec.initProvider.", "spec"}, {"status.atProvider.", "status"},
}

// table writes one row per field. Both scopes of a kind have the same fields,
// and a field is usually in the spec as well as in the status.
func table(line func(string, ...any), changes []crd.Change) {
	var rows []row
	found := map[row][]string{}
	for _, c := range changes {
		r, in := row{kind: c.Kind, field: c.Path, summary: c.Summary}, ""
		for _, p := range places {
			if rest, ok := strings.CutPrefix(c.Path, p.prefix); ok {
				r.field, in = rest, p.name
			}
		}
		if _, ok := found[r]; !ok {
			rows = append(rows, r)
			found[r] = nil
		}
		if in != "" && !slices.Contains(found[r], in) {
			found[r] = append(found[r], in)
		}
	}
	line("| Kind | Field | In | Change |")
	line("| --- | --- | --- | --- |")
	for i, r := range rows {
		if i == maxRows {
			line("")
			line("%d more changes aren't listed.", len(rows)-maxRows)
			return
		}
		field := ""
		if r.field != "" {
			field = "`" + r.field + "`"
		}
		line("| `%s` | %s | %s | %s |", r.kind, field, strings.Join(found[r], ", "), r.summary)
	}
}
