package notes

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// The knowledge base is part of the program: a note that doesn't parse would
// stop a worker.
func TestKnowledgeBase(t *testing.T) {
	own, err := filepath.Glob("../../providers/*/knowledge")
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range []string{"bump", "triage", "config", "e2e", "release", "renovate", "review"} {
		t.Run(task, func(t *testing.T) {
			all, err := Load(task, append([]string{"../../knowledge/shared"}, own...)...)
			if err != nil {
				t.Fatal(err)
			}
			if len(all) == 0 {
				t.Errorf("no note has the tag task/%s", task)
			}
		})
	}
}

func TestParse(t *testing.T) {
	type want struct {
		Note Note
		Err  bool
	}
	cases := map[string]struct {
		args string
		want want
	}{
		"Note": {
			args: "---\ndescription: d\ntags: [task/bump]\nverified: 2026-12-17\n---\n\nText.\n\n---\n\nMore.\n",
			want: want{Note: Note{Description: "d", Tags: []string{"task/bump"}, Verified: "2026-12-17", Body: "Text.\n\n---\n\nMore."}},
		},
		"NoFrontMatter": {args: "Text.\n", want: want{Err: true}},
		"NoEnd":         {args: "---\ndescription: d\n", want: want{Err: true}},
		"NoTags":        {args: "---\ndescription: d\nverified: 2026-12-17\n---\nText.\n", want: want{Err: true}},
		"FixedBug": {
			args: "---\ndescription: d\ntags: [a]\nverified: 2026-12-17\nissue: i\nstatus: fixed\nfixedBy: 760f17e7ad3176bd1a1d4ee02a8d2ffb5a5b4ba3\n---\nText.\n",
			want: want{Note: Note{Description: "d", Tags: []string{"a"}, Verified: "2026-12-17", Issue: "i", Status: Fixed, FixedBy: "760f17e7ad3176bd1a1d4ee02a8d2ffb5a5b4ba3", Body: "Text."}},
		},
		"FixedWithoutCommit": {args: "---\ndescription: d\ntags: [a]\nverified: 2026-12-17\nissue: i\nstatus: fixed\n---\nText.\n", want: want{Err: true}},
		"OpenWithCommit":     {args: "---\ndescription: d\ntags: [a]\nverified: 2026-12-17\nissue: i\nstatus: open\nfixedBy: 760f17e7ad3176bd1a1d4ee02a8d2ffb5a5b4ba3\n---\nText.\n", want: want{Err: true}},
		"UnknownStatus":      {args: "---\ndescription: d\ntags: [a]\nverified: 2026-12-17\nissue: i\nstatus: done\n---\nText.\n", want: want{Err: true}},
		"UnknownField":       {args: "---\ndescription: d\ntags: [a]\nverified: 2026-12-17\ntag: b\n---\nText.\n", want: want{Err: true}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			n, err := parse([]byte(tc.args))
			if err != nil {
				n = Note{}
			}
			if diff := cmp.Diff(tc.want, want{Note: n, Err: err != nil}); diff != "" {
				t.Errorf("-want, +got:\n%s\nerror: %v", diff, err)
			}
		})
	}
}
