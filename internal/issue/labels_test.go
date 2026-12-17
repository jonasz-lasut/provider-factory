package issue

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestLabels(t *testing.T) {
	type args struct {
		author   string
		labels   []string
		findings Findings
	}
	type want struct{ Add, Remove []string }
	cases := map[string]struct {
		reason string
		args   args
		want   want
	}{
		"Bug": {
			args: args{labels: []string{needsTriage}, findings: Findings{Result: High, Kind: Bug}},
			want: want{Add: []string{isTriaged, "bug"}, Remove: []string{needsTriage}},
		},
		"GoodFirstIssue": {
			args: args{findings: Findings{Result: High, Kind: Documentation, GoodFirstIssue: true}},
			want: want{Add: []string{isTriaged, "documentation", "good first issue"}},
		},
		"GoodFirstIssueOfAMaintainer": {
			reason: "The factory opens the pull request itself.",
			args:   args{author: "owner", findings: Findings{Result: High, Kind: Bug, GoodFirstIssue: true}},
			want:   want{Add: []string{isTriaged, "bug"}},
		},
		"LowConfidence": {
			reason: "Without a clear solution it's nothing for a newcomer.",
			args:   args{findings: Findings{Result: Low, Kind: Bug, GoodFirstIssue: true}},
			want:   want{Add: []string{isTriaged, "bug", "needs:maintainer-intervention"}},
		},
		"InformationMissing": {
			args: args{labels: []string{needsTriage, "bug"}, findings: Findings{Result: Information, Kind: Bug}},
			want: want{Add: []string{needsInformation}, Remove: []string{needsTriage}},
		},
		"InformationAdded": {
			args: args{labels: []string{needsInformation, "bug"}, findings: Findings{Result: High, Kind: Bug}},
			want: want{Add: []string{isTriaged}, Remove: []string{needsInformation}},
		},
		"KindSetByAPerson": {
			args: args{labels: []string{"enhancement"}, findings: Findings{Result: High, Kind: Bug}},
			want: want{Add: []string{isTriaged}},
		},
		"BlockedNewResource": {
			args: args{findings: Findings{Result: Low, Kind: Enhancement, NewResource: true, Blocked: true}},
			want: want{Add: []string{isTriaged, "enhancement", "info:new-resource", "is:blocked", "needs:maintainer-intervention"}},
		},
		"Answer": {
			args: args{findings: Findings{Result: Answer, Kind: Question}},
			want: want{Add: []string{isTriaged, "question"}},
		},
		"TriagedAgain": {
			reason: "The old approval is removed, so that a maintainer can add it again with one click.",
			args:   args{labels: []string{isTriaged, "bug", ApprovedLabel}, findings: Findings{Result: High, Kind: Bug}},
			want:   want{Remove: []string{ApprovedLabel}},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			add, remove := Labels(Issue{Author: tc.args.author, Labels: tc.args.labels}, tc.args.findings, Maintainers{"owner"})
			if diff := cmp.Diff(tc.want, want{Add: add, Remove: remove}); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s", tc.reason, diff)
			}
		})
	}
}
