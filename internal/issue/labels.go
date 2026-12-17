package issue

import "slices"

// Kind is what an issue is about. It's also the name of the label.
type Kind string

// Kinds of issues.
const (
	Bug           Kind = "bug"
	Enhancement   Kind = "enhancement"
	Documentation Kind = "documentation"
	Question      Kind = "question"
)

// Findings are the judgments of a triage that labels depend on.
type Findings struct {
	Result Result `json:"result"`
	Kind   Kind   `json:"kind"`
	// NewResource is set if the issue asks for a resource that the provider
	// doesn't have.
	NewResource bool `json:"newResource"`
	// Blocked is set if another project has to change first.
	Blocked bool `json:"blocked"`
	// GoodFirstIssue is set if a newcomer can solve it from the triage comment.
	GoodFirstIssue bool `json:"goodFirstIssue"`
}

const (
	needsTriage      = "needs:triage"
	needsInformation = "needs:information"
	isTriaged        = "is:triaged"
)

// Labels says which labels to add and to remove after a triage.
func Labels(i Issue, f Findings, maintainers Maintainers) (add, remove []string) {
	state := isTriaged
	if f.Result == Information {
		state = needsInformation
	}
	want := []string{state}
	// The triage states exclude each other. An approval was for the old findings.
	for _, l := range []string{needsTriage, needsInformation, isTriaged, ApprovedLabel} {
		if l != state && slices.Contains(i.Labels, l) {
			remove = append(remove, l)
		}
	}
	kinds := []string{string(Bug), string(Enhancement), string(Documentation), string(Question)}
	if f.Kind != "" && !slices.ContainsFunc(i.Labels, func(l string) bool { return slices.Contains(kinds, l) }) {
		want = append(want, string(f.Kind))
	}
	if f.NewResource {
		want = append(want, "info:new-resource")
	}
	if f.Blocked {
		want = append(want, "is:blocked")
	}
	if f.Result == Low {
		want = append(want, "needs:maintainer-intervention")
	}
	// The factory solves a maintainer's issue right away, so nobody should start on it.
	if f.GoodFirstIssue && f.Result == High && !f.Blocked && !maintainers.Has(i.Author) {
		want = append(want, "good first issue")
	}
	for _, l := range want {
		if !slices.Contains(i.Labels, l) {
			add = append(add, l)
		}
	}
	return add, remove
}
