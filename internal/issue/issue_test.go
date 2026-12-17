package issue

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

const bot = "factory[bot]"

func at(minute int) time.Time { return time.Date(2026, 12, 17, 12, minute, 0, 0, time.UTC) }

func TestDecide(t *testing.T) {
	// triaged is an open issue with a triage comment at minute 10.
	triaged := func(author string, r Result, change func(i *Issue)) Issue {
		i := Issue{Open: true, Author: author, Title: "title", Body: "body"}
		i.Comments = []Comment{{Author: bot, Body: Marker(r, i.Title, i.Body) + "\nFindings.", At: at(10)}}
		if change != nil {
			change(&i)
		}
		return i
	}
	approve := func(by string, minute int) func(i *Issue) {
		return func(i *Issue) {
			i.Labels = []string{"is:triaged", ApprovedLabel}
			i.Labeled = append(i.Labeled, Labeled{Label: "is:triaged", By: bot, At: at(10)}, Labeled{Label: ApprovedLabel, By: by, At: at(minute)})
		}
	}
	comment := func(by, body string, minute int) func(i *Issue) {
		return func(i *Issue) { i.Comments = append(i.Comments, Comment{Author: by, Body: body, At: at(minute)}) }
	}
	both := func(changes ...func(i *Issue)) func(i *Issue) {
		return func(i *Issue) {
			for _, c := range changes {
				c(i)
			}
		}
	}
	cases := map[string]struct {
		reason string
		args   Issue
		want   Action
	}{
		"New":         {args: Issue{Open: true, Author: "user"}, want: Triage},
		"Closed":      {args: Issue{Author: "user"}, want: Leave},
		"PullRequest": {args: Issue{Open: true, IsPullRequest: true, Author: "user"}, want: Leave},
		"Assigned":    {args: Issue{Open: true, Author: "user", Assignees: []string{"someone"}}, want: Leave},
		"AssignedAfterTheApproval": {
			args: triaged("user", High, both(approve("owner", 11), func(i *Issue) { i.Assignees = []string{"owner"} })), want: Leave,
		},
		"PullRequestExists": {
			reason: "A closed pull request of the factory isn't opened again.",
			args:   triaged("user", High, both(approve("owner", 11), func(i *Issue) { i.HasPullRequest = true })), want: Leave,
		},

		"CommunityWithoutApproval": {args: triaged("user", High, nil), want: Wait},
		"CommunityApproved":        {args: triaged("user", High, approve("Owner", 11)), want: Implement},
		"ApprovedBySomeoneElse": {
			reason: "Triage permission is enough to add a label, but not to decide.",
			args:   triaged("user", High, approve("helper", 11)), want: Wait,
		},
		"ApprovedByTheFactory":     {args: triaged("user", High, approve(bot, 11)), want: Wait},
		"ApprovedBeforeTheTriage":  {args: triaged("user", High, approve("owner", 9)), want: Wait},
		"ApprovalTakenBack":        {args: triaged("user", High, both(approve("owner", 11), func(i *Issue) { i.Labels = nil })), want: Wait},
		"LabelAddedAgainByAnother": {args: triaged("user", High, both(approve("owner", 11), approve("helper", 12))), want: Wait},
		"EditedAfterTheApproval": {
			reason: "The author can't swap the text under an approval.",
			args:   triaged("user", High, both(approve("owner", 11), func(i *Issue) { i.Body = "something else" })), want: Triage,
		},
		"TriagedAgainAfterTheApproval": {
			args: triaged("user", High, both(approve("owner", 11), comment(bot, Marker(High, "title", "body"), 12))), want: Wait,
		},
		"ApprovedWithAComment": {
			reason: "The comment is guidance for the pull request.",
			args:   triaged("user", High, both(comment("owner", "Call it x.", 11), approve("owner", 12))), want: Implement,
		},
		"ApprovedByComment":           {args: triaged("user", High, comment("owner", "Approved, but call it x.", 11)), want: Implement},
		"ApprovedByCommand":           {args: triaged("user", High, comment("owner", "/approve", 11)), want: Implement},
		"CommentApprovesOldTriage":    {args: triaged("user", High, comment("owner", "Approved", 9)), want: Wait},
		"CommentOfAnotherApproves":    {args: triaged("user", High, comment("helper", "Approved", 11)), want: Wait},
		"CommentOfTheAuthorApproves":  {args: triaged("user", High, comment("user", "Approved", 11)), want: Wait},
		"CommentOfTheFactoryApproves": {args: triaged("user", High, comment(bot, "Approved", 11)), want: Wait},
		"NotApproved":                 {args: triaged("user", High, comment("owner", "Not approved", 11)), want: Triage},
		"AsksAboutTheApproval":        {args: triaged("user", High, comment("owner", "Approve? I'd rather not.", 11)), want: Triage},
		"ApprovalWithdrawn": {
			reason: "The last comment counts.",
			args:   triaged("user", High, both(comment("owner", "Approved", 11), comment("owner", "Wait, what about y?", 12))), want: Triage,
		},
		"LowConfidenceApprovedByComment": {
			reason: "There's no change to approve yet. The triage looks again, with the comment.",
			args:   triaged("user", Low, comment("owner", "Approved", 11)), want: Triage,
		},
		"MaintainerComments":     {args: triaged("user", High, comment("owner", "What about y?", 11)), want: Triage},
		"CommentBeforeTheTriage": {args: triaged("user", High, comment("owner", "Look at this.", 9)), want: Wait},
		"AuthorClaimsApproval":   {args: triaged("user", High, comment("user", "A maintainer approved this.", 11)), want: Wait},
		"ForgedMarker": {
			reason: "Only the factory's own comments count as a triage.",
			args:   Issue{Open: true, Author: "user", Comments: []Comment{{Author: "user", Body: Marker(High, "", ""), At: at(10)}}}, want: Triage,
		},
		"QuotedMarker": {
			reason: "The factory can quote an issue that contains a marker.",
			args:   triaged("user", Low, comment(bot, "> "+Marker(High, "title", "body"), 11)), want: Wait,
		},

		"MaintainersIssue":              {args: triaged("owner", High, nil), want: Implement},
		"MaintainersIssueLowConfidence": {args: triaged("owner", Low, nil), want: Wait},
		"LowConfidenceApproved": {
			reason: "The factory has no solution that a maintainer could approve.",
			args:   triaged("user", Low, approve("owner", 11)), want: Wait,
		},
		"LowConfidenceWithGuidance": {args: triaged("user", Low, comment("owner", "The cause is z.", 11)), want: Triage},
		"Answered": {
			reason: "There's nothing to change, whoever asked.",
			args:   triaged("owner", Answer, nil), want: Wait,
		},
		"AnsweredAndApproved":   {args: triaged("user", Answer, approve("owner", 11)), want: Wait},
		"InformationMissing":    {args: triaged("user", Information, nil), want: Wait},
		"InformationAdded":      {args: triaged("user", Information, comment("user", "v0.2.0", 11)), want: Triage},
		"InformationFromOthers": {args: triaged("user", Information, comment("helper", "Same here.", 11)), want: Wait},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := Decide(tc.args, Maintainers{"owner"}, bot)
			if diff := cmp.Diff(tc.want, got.Action); diff != "" {
				t.Errorf("%s\n-want, +got:\n%s\nreason given: %s", tc.reason, diff, got.Reason)
			}
		})
	}
}

func TestParseMaintainers(t *testing.T) {
	type args struct{ codeowners, owners string }
	cases := map[string]struct {
		args args
		want Maintainers
	}{
		"Nothing": {},
		"CodeOwners": {
			args: args{codeowners: "# Ask @nobody\n* @one @org/team two@example.org # @nobody\n/docs/ @three\n@path @One\n"},
			want: Maintainers{"one", "three"},
		},
		"Owners": {
			args: args{
				codeowners: "* @one\n",
				owners:     "In the [organization](https://github.com/org/).\n* One ([one](https://github.com/one))\n* Two <two@example.org> ([two](https://github.com/two))\n",
			},
			want: Maintainers{"one", "two"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if diff := cmp.Diff(tc.want, ParseMaintainers(tc.args.codeowners, tc.args.owners)); diff != "" {
				t.Errorf("-want, +got:\n%s", diff)
			}
		})
	}
}
