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
	comment := func(by, body string, minute int) func(i *Issue) {
		return func(i *Issue) { i.Comments = append(i.Comments, Comment{Author: by, Body: body, At: at(minute)}) }
	}
	ask := func(by string, minute int) func(i *Issue) { return comment(by, Command, minute) }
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
		"AssignedAfterTheRequest": {
			args: triaged("user", High, both(ask("owner", 11), func(i *Issue) { i.Assignees = []string{"owner"} })), want: Leave,
		},
		"PullRequestExists": {
			reason: "A closed pull request of the factory isn't opened again.",
			args:   triaged("user", High, both(ask("owner", 11), func(i *Issue) { i.HasPullRequest = true })), want: Leave,
		},

		"NobodyAsked":            {args: triaged("user", High, nil), want: Wait},
		"NobodyAskedMaintainer":  {reason: "An issue of a maintainer is no request.", args: triaged("owner", High, nil), want: Wait},
		"Asked":                  {args: triaged("user", High, ask("Owner", 11)), want: Implement},
		"AskedOnOwnIssue":        {args: triaged("owner", High, ask("owner", 11)), want: Implement},
		"AskedWithGuidance":      {args: triaged("user", High, comment("owner", "/factory-implement but call it x", 11)), want: Implement},
		"AskedAtTheEnd":          {args: triaged("user", High, comment("owner", "Call it x.\r\n\r\n/factory-implement\r\n", 11)), want: Implement},
		"AskedBySomeoneElse":     {args: triaged("user", High, ask("helper", 11)), want: Wait},
		"AskedByTheAuthor":       {args: triaged("user", High, ask("user", 11)), want: Wait},
		"AskedByTheFactory":      {args: triaged("user", High, ask(bot, 11)), want: Wait},
		"AskedBeforeTheTriage":   {reason: "The text could have been another one.", args: triaged("user", High, ask("owner", 9)), want: Wait},
		"AskedWithoutATriage":    {args: Issue{Open: true, Author: "user", Comments: []Comment{{Author: "owner", Body: Command, At: at(1)}}}, want: Triage},
		"Quoted":                 {args: triaged("user", High, comment("owner", "> /factory-implement\n\nNot yet.", 11)), want: Triage},
		"InASentence":            {args: triaged("user", High, comment("owner", "Should I write /factory-implement here?", 11)), want: Triage},
		"AnotherCommand":         {args: triaged("user", High, comment("owner", "/factory-implementation", 11)), want: Triage},
		"ApprovalIsNoRequest":    {args: triaged("user", High, comment("owner", "Approved", 11)), want: Triage},
		"LabelIsNoRequest":       {reason: "Others can add labels.", args: triaged("user", High, func(i *Issue) { i.Labels = []string{"factory:approved"} }), want: Wait},
		"AskedWithLowConfidence": {reason: "A maintainer looked at it and decided.", args: triaged("user", Low, ask("owner", 11)), want: Implement},
		"AskedAfterAnAnswer":     {args: triaged("user", Answer, ask("owner", 11)), want: Implement},
		"EditedAfterTheRequest": {
			reason: "The author can't swap the text under a request.",
			args:   triaged("user", High, both(ask("owner", 11), func(i *Issue) { i.Body = "something else" })), want: Triage,
		},
		"TriagedAgainAfterTheRequest": {
			reason: "The factory gives up like this.",
			args:   triaged("user", High, both(ask("owner", 11), comment(bot, Marker(Low, "title", "body"), 12))), want: Wait,
		},
		"AskedAfterAComment":     {args: triaged("user", High, both(comment("owner", "Call it x.", 11), ask("owner", 12))), want: Implement},
		"TakenBack":              {reason: "The last comment counts.", args: triaged("user", High, both(ask("owner", 11), comment("owner", "Wait, what about y?", 12))), want: Triage},
		"OthersCantTakeBack":     {args: triaged("user", High, both(ask("owner", 11), comment("user", "Wait.", 12))), want: Implement},
		"MaintainerComments":     {args: triaged("user", High, comment("owner", "What about y?", 11)), want: Triage},
		"CommentBeforeTheTriage": {args: triaged("user", High, comment("owner", "Look at this.", 9)), want: Wait},
		"ForgedMarker": {
			reason: "Only the factory's own comments count as a triage.",
			args:   Issue{Open: true, Author: "user", Comments: []Comment{{Author: "user", Body: Marker(High, "", ""), At: at(10)}}}, want: Triage,
		},
		"QuotedMarker": {
			reason: "The factory can quote an issue that contains a marker.",
			args:   triaged("user", Low, comment(bot, "> "+Marker(High, "title", "body"), 11)), want: Wait,
		},

		"LowConfidenceWithGuidance": {args: triaged("user", Low, comment("owner", "The cause is z.", 11)), want: Triage},
		"Answered": {
			reason: "There's nothing to change, whoever asked.",
			args:   triaged("owner", Answer, nil), want: Wait,
		},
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
