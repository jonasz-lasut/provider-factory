package forge

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-github/v93/github"
)

// client talks to a server that answers "METHOD /path" with a body, and 404 to
// everything else. It returns the requests that aren't GET.
func client(t *testing.T, answers map[string]string) (*GitHub, *[]string) {
	t.Helper()
	var writes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodGet {
			writes = append(writes, r.Method+" "+r.URL.Path+" "+strings.TrimSpace(string(body)))
		}
		w.Header().Set("Content-Type", "application/json")
		answer, ok := answers[r.Method+" "+r.URL.RequestURI()]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			answer = `{"message":"Not Found"}`
		}
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(server.Close)
	g, err := New("o", "r", "token", github.WithURLs(new(server.URL+"/"), new(server.URL+"/")))
	if err != nil {
		t.Fatal(err)
	}
	return g, &writes
}

func TestRead(t *testing.T) {
	g, _ := client(t, map[string]string{
		"GET /repos/o/r/git/ref/heads/main":                                   `{"object":{"type":"commit","sha":"c1"}}`,
		"GET /repos/o/r/git/ref/tags/light":                                   `{"object":{"type":"commit","sha":"c2"}}`,
		"GET /repos/o/r/git/ref/tags/annotated":                               `{"object":{"type":"tag","sha":"t1"}}`,
		"GET /repos/o/r/git/tags/t1":                                          `{"object":{"type":"commit","sha":"c3"}}`,
		"GET /repos/o/r/releases/tags/v1":                                     `{"tag_name":"v1"}`,
		"GET /repos/o/r/releases?per_page=100":                                `[{"tag_name":"v3","draft":true},{"tag_name":"v2-rc.1","prerelease":true},{"tag_name":"v1"}]`,
		"GET /repos/o/r/commits/c1/pulls":                                     `[{"number":1,"html_url":"u1"},{"number":2,"html_url":"u2","merged_at":"2026-12-17T10:00:00Z"}]`,
		"GET /repos/o/r/commits/c2/pulls":                                     `[]`,
		"GET /repos/o/r/actions/runs/7":                                       `{"id":7,"head_sha":"c1","status":"completed","conclusion":"success","html_url":"u"}`,
		"GET /repos/o/r/actions/workflows/ci.yml/runs?head_sha=c1&per_page=1": `{"workflow_runs":[{"id":7,"head_sha":"c1","status":"in_progress"}]}`,
		"GET /repos/o/r/actions/workflows/ci.yml/runs?head_sha=c2&per_page=1": `{"workflow_runs":[]}`,
	})
	ctx := t.Context()
	cases := map[string]struct {
		read func() (any, error)
		want any
	}{
		"Branch":         {read: func() (any, error) { return g.Branch(ctx, "main") }, want: "c1"},
		"MissingBranch":  {read: func() (any, error) { return g.Branch(ctx, "other") }, want: ""},
		"LightTag":       {read: func() (any, error) { return g.Tag(ctx, "light") }, want: "c2"},
		"AnnotatedTag":   {read: func() (any, error) { return g.Tag(ctx, "annotated") }, want: "c3"},
		"MissingTag":     {read: func() (any, error) { return g.Tag(ctx, "other") }, want: ""},
		"Release":        {read: func() (any, error) { return g.HasRelease(ctx, "v1") }, want: true},
		"MissingRelease": {read: func() (any, error) { return g.HasRelease(ctx, "v9") }, want: false},
		"Releases":       {read: func() (any, error) { return g.Releases(ctx) }, want: []string{"v1"}},
		"Run":            {read: func() (any, error) { return g.Run(ctx, 7) }, want: Run{ID: 7, Commit: "c1", Status: "completed", Conclusion: "success", URL: "u"}},
		"LatestRun":      {read: func() (any, error) { r, _, err := g.LatestRun(ctx, "ci.yml", "c1"); return r, err }, want: Run{ID: 7, Commit: "c1", Status: "in_progress"}},
		"PullRequest":    {read: func() (any, error) { return g.PullRequestOf(ctx, "c1") }, want: PullRequest{Number: 2, URL: "u2"}},
		"PushedDirectly": {read: func() (any, error) { return g.PullRequestOf(ctx, "c2") }, want: PullRequest{}},
		"NoRun":          {read: func() (any, error) { _, ok, err := g.LatestRun(ctx, "ci.yml", "c2"); return ok, err }, want: false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := tc.read()
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("-want, +got:\n%s", diff)
			}
		})
	}
}

func TestWrite(t *testing.T) {
	answers := map[string]string{
		"POST /repos/o/r/git/refs":                                `{}`,
		"PATCH /repos/o/r/git/refs/heads/release-0.1":             `{}`,
		"POST /repos/o/r/git/tags":                                `{"sha":"t1"}`,
		"POST /repos/o/r/releases/generate-notes":                 `{"body":"b"}`,
		"POST /repos/o/r/releases":                                `{}`,
		"POST /repos/o/r/actions/workflows/p.yml/dispatches":      `{"workflow_run_id":7}`,
		"POST /repos/o/r/actions/workflows/silent.yml/dispatches": `{}`,
	}
	type want struct {
		Writes []string
		Err    bool
	}
	cases := map[string]struct {
		write func(g *GitHub) error
		want  want
	}{
		"FastForwardIsNeverForced": {
			write: func(g *GitHub) error { return g.FastForward(t.Context(), "release-0.1", "c1") },
			want:  want{Writes: []string{`PATCH /repos/o/r/git/refs/heads/release-0.1 {"sha":"c1","force":false}`}},
		},
		"AnnotatedTag": {
			write: func(g *GitHub) error { return g.CreateTag(t.Context(), "v1", "c1", "m") },
			want: want{Writes: []string{
				`POST /repos/o/r/git/tags {"tag":"v1","message":"m","object":"c1","type":"commit"}`,
				`POST /repos/o/r/git/refs {"ref":"refs/tags/v1","sha":"t1"}`,
			}},
		},
		"NightlyIsNeverLatest": {
			write: func(g *GitHub) error { return g.CreateRelease(t.Context(), "v1", "b", true) },
			want:  want{Writes: []string{`POST /repos/o/r/releases {"tag_name":"v1","name":"v1","body":"b","prerelease":true,"make_latest":"false"}`}},
		},
		"Dispatch": {
			write: func(g *GitHub) error {
				_, err := g.Dispatch(t.Context(), "p.yml", "main", map[string]any{"version": "v1"})
				return err
			},
			want: want{Writes: []string{`POST /repos/o/r/actions/workflows/p.yml/dispatches {"ref":"main","inputs":{"version":"v1"},"return_run_details":true}`}},
		},
		"NotesOfATagThatDoesNotExistYet": {
			write: func(g *GitHub) error { _, err := g.PullRequestNotes(t.Context(), "v2", "v1", "c1"); return err },
			want:  want{Writes: []string{`POST /repos/o/r/releases/generate-notes {"tag_name":"v2","previous_tag_name":"v1","target_commitish":"c1"}`}},
		},
		"DispatchWithoutARun": {
			write: func(g *GitHub) error { _, err := g.Dispatch(t.Context(), "silent.yml", "main", nil); return err },
			want:  want{Err: true, Writes: []string{`POST /repos/o/r/actions/workflows/silent.yml/dispatches {"ref":"main","return_run_details":true}`}},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			g, writes := client(t, answers)
			err := tc.write(g)
			if diff := cmp.Diff(tc.want, want{Writes: *writes, Err: err != nil}); diff != "" {
				t.Errorf("-want, +got:\n%s\n%v", diff, err)
			}
		})
	}
}
