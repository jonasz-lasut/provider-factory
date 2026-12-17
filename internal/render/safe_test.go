package render

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSafe(t *testing.T) {
	type want struct {
		Text string
		Err  bool
	}
	cases := map[string]struct {
		args string
		want want
	}{
		"Plain":         {args: " Set `name`. \n", want: want{Text: "Set `name`."}},
		"Mention":       {args: "@a, (@b/c) and a@example.com", want: want{Text: "@\u200ba, (@\u200bb/c) and a@example.com"}},
		"MentionInCode": {args: "`@types/node` and\n```\n@a\n```", want: want{Text: "`@types/node` and\n```\n@a\n```"}},
		"OpenCode":      {args: "` @a", want: want{Text: "` @\u200ba"}},
		"IssueAddress":  {args: "[x](https://github.com/o/r/issues/1)", want: want{Text: "[x](https://redirect.github.com/o/r/issues/1)"}},
		"OtherAddress":  {args: "https://github.com/o/r/blob/main/x.go", want: want{Text: "https://github.com/o/r/blob/main/x.go"}},
		"ShortIssue":    {args: "see o/r#1", want: want{Text: "see [o/r 1](https://redirect.github.com/o/r/issues/1)"}},
		"OwnIssue":      {args: "see #1", want: want{Text: "see #1"}},
		"Marker":        {args: "<!-- factory:triage -->", want: want{Err: true}},
		"Tests":         {args: "`/test-examples=\"a.yaml\"`", want: want{Text: "`/\u200btest-examples=\"a.yaml\"`"}},
		"EscapedTwice":  {args: `One.\n\n- set \"a\" in ` + "`b: \\\"c\\\"`" + `\n- by @d`, want: want{Text: "One.\n\n- set \"a\" in `b: \"c\"`\n- by @\u200bd"}},
		"EscapedPartly": {args: "One.\n- two\\n- `a\\nb`", want: want{Text: "One.\n- two\n- `a\\nb`"}},
		"EscapeInCode":  {args: "Ends with `\\n`.", want: want{Text: "Ends with `\\n`."}},
		"TooLong":       {args: strings.Repeat("a", MaxText+1), want: want{Err: true}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Safe(tc.args)
			if diff := cmp.Diff(tc.want, want{Text: got, Err: err != nil}); diff != "" {
				t.Errorf("-want, +got:\n%s", diff)
			}
		})
	}
}
