package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/Atmanity/atmee-toolkit/cli/internal/api"
)

const revAvatar = "11111111-2222-4333-8444-666666666666"

const revListJSON = `{"currentRevision":7,"nextBefore":5,"items":[
 {"revision":7,"createdAt":"2026-12-01T10:00:00Z","source":"restore","via":"cli","restoredFrom":3,"note":"undo","actor":{"type":"user","label":"ada","userId":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"},"parts":["persona"],"changes":[{"path":"persona.greeting_prompt","before":"Yo","after":"Hello"}]},
 {"revision":6,"createdAt":"2026-11-30T10:00:00Z","source":"cli","actor":{"type":"api_key","label":"ci\u001b[31m key"},"parts":["persona","profile"],"changes":[
   {"path":"persona.greeting_prompt","before":"Hello","after":"Yo"},{"path":"profile.name","before":"A","after":"B"},{"path":"profile.tags","before":null,"after":["x"]}]},
 {"revision":5,"createdAt":"2026-11-29T10:00:00Z","source":"baseline","actor":{"type":"system","label":"Atmee"},"parts":[],"changes":[]}]}`

const revDetailJSON = `{"revision":3,"createdAt":"2026-11-28T10:00:00Z","source":"studio","actor":{"type":"user","label":"lin","formerMember":true},
 "parts":["persona","capture"],"changes":[{"path":"persona.greeting_prompt","before":null,"after":"` + "Hello there, this is a rather long greeting that will need to be cut short somewhere \\u001b[2J" + `"}],
 "engine":"v2","currentRevision":7,"snapshot":{"persona":{"greeting_prompt":"Hello"}},"currentSnapshot":{"persona":{"greeting_prompt":"Yo"}},
 "differsFromNow":["persona","capture","money"],
 "restorable":{"persona":{"ok":true,"instant":false},"capture":{"ok":true,"instant":true,"sameTake":true},"money":{"ok":false,"reason":"billing_settings"}}}`

const revRestoreJSON = `{"revision":8,"restoredFrom":3,"exact":false,"parts":["persona"],"takeReused":false,"rebuilding":["persona"]}`

// revServer answers the history routes like the API; refuse overrides the
// restore's answer, and off answers every history route as an unknown path.
type revServer struct {
	off     bool
	detail  string // the GET of revision 3, when not revDetailJSON
	status  int
	body    string
	sent    []map[string]any
	queries []string
}

func (s *revServer) start(t *testing.T) {
	t.Helper()
	isolate(t)
	t.Setenv("ATMEE_API_KEY", "sk_atmee_x")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if s.off {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"not_found","message":"Not Found"}`)
			return
		}
		base := "/v1/avatars/" + revAvatar + "/revisions"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == base:
			s.queries = append(s.queries, r.URL.RawQuery)
			_, _ = io.WriteString(w, revListJSON)
		case r.Method == http.MethodGet && r.URL.Path == base+"/3":
			if s.detail != "" {
				_, _ = io.WriteString(w, s.detail)
				return
			}
			_, _ = io.WriteString(w, revDetailJSON)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, base+"/"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"revision_not_found","message":"this avatar has no revision with that number"}`)
		case r.Method == http.MethodPost && r.URL.Path == base+"/3/restore":
			var b map[string]any
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &b)
			s.sent = append(s.sent, b)
			if s.status != 0 {
				w.WriteHeader(s.status)
				_, _ = io.WriteString(w, s.body)
				return
			}
			_, _ = io.WriteString(w, revRestoreJSON)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"avatar_not_found","message":"no such avatar"}`)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("ATMEE_BASE_URL", srv.URL)
}

func runRev(t *testing.T, stdin string, args ...string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Execute(args, &out, &errOut, strings.NewReader(stdin))
	return out.String(), errOut.String(), code
}

// The public atmee build has the revisions commands.
func TestAtmeeHasRevisionsCommand(t *testing.T) {
	isolate(t)
	if out, errOut, code := run(t, "", "avatars", "revisions", "--help"); code != 0 || !strings.Contains(out, "atmee avatars revisions [command]") || !strings.Contains(out, "restore") {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
}

func TestRevisionsList(t *testing.T) {
	s := &revServer{}
	s.start(t)
	out, errOut, code := runRev(t, "", "avatars", "revisions", "list", revAvatar, "--limit", "3", "--before", "9")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	if len(s.queries) != 1 || !strings.Contains(s.queries[0], "limit=3") || !strings.Contains(s.queries[0], "before=9") {
		t.Fatalf("query %v", s.queries)
	}
	for _, want := range []string{"restored from 3: undo", "API key ci", "Atmee", "history starts here",
		"persona.greeting_prompt, profile.name, +1 more", "--before 5", "restore · cli"} {
		if !strings.Contains(out, want) {
			t.Errorf("list lacks %q:\n%s", want, out)
		}
	}
	if !regexp.MustCompile(`(?m)^\*\s+7\s`).MatchString(out) {
		t.Errorf("* marks the current revision:\n%s", out)
	}
	if strings.ContainsRune(out, 0x1b) {
		t.Errorf("control characters reach the terminal: %q", out)
	}
	out, _, code = runRev(t, "", "avatars", "revisions", "list", revAvatar, "--json")
	if m := jsonOf(t, out); code != 0 || m["currentRevision"] != float64(7) || m["nextBefore"] != float64(5) {
		t.Fatalf("--json: %d %s", code, out)
	}
	if _, errOut, code := runRev(t, "", "avatars", "revisions", "list", revAvatar, "--limit", "0"); code != 2 || !strings.Contains(errOut, "1 to 100") {
		t.Fatalf("--limit 0: %d %s", code, errOut)
	}
	if _, errOut, code := runRev(t, "", "avatars", "revisions", "list"); code != 2 || !strings.Contains(errOut, "missing AVATAR_ID") {
		t.Fatalf("no avatar: %d %s", code, errOut)
	}
}

func TestRevisionsShow(t *testing.T) {
	(&revServer{}).start(t)
	out, errOut, code := runRev(t, "", "avatars", "revisions", "show", revAvatar, "3")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	for _, want := range []string{"Revision 3", "at 7 now", "lin (left)", "studio", "persona.greeting_prompt: (none) -> \"Hello there",
		"…", "Differs from now: persona, capture, money", "instant, the same take", "billing settings are never restored", "rebuilds"} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	if strings.ContainsRune(out, 0x1b) {
		t.Errorf("control characters reach the terminal: %q", out)
	}
	out, _, _ = runRev(t, "", "avatars", "revisions", "show", revAvatar, "3", "--json")
	if m := jsonOf(t, out); m["snapshot"] == nil || m["restorable"] == nil {
		t.Fatalf("--json: %s", out)
	}
	if _, errOut, code := runRev(t, "", "avatars", "revisions", "show", revAvatar, "4"); code != 1 || !strings.Contains(errOut, "has no revision 4") {
		t.Fatalf("missing revision: %d %s", code, errOut)
	}
	if _, errOut, code := runRev(t, "", "avatars", "revisions", "show", revAvatar, "x"); code != 2 || !strings.Contains(errOut, "not a revision number") {
		t.Fatalf("bad revision: %d %s", code, errOut)
	}
}

func TestRevisionsRestore(t *testing.T) {
	s := &revServer{}
	s.start(t)
	out, errOut, code := runRev(t, "", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "persona", "--note", "undo it", "--yes")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	if len(s.sent) != 1 {
		t.Fatalf("sent %v", s.sent)
	}
	b := s.sent[0]
	if parts, _ := b["parts"].([]any); len(parts) != 1 || parts[0] != "persona" || b["note"] != "undo it" || b["expectedRevision"] != float64(7) {
		t.Fatalf("body %v", b)
	}
	for _, want := range []string{"revision 8", "Rebuilding: persona", "restore " + revAvatar + " 7 --parts persona"} {
		if !strings.Contains(out, want) {
			t.Errorf("restore lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(errOut, "Restoring persona of revision 3") {
		t.Errorf("no plan on stderr: %s", errOut)
	}
	// --expected-revision wins over the one read; --json is the API's.
	out, _, code = runRev(t, "", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "all", "--expected-revision", "6", "--yes", "--json")
	if m := jsonOf(t, out); code != 0 || m["revision"] != float64(8) || s.sent[1]["expectedRevision"] != float64(6) {
		t.Fatalf("%d %s %v", code, out, s.sent[1])
	}
	// At a terminal, "y" goes on.
	atTerminal(t)
	if _, errOut, code := runRev(t, "y\n", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "capture"); code != 0 || len(s.sent) != 3 {
		t.Fatalf("confirmed: %d %s", code, errOut)
	}
	if _, _, code := runRev(t, "n\n", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "capture"); code != 2 || len(s.sent) != 3 {
		t.Fatalf("declined: %d, %d sent", code, len(s.sent))
	}
}

// Without a terminal and without --yes nothing is read or sent.
func TestRevisionsRestoreNeedsYesWithoutATerminal(t *testing.T) {
	s := &revServer{}
	s.start(t)
	_, errOut, code := runRev(t, "y\n", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "persona")
	if code != 2 || len(s.sent) != 0 || !strings.Contains(errOut, "--yes") {
		t.Fatalf("%d, %d sent: %s", code, len(s.sent), errOut)
	}
}

func TestRevisionsRestoreChecksParts(t *testing.T) {
	s := &revServer{}
	s.start(t)
	for parts, want := range map[string]string{
		"":              "--parts is required",
		"money":         "never restored",
		"persona,looks": `"looks" is not a part`,
		"all,persona":   "give it alone",
		",":             "--parts is required",
		",,,":           "--parts is required",
	} {
		_, errOut, code := runRev(t, "", "avatars", "revisions", "restore", revAvatar, "3", "--parts", parts, "--yes")
		if code != 2 || !strings.Contains(errOut, want) {
			t.Errorf("--parts %q: %d %s", parts, code, errOut)
		}
	}
	if _, errOut, code := runRev(t, "", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "all", "--note", strings.Repeat("é", 281), "--yes"); code != 2 || !strings.Contains(errOut, "280") {
		t.Errorf("long note: %d %s", code, errOut)
	}
	if len(s.sent) != 0 {
		t.Fatalf("sent %v", s.sent)
	}
}

func TestRevisionsErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   []string
	}{
		{"conflict", 409, `{"error":"revision_conflict","message":"the avatar changed"}`, []string{"changed since the revision you read", "revisions list " + revAvatar}},
		{"part", 422, `{"error":"part_not_restorable","message":"voice of a v2 avatar is restored together with the look, voice and preview line: restore capture"}`,
			[]string{"part_not_restorable", "restore capture", "revisions show " + revAvatar + " 3"}},
		{"public", 409, `{"error":"public_requirements_missing","message":"x","missing":["description","thumbnail"]}`, []string{"description, thumbnail"}},
		{"plan", 402, `{"error":"plan_required","message":"x"}`, []string{"no active plan"}},
		{"unavailable", 503, `{"error":"history_unavailable","message":"x"}`, []string{"not available yet"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := &revServer{status: c.status, body: c.body}
			s.start(t)
			_, errOut, code := runRev(t, "", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "persona", "--yes")
			if code != 1 {
				t.Fatalf("exit %d: %s", code, errOut)
			}
			for _, w := range c.want {
				if !strings.Contains(errOut, w) {
					t.Errorf("lacks %q: %s", w, errOut)
				}
			}
		})
	}
}

// A server with the history off answers its routes as unknown paths.
func TestRevisionsOff(t *testing.T) {
	(&revServer{off: true}).start(t)
	for _, args := range [][]string{
		{"avatars", "revisions", "list", revAvatar},
		{"avatars", "revisions", "show", revAvatar, "3"},
		{"avatars", "revisions", "restore", revAvatar, "3", "--parts", "all", "--yes"},
	} {
		_, errOut, code := runRev(t, "", args...)
		if code != 1 || !strings.Contains(errOut, "does not keep avatar history") || strings.Contains(errOut, "for now") {
			t.Errorf("%v: %d %s", args, code, errOut)
		}
	}
}

func TestRevisionsUnknownAvatar(t *testing.T) {
	(&revServer{}).start(t)
	other := "99999999-2222-4333-8444-666666666666"
	if _, errOut, code := runRev(t, "", "avatars", "revisions", "list", other); code != 1 || !strings.Contains(errOut, "avatars list") {
		t.Fatalf("%d %s", code, errOut)
	}
}

// Parts the revision already says cannot come back are refused before the
// question, naming why and what to restore instead; nothing is sent.
func TestRevisionsRestoreChecksTheRevision(t *testing.T) {
	v1 := strings.Replace(revDetailJSON, `"engine":"v2"`, `"engine":"v1"`, 1)
	gone := strings.Replace(revDetailJSON, `"persona":{"ok":true,"instant":false}`, `"persona":{"ok":false,"reason":"files_deleted"}`, 1)
	unrecorded := strings.Replace(revDetailJSON, `"restorable":{`, `"restorable":{"all":{"ok":false,"reason":"not_recorded"},`, 1)
	cases := []struct {
		name, detail, parts string
		want                []string
	}{
		{"v2 voice", revDetailJSON, "voice", []string{"--parts capture instead of voice"}},
		{"v2 look and persona", revDetailJSON, "persona,look", []string{"--parts capture instead of look"}},
		{"v1 capture", v1, "capture", []string{"this one is v1", "--parts look,voice,preview"}},
		{"files deleted", gone, "persona", []string{"persona cannot be restored", "files_deleted", "revisions show " + revAvatar + " 3"}},
		{"not recorded", unrecorded, "all", []string{"all cannot be restored", "not_recorded", "one by one"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := &revServer{detail: c.detail}
			s.start(t)
			atTerminal(t)
			_, errOut, code := runRev(t, "y\n", "avatars", "revisions", "restore", revAvatar, "3", "--parts", c.parts)
			if code != 2 || len(s.sent) != 0 {
				t.Fatalf("exit %d, %d sent: %s", code, len(s.sent), errOut)
			}
			if strings.Contains(errOut, "Restore it?") {
				t.Errorf("asked before refusing: %s", errOut)
			}
			for _, w := range c.want {
				if !strings.Contains(errOut, w) {
					t.Errorf("lacks %q: %s", w, errOut)
				}
			}
		})
	}
	// v1 voice and a v2 capture are the right parts and go on.
	s := &revServer{detail: v1}
	s.start(t)
	if _, errOut, code := runRev(t, "", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "voice,look", "--yes"); code != 0 || len(s.sent) != 1 {
		t.Fatalf("v1 voice,look: %d %s", code, errOut)
	}
	s = &revServer{}
	s.start(t)
	if _, errOut, code := runRev(t, "", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "capture", "--yes"); code != 0 || len(s.sent) != 1 {
		t.Fatalf("v2 capture: %d %s", code, errOut)
	}
}

// The first revision is the avatar's creation: show and list say so rather
// than showing no changes.
func TestRevisionsCreation(t *testing.T) {
	created := `{"revision":1,"createdAt":"2026-11-28T10:00:00Z","source":"cli","actor":{"type":"user","label":"ana"},
 "parts":[],"changes":[],"engine":"v2","currentRevision":7,"snapshot":{},"differsFromNow":["persona"],"restorable":{"persona":{"ok":true}}}`
	s := &revServer{detail: created}
	s.start(t)
	out, errOut, code := runRev(t, "", "avatars", "revisions", "show", revAvatar, "3")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	if !regexp.MustCompile(`Changes\n  Created\n`).MatchString(out) {
		t.Errorf("show of the creation:\n%s", out)
	}
	if got := revisionSummary(api.Revision{Revision: 1, Source: "studio"}); got != "created" {
		t.Errorf("list summary of the creation: %q", got)
	}
	if got := revisionSummary(api.Revision{Revision: 4, Source: "studio"}); got != "no field changes" {
		t.Errorf("list summary of an empty revision: %q", got)
	}
}

// Restoring what the avatar already is writes no revision: say so, with no
// "new revision" and no undo.
func TestRevisionsRestoreNothing(t *testing.T) {
	current := strings.Replace(strings.Replace(revDetailJSON, `"currentRevision":7`, `"currentRevision":3`, 1),
		`"differsFromNow":["persona","capture","money"]`, `"differsFromNow":[]`, 1)
	current = regexp.MustCompile(`"restorable":\{.*\}\}`).ReplaceAllString(current, `"restorable":{}}`)
	s := &revServer{detail: current, status: 200, body: `{"revision":3,"restoredFrom":3,"exact":false,"parts":[],"takeReused":false,"rebuilding":[]}`}
	s.start(t)
	out, errOut, code := runRev(t, "", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "persona", "--yes")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	if out != "Nothing to restore: the avatar is already at revision 3.\n" {
		t.Errorf("out: %q", out)
	}
	if strings.Contains(errOut, "new revision") || !strings.Contains(errOut, "the revision it is at now") {
		t.Errorf("plan: %s", errOut)
	}
	// An older revision that matches the avatar now.
	s = &revServer{detail: strings.Replace(current, `"currentRevision":3`, `"currentRevision":7`, 1), status: 200,
		body: `{"revision":7,"restoredFrom":3,"exact":false,"parts":[],"takeReused":false,"rebuilding":[]}`}
	s.start(t)
	out, errOut, _ = runRev(t, "", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "persona", "--yes")
	if out != "Nothing to restore: revision 3 matches the avatar now (revision 7).\n" || strings.Contains(errOut, "new revision") {
		t.Errorf("older: %q %s", out, errOut)
	}
}

func TestRevisionsBuildFailed(t *testing.T) {
	failed := strings.Replace(revDetailJSON, `"persona":{"ok":true,"instant":false}`, `"persona":{"ok":false,"reason":"build_failed"}`, 1)
	s := &revServer{detail: failed}
	s.start(t)
	out, _, _ := runRev(t, "", "avatars", "revisions", "show", revAvatar, "3")
	if !regexp.MustCompile(`persona\s+no\s+its build never finished`).MatchString(out) {
		t.Errorf("show:\n%s", out)
	}
	_, errOut, code := runRev(t, "", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "persona", "--yes")
	if code != 2 || len(s.sent) != 0 || !strings.Contains(errOut, "build_failed: its build never finished") {
		t.Errorf("restore: %d %s", code, errOut)
	}
}

// A refused restore says who saved which revision in between, when the API
// knows; "someone" without a name; the old words without either.
func TestRevisionsConflictSaysWho(t *testing.T) {
	for body, want := range map[string]string{
		`{"error":"revision_conflict","message":"x","currentRevision":18,"savedBy":{"label":"ana.e2e1202","source":"cli","at":"2026-12-02T10:00:00Z"}}`: "ana.e2e1202 saved revision 18 in between",
		`{"error":"revision_conflict","message":"x","currentRevision":18,"savedBy":{"label":null}}`:                                                     "someone saved revision 18 in between",
		`{"error":"revision_conflict","message":"x","currentRevision":18}`:                                                                              "someone saved revision 18 in between",
		`{"error":"revision_conflict","message":"x"}`:                                                                                                   "changed since the revision you read",
	} {
		s := &revServer{status: 409, body: body}
		s.start(t)
		_, errOut, code := runRev(t, "", "avatars", "revisions", "restore", revAvatar, "3", "--parts", "persona", "--yes")
		if code != 1 || !strings.Contains(errOut, want) || !strings.Contains(errOut, "revisions list "+revAvatar) {
			t.Errorf("%s: %d %s", body, code, errOut)
		}
	}
}

// A restore shows where it was made from, when the API recorded it.
func TestRevisionsRestoreVia(t *testing.T) {
	s := &revServer{detail: strings.Replace(revDetailJSON, `"source":"studio"`, `"source":"restore","via":"cli","restoredFrom":2`, 1)}
	s.start(t)
	out, _, code := runRev(t, "", "avatars", "revisions", "show", revAvatar, "3")
	if code != 0 || !strings.Contains(out, "Source   restore · cli\n") {
		t.Errorf("show: %d\n%s", code, out)
	}
	if got := revisionSource("restore", nil); got != "restore" {
		t.Errorf("no via: %q", got)
	}
	via := "mcp\x1b[2J"
	if got := revisionSource("restore", &via); strings.ContainsRune(got, 0x1b) || !strings.HasPrefix(got, "restore · mcp") {
		t.Errorf("cleaned: %q", got)
	}
}

// The plan promises a new revision only when a named part differs from now.
func TestRevisionsRestorePlanNamesWhatChanges(t *testing.T) {
	d := &api.RevisionDetail{Revision: 3, CurrentRevision: 7, DiffersFromNow: []string{"profile", "money"},
		Restorable: map[string]api.RestorablePart{"profile": {Ok: true}, "money": {Ok: false}}}
	for parts, want := range map[string]string{
		"persona":         "nothing of it that can be restored differs",
		"all":             "Differs from now: profile.",
		"profile,persona": "Differs from now: profile.",
	} {
		if got := restorePlan(revAvatar, d, strings.Split(parts, ",")); !strings.Contains(got, want) {
			t.Errorf("%s: %s", parts, got)
		}
	}
	d.DiffersFromNow = []string{"money"}
	if got := restorePlan(revAvatar, d, []string{"all"}); strings.Contains(got, "new revision") {
		t.Errorf("only billing differs: %s", got)
	}
}
