package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Atmanity/atmee-toolkit/cli/internal/creds"
)

const (
	mineID   = "11111111-1111-4111-8111-111111111111"
	acmeID   = "22222222-2222-4222-8222-222222222222"
	otherID  = "33333333-3333-4333-8333-333333333333"
	adaID    = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	linID    = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	inviteID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	secret   = "tok_SECRET_never_printed"
)

// teamServer is an Avatar API with the team routes on.
type teamServer struct {
	// sent are the changes it got: method, path, X-Account-Id and body.
	sent []string
	// accounts are the X-Account-Id of every other call, by path.
	accounts map[string]string
	// refuse answers a change with this status and body.
	status                              int
	body                                string
	header                              map[string]string
	noTeams                             bool
	locked, youOwn, noEmails, noInvites bool
	// acmeRole is the caller's role on Acme ("admin" when empty).
	acmeRole string
	// bare answers GET /v1/account as a server without the team facts.
	bare bool
	list string
}

const membershipsJSON = `{"accounts":[
	{"id":"` + mineID + `","name":"Personal","kind":"personal","role":"owner","plan":{"code":"pro_2026","name":"Pro"},"seats":{"limit":3,"used":1,"pending":0},"memberCount":1,"locked":false,"isDefault":true},
	{"id":"` + acmeID + `","name":"Acme Studio","handle":"acme","kind":"team","role":"admin","plan":{"code":"growth","name":"Growth"},"seats":{"limit":5,"used":4,"pending":1},"memberCount":3,"locked":false,"isDefault":false},
	{"id":"` + otherID + `","name":"Nopl\u001b[31man","kind":"team","role":"member","plan":{},"seats":{"limit":3,"used":1,"pending":0},"memberCount":1,"locked":true,"isDefault":false}]}`

func (s *teamServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	answer := func(status int, body string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
	acct := r.Header.Get("X-Account-Id")
	if s.accounts == nil {
		s.accounts = map[string]string{}
	}
	s.accounts[r.URL.Path] = acct
	if s.noTeams && r.URL.Path != "/v1/account" && r.URL.Path != "/v1/api_keys/current" {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "404 page not found\n")
		return
	}
	if acct == "" {
		acct = mineID
	}
	ref := `"account":{"id":"` + acct + `","name":"Acme Studio"}`
	if r.Method != http.MethodGet {
		b, _ := io.ReadAll(r.Body)
		s.sent = append(s.sent, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+r.Header.Get("X-Account-Id")+" "+string(b)))
		if s.status != 0 {
			for k, v := range s.header {
				w.Header().Set(k, v)
			}
			answer(s.status, s.body)
			return
		}
	}
	inv := `"invitation":{"id":"` + inviteID + `","email":"new@example.com","role":"member","token":"` + secret + `"}`
	switch r.Method + " " + r.URL.Path {
	case "GET /v1/accounts":
		if s.list != "" {
			answer(200, s.list)
			return
		}
		list := membershipsJSON
		if s.acmeRole != "" {
			list = strings.Replace(list, `"role":"admin"`, `"role":"`+s.acmeRole+`"`, 1)
		}
		answer(200, list)
	case "GET /v1/api_keys/current":
		answer(200, `{"kind":"user","userId":"u-1","accountId":"`+acct+`"}`)
	case "GET /v1/account":
		facts := `"name":"Acme Studio","handle":"acme","kind":"team","role":"admin","seats":{"limit":5,"used":4,"pending":1},"memberCount":3,"locked":false,"commitmentEndsAt":"2027-01-02T12:00:00Z",`
		if s.locked {
			facts = strings.Replace(facts, `"locked":false`, `"locked":true`, 1)
		}
		if s.bare {
			facts = ""
		}
		answer(200, `{`+facts+`"accountId":"`+acct+`","plan":{"code":"growth","name":"Growth","includedMicrocredits":100000,"cycleEnd":"2026-12-01T12:00:00Z"},
			"limits":{"apiAccess":true,"maxConcurrentSessions":7},"captureQuota":{"pending":0,"pendingLimit":10},
			"pricing":{"sessionPerMinuteMicrocredits":100,"monetizedPerMinuteMicrocredits":200,"renderV1PerMinuteMicrocredits":50,"renderV2PerMinuteMicrocredits":150,"previewClipMicrocredits":0,
				"generation":{"portraitsMicrocredits":100,"enhancementsMicrocredits":100,"voicesMicrocredits":100}}}`)
	case "GET /v1/account/members":
		members := `{` + ref + `,"members":[
			{"userId":"` + adaID + `","username":"ada","email":"ada@example.com","role":"admin","joinedAt":"2026-11-01T12:00:00Z","lastActiveAt":"2026-11-20T12:00:00Z","apiKeysCreated":2,"isYou":false},
			{"userId":"` + linID + `","username":"lin","role":"member","joinedAt":"2026-11-02T12:00:00Z","isYou":true}]}`
		if s.youOwn {
			members = strings.Replace(members, `"role":"member"`, `"role":"owner"`, 1)
		}
		if s.noEmails {
			members = strings.Replace(members, `"email":"ada@example.com",`, "", 1)
		}
		answer(200, members)
	case "GET /v1/account/usage":
		answer(200, `{`+ref+`,"from":"2026-11-01T12:00:00Z","to":"2026-11-20T12:00:00Z","members":[
			{"userId":"`+adaID+`","username":"ada","creditsUsed":12.5,"sessions":3,"sessionSeconds":90,"clips":1},
			{"creditsUsed":1,"sessions":0,"sessionSeconds":0,"clips":0}]}`)
	case "GET /v1/account/invitations":
		answer(200, `{`+ref+`,"invitations":[{"id":"`+inviteID+`","email":"new@example.com","role":"member","status":"pending","invitedByUsername":"ada","createdAt":"2026-11-20T12:00:00Z","expiresAt":"2026-11-27T12:00:00Z","token":"`+secret+`"}]}`)
	case "GET /v1/invitations":
		if s.noInvites {
			answer(200, `{"invitations":[]}`)
			return
		}
		answer(200, `{"invitations":[{"id":"`+inviteID+`","account":{"id":"`+acmeID+`","name":"Acme Studio"},"kind":"team","role":"member","invitedByUsername":"ada","createdAt":"2026-11-20T12:00:00Z","expiresAt":"2026-11-27T12:00:00Z","token":"`+secret+`"}]}`)
	case "POST /v1/account/invitations":
		answer(201, `{`+ref+`,`+inv+`,"emailSent":true,"inviteUrl":"https://x/join/`+secret+`"}`)
	case "POST /v1/account/invitations/" + inviteID + "/resend":
		answer(200, `{`+ref+`,`+inv+`,"emailSent":false,"inviteUrl":"https://x/join/`+secret+`"}`)
	case "DELETE /v1/account/invitations/" + inviteID:
		answer(200, `{`+ref+`,`+inv+`}`)
	case "PATCH /v1/account/members/" + adaID:
		answer(200, `{`+ref+`,"member":{"userId":"`+adaID+`","username":"ada","role":"member"}}`)
	case "DELETE /v1/account/members/" + adaID:
		answer(200, `{`+ref+`,"member":{"userId":"`+adaID+`","username":"ada","role":"admin"},"emailSent":true}`)
	case "POST /v1/account/leave":
		answer(200, `{`+ref+`}`)
	case "POST /v1/invitations/" + inviteID + "/accept":
		answer(200, `{"account":{"id":"`+acmeID+`","name":"Acme Studio"},"role":"member"}`)
	case "POST /v1/invitations/" + inviteID + "/decline":
		answer(200, `{"account":{"id":"`+acmeID+`","name":"Acme Studio"},"invitationId":"`+inviteID+`"}`)
	default:
		answer(404, `{"error":"unexpected","message":"`+r.Method+` `+r.URL.Path+`"}`)
	}
}

// runTeam runs atmee, failing a test that prints an invitation's secret.
func runTeam(t *testing.T, stdin string, args ...string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Execute(args, &out, &errOut, strings.NewReader(stdin))
	if strings.Contains(out.String()+errOut.String(), secret) {
		t.Fatalf("%v printed an invitation's secret:\n%s%s", args, out.String(), errOut.String())
	}
	return out.String(), errOut.String(), code
}

// teamLogin is a signed-in user of a server with the team routes.
func teamLogin(t *testing.T) (*teamServer, creds.Store) {
	t.Helper()
	s := &teamServer{}
	signedIn(t, s.ServeHTTP)
	return s, creds.Store{Dir: os.Getenv("ATMEE_HOME")}
}

func saveAccount(t *testing.T, st creds.Store, id string) {
	t.Helper()
	s := st.Session()
	s.AccountID = id
	if err := st.SaveSession(*s); err != nil {
		t.Fatal(err)
	}
}

func atTerminal(t *testing.T) {
	t.Helper()
	old := interactive
	interactive = func(*app) bool { return true }
	t.Cleanup(func() { interactive = old })
}

// The public atmee build has the accounts, team and invites commands and the
// root --account, under its own name.
func TestAtmeeHasTeamCommands(t *testing.T) {
	isolate(t)
	root := newApp(defaultVariant, &bytes.Buffer{}, &bytes.Buffer{}, strings.NewReader("")).root()
	if root.PersistentFlags().Lookup("account") == nil {
		t.Error("atmee has no root --account")
	}
	for _, args := range [][]string{{"team", "--help"}, {"accounts", "--help"}, {"invites", "--help"}} {
		out, errOut, code := run(t, "", args...)
		if code != 0 || !strings.Contains(out, "atmee "+args[0]) {
			t.Errorf("%v: %d %s %s", args, code, out, errOut)
		}
	}
}

func TestAccountsList(t *testing.T) {
	_, st := teamLogin(t)
	out, errOut, code := runTeam(t, "", "accounts", "list")
	if code != 0 || !strings.Contains(out, "Acme Studio") || !strings.Contains(out, "4/5") || !strings.Contains(out, "none (locked)") {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if strings.ContainsRune(out, 0x1b) {
		t.Fatalf("a name's control characters reach the terminal: %q", out)
	}
	if !regexp.MustCompile(`(?m)^\*\s+Personal`).MatchString(out) {
		t.Fatalf("* is the default's: %s", out)
	}
	saveAccount(t, st, acmeID)
	if out, _, _ = runTeam(t, "", "accounts", "list"); !regexp.MustCompile(`(?m)^\*\s+Acme`).MatchString(out) {
		t.Fatalf("* is the saved one's: %s", out)
	}
	out, _, _ = runTeam(t, "", "accounts", "list", "--json")
	var b struct {
		Accounts []struct{ ID, Name, Role string }
	}
	if err := json.Unmarshal([]byte(out), &b); err != nil || len(b.Accounts) != 3 || b.Accounts[1].Role != "admin" {
		t.Fatalf("--json: %v %s", err, out)
	}
}

func TestAccountsUse(t *testing.T) {
	s, st := teamLogin(t)
	for _, name := range []string{"acme studio", "ACME", "@acme", acmeID, strings.ToUpper(acmeID)} {
		saveAccount(t, st, "")
		out, errOut, code := runTeam(t, "", "accounts", "use", name)
		if code != 0 || st.Session().AccountID != acmeID || !strings.Contains(out, "act for Acme Studio ("+acmeID+"), as admin") {
			t.Fatalf("%s: %d %q %q", name, code, out, errOut)
		}
	}
	runTeam(t, "", "balance")
	if s.accounts["/v1/account/balance"] != acmeID {
		t.Fatalf("the saved account is sent: %v", s.accounts)
	}
	if out, _, code := runTeam(t, "", "accounts", "use", "--default"); code != 0 || st.Session().AccountID != "" || !strings.Contains(out, "default account again") {
		t.Fatalf("--default: %d %q", code, out)
	}
	if _, errOut, code := runTeam(t, "", "accounts", "use", "nobody"); code != 2 || !strings.Contains(errOut, acmeID+"  Acme Studio (admin)") || st.Session().AccountID != "" {
		t.Fatalf("an unknown name lists the choices: %d %q", code, errOut)
	}
	for _, args := range [][]string{{"accounts", "use"}, {"accounts", "use", "Personal", "--default"}} {
		if _, _, code := runTeam(t, "", args...); code != 2 {
			t.Fatalf("%v: %d", args, code)
		}
	}
	s.list = strings.ReplaceAll(membershipsJSON, `"Personal"`, `"Acme Studio"`)
	_, errOut, code := runTeam(t, "", "accounts", "use", "Acme Studio")
	if code != 2 || !strings.Contains(errOut, "several accounts") || !strings.Contains(errOut, mineID) || !strings.Contains(errOut, acmeID) || st.Session().AccountID != "" {
		t.Fatalf("an ambiguous name fails with the choices: %d %q", code, errOut)
	}
	t.Setenv("ATMEE_API_KEY", "sk_atmee_x")
	if _, errOut, code := runTeam(t, "", "accounts", "use", "acme"); code != 2 || !strings.Contains(errOut, "signed-in user") {
		t.Fatalf("with a key: %d %q", code, errOut)
	}
}

func TestRootAccountWinsForOneCall(t *testing.T) {
	s, st := teamLogin(t)
	saveAccount(t, st, otherID)
	sent := func(args ...string) string {
		s.accounts = nil
		if _, errOut, code := runTeam(t, "", append([]string{"team", "members"}, args...)...); code != 0 {
			t.Fatalf("%v: %s", args, errOut)
		}
		return s.accounts["/v1/account/members"]
	}
	if got := sent(); got != otherID {
		t.Fatalf("saved: %q", got)
	}
	t.Setenv("ATMEE_ACCOUNT_ID", mineID)
	if got := sent(); got != mineID {
		t.Fatalf("ATMEE_ACCOUNT_ID over saved: %q", got)
	}
	for _, name := range []string{"Acme Studio", "@acme", acmeID} {
		if got := sent("--account", name); got != acmeID {
			t.Fatalf("--account %s over ATMEE_ACCOUNT_ID: %q", name, got)
		}
	}
	if st.Session().AccountID != otherID {
		t.Fatal("--account saves nothing")
	}
	if out, _, _ := runTeam(t, "", "whoami", "--json", "--account", "acme"); !strings.Contains(out, `"account_source": "flag"`) || !strings.Contains(out, acmeID) {
		t.Fatalf("whoami: %s", out)
	}
	if _, errOut, code := runTeam(t, "", "team", "members", "--account", "nobody"); code != 2 || !strings.Contains(errOut, "no account of yours") {
		t.Fatalf("%d %q", code, errOut)
	}
	if _, errOut, code := runTeam(t, "", "team", "members", "--account", " "); code != 2 || !strings.Contains(errOut, "--account needs") {
		t.Fatalf("an empty --account is refused, not the default: %d %q", code, errOut)
	}
}

func TestAKeyIgnoresRootAccount(t *testing.T) {
	isolate(t)
	t.Setenv("ATMEE_API_KEY", "sk_atmee_x")
	t.Setenv("ATMEE_BASE_URL", accountAPI(t).URL)
	out, errOut, code := runTeam(t, "", "account", "--account", acmeID)
	if code != 0 || strings.Count(errOut, "Warning: --account is ignored") != 1 || !strings.Contains(out, "Picked by    the API key") {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	for _, args := range [][]string{{"accounts", "list"}, {"team", "members"}, {"team", "invite", "a@b.co", "--yes", "--account", acmeID}, {"invites", "accept", inviteID, "--yes"}} {
		if _, errOut, code := runTeam(t, "", args...); code != 2 || !strings.Contains(errOut, "needs a signed-in user") {
			t.Fatalf("%v: %d %q", args, code, errOut)
		}
	}
}

func TestAccountAndWhoamiNameTheAccount(t *testing.T) {
	s, st := teamLogin(t)
	saveAccount(t, st, acmeID)
	for _, args := range [][]string{{"whoami"}, {"account"}} {
		out, errOut, code := runTeam(t, "", args...)
		for _, want := range []string{"Picked by    `atmee accounts use` (or `atmee login --account`)\n", "Name         Acme Studio (team)  @acme\n", "Role         admin\n",
			"Seats        4 of 5 used (1 waiting for an answer)\n", "Commitment   ends 2027-01-0"} {
			if code != 0 || !strings.Contains(out, want) {
				t.Fatalf("%v lacks %q: %d %q %q", args, want, code, out, errOut)
			}
		}
		if strings.Count(out, "\nPlan ") != 1 || strings.Contains(out, "returns no account name") {
			t.Fatalf("%v: %s", args, out)
		}
	}
	out, _, _ := runTeam(t, "", "whoami", "--json")
	var w struct {
		Account struct {
			ID, Name, Role string
			Seats          struct{ Limit, Used int }
			Plan           struct{ Name string }
		}
	}
	if err := json.Unmarshal([]byte(out), &w); err != nil || w.Account.ID != acmeID || w.Account.Role != "admin" || w.Account.Seats.Limit != 5 || w.Account.Plan.Name != "Growth" {
		t.Fatalf("whoami --json: %v %s", err, out)
	}
	if out, _, _ = runTeam(t, "", "account", "--json"); !strings.Contains(out, `"memberCount": 3`) || !strings.Contains(out, `"accountId": "`+acmeID) {
		t.Fatalf("account --json: %s", out)
	}
	// A server that sends none shows the account by id only.
	s.bare = true
	for _, args := range [][]string{{"whoami"}, {"account"}} {
		out, _, code := runTeam(t, "", args...)
		if code != 0 || strings.Contains(out, "Acme") || !strings.Contains(out, "shown by id") {
			t.Fatalf("%v: %d %s", args, code, out)
		}
	}
}

func TestLoginNamesTheAccount(t *testing.T) {
	isolate(t)
	f := newFakeAuth(t)
	f.srv.Config.Handler.(*http.ServeMux).HandleFunc("GET /v1/account", (&teamServer{}).ServeHTTP)
	t.Setenv("ATMEE_BASE_URL", f.srv.URL)
	browseFollowing(t)
	out, errOut, code := runTeam(t, "", "login")
	if code != 0 || !strings.Contains(out, "Account      aaaaaaaa-0000-4000-8000-000000000001\nPicked by    default") || !strings.Contains(out, "Name         Acme Studio (team)") {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	// login's own --account, wherever it stands, and the empty id as before.
	for _, args := range [][]string{{"login", "--account", acmeID}, {"--account", acmeID, "login"}} {
		if out, errOut, code = runTeam(t, "", args...); code != 0 || (creds.Store{Dir: os.Getenv("ATMEE_HOME")}).Session().AccountID != acmeID || !strings.Contains(out, "Picked by    `atmee accounts use` (or `atmee login --account`)") {
			t.Fatalf("%v: %d %q %q", args, code, out, errOut)
		}
	}
	if _, errOut, code = runTeam(t, "", "login", "--account", ""); code != 0 {
		t.Fatalf("%d %q", code, errOut)
	}
}

func TestTeamReads(t *testing.T) {
	_, _ = teamLogin(t)
	for _, c := range []struct {
		args []string
		want []string
	}{
		{[]string{"team", "members"}, []string{"Account  Acme Studio (" + mineID + ")", "ada@example.com", "lin (you)", "2026-11-"}},
		{[]string{"team", "usage", "--from", "2026-11-01", "--to", "2026-11-20T12:00:00Z"}, []string{"Period   2026-11-01 12:00 to 2026-11-20 12:00 (UTC)", "12.50", "1.5", "(no member)"}},
		{[]string{"team", "invites"}, []string{"new@example.com", "pending", inviteID}},
		{[]string{"invites", "list"}, []string{"Acme Studio", "member", inviteID}},
	} {
		out, errOut, code := runTeam(t, "", c.args...)
		for _, w := range c.want {
			if code != 0 || !strings.Contains(out, w) {
				t.Fatalf("%v lacks %q: %d %q %q", c.args, w, code, out, errOut)
			}
		}
		if out, _, code = runTeam(t, "", append(c.args, "--json")...); code != 0 || !json.Valid([]byte(out)) {
			t.Fatalf("%v --json: %d %s", c.args, code, out)
		}
	}
	if _, errOut, code := runTeam(t, "", "team", "usage", "--from", "yesterday"); code != 2 || !strings.Contains(errOut, "--from takes a date") {
		t.Fatalf("%d %q", code, errOut)
	}
}

// changes are the commands that change an account's people.
var changes = []struct {
	args   []string
	sent   string
	want   string
	typed  bool // asks for the account's name
	answer bool // an invitation's answer: it names the account itself
}{
	{args: []string{"team", "invite", "new@example.com"}, sent: `POST /v1/account/invitations ` + acmeID + ` {"email":"new@example.com"}`, want: "Invited new@example.com to Acme Studio (" + acmeID + ") as member"},
	{args: []string{"team", "invite", "resend", inviteID}, sent: "POST /v1/account/invitations/" + inviteID + "/resend " + acmeID, want: "its email did not go"},
	{args: []string{"team", "invite", "revoke", inviteID}, sent: "DELETE /v1/account/invitations/" + inviteID + " " + acmeID, want: "Revoked the invitation of new@example.com to Acme Studio (" + acmeID + ")"},
	{args: []string{"team", "role", "ada", "member"}, sent: "PATCH /v1/account/members/" + adaID + " " + acmeID + ` {"role":"member"}`, want: "is now a member of Acme Studio (" + acmeID + ")"},
	{args: []string{"team", "remove", "ada@example.com"}, sent: "DELETE /v1/account/members/" + adaID + " " + acmeID, want: "Removed ada <ada@example.com> from Acme Studio (" + acmeID + ")", typed: true},
	{args: []string{"team", "leave"}, sent: "POST /v1/account/leave " + acmeID, want: "You left Acme Studio (" + acmeID + ")", typed: true},
	{args: []string{"invites", "accept", inviteID}, sent: "POST /v1/invitations/" + inviteID + "/accept", want: "You joined Acme Studio (" + acmeID + ") as member", answer: true},
	{args: []string{"invites", "decline", inviteID}, sent: "POST /v1/invitations/" + inviteID + "/decline", want: "You declined the invitation to Acme Studio (" + acmeID + ")", answer: true},
}

func TestChangesWithYes(t *testing.T) {
	for _, c := range changes {
		for _, how := range []string{"flag", "env", "saved"} {
			s, st := teamLogin(t)
			if c.args[1] == "role" {
				s.acmeRole = "owner"
			}
			args := append([]string{}, c.args...)
			args = append(args, "--yes")
			if !c.answer {
				switch how {
				case "flag":
					args = append(args, "--account", "Acme Studio")
				case "env":
					t.Setenv("ATMEE_ACCOUNT_ID", strings.ToUpper(acmeID))
				case "saved":
					saveAccount(t, st, acmeID)
				}
			}
			out, errOut, code := runTeam(t, "", args...)
			if code != 0 || !strings.Contains(strings.ToLower(out), strings.ToLower(c.want)) || len(s.sent) != 1 || !strings.EqualFold(s.sent[0], c.sent) {
				t.Fatalf("%v by %s: %d %q %q sent %q", c.args, how, code, out, errOut, s.sent)
			}
			if !strings.Contains(errOut, "Acme Studio (") {
				t.Fatalf("%v does not name the account first: %q", c.args, errOut)
			}
			s.sent = nil
			if c.args[1] == "leave" {
				saveAccount(t, st, acmeID)
			}
			if out, _, code = runTeam(t, "", append(args, "--json")...); code != 0 || !json.Valid([]byte(out)) || !strings.Contains(strings.ToLower(out), acmeID) {
				t.Fatalf("%v --json: %d %s", c.args, code, out)
			}
			t.Setenv("ATMEE_ACCOUNT_ID", "")
		}
	}
}

// Without a named account, or without anyone to ask, nothing is sent.
func TestChangesAreRefused(t *testing.T) {
	for _, c := range changes {
		s, st := teamLogin(t)
		if !c.answer {
			_, errOut, code := runTeam(t, "", append(c.args, "--yes")...)
			if code != 2 || !strings.Contains(errOut, "name the account") || len(s.sent) != 0 {
				t.Fatalf("%v without an account: %d %q %v", c.args, code, errOut, s.sent)
			}
		}
		saveAccount(t, st, acmeID)
		_, errOut, code := runTeam(t, "y\n", c.args...)
		if code != 2 || !strings.Contains(errOut, "--yes") || len(s.sent) != 0 || len(s.accounts) > 1 {
			t.Fatalf("%v without a terminal: %d %q %v %v", c.args, code, errOut, s.sent, s.accounts)
		}
		if c.answer {
			continue
		}
		saveAccount(t, st, "44444444-4444-4444-8444-444444444444")
		if _, errOut, code = runTeam(t, "", append(c.args, "--yes")...); code != 2 || !strings.Contains(errOut, "not one of yours") || len(s.sent) != 0 {
			t.Fatalf("%v on a stranger's account: %d %q", c.args, code, errOut)
		}
	}
}

func TestChangesAsk(t *testing.T) {
	atTerminal(t)
	for _, c := range changes {
		yes, no := "y\n", []string{"\n", "n\n", "Acme Studio\n"}
		if c.typed {
			yes, no = "Acme Studio\n", []string{"\n", "y\n", "acme studio\n", "Personal\n"}
		}
		s, st := teamLogin(t)
		if c.args[1] == "role" {
			s.acmeRole = "owner"
		}
		saveAccount(t, st, acmeID)
		for _, answer := range no {
			if _, errOut, code := runTeam(t, answer, c.args...); code != 2 || len(s.sent) != 0 || !strings.Contains(errOut, "Acme Studio") {
				t.Fatalf("%v answered %q: %d %q %v", c.args, answer, code, errOut, s.sent)
			}
		}
		if _, errOut, code := runTeam(t, yes, c.args...); code != 0 || len(s.sent) != 1 {
			t.Fatalf("%v: %d %q %v", c.args, code, errOut, s.sent)
		}
	}
}

func TestChangesTakeNoOtherRoleAndNoStranger(t *testing.T) {
	s, st := teamLogin(t)
	saveAccount(t, st, acmeID)
	for _, args := range [][]string{
		{"team", "role", "ada", "admin"}, {"team", "role", "ada", "owner"}, {"team", "role", "nobody", "member"}, {"team", "remove", "nobody"},
		{"team", "remove", "lin"}, {"team", "invite", "not-an-email"}, {"team", "invite", "a b@c.co"}, {"team", "invite", "resend", "x"}, {"team", "invite", "revoke", "x"}, {"invites", "accept", "x"},
		{"team", "invite", "a@b.co", "--role", "admin"},
	} {
		if _, errOut, code := runTeam(t, "", append(args, "--yes")...); code != 2 || len(s.sent) != 0 {
			t.Fatalf("%v: %d %q %v", args, code, errOut, s.sent)
		}
	}
}

func TestLeavingForgetsTheSavedAccount(t *testing.T) {
	_, st := teamLogin(t)
	saveAccount(t, st, acmeID)
	if _, errOut, code := runTeam(t, "", "team", "leave", "--yes"); code != 0 || st.Session().AccountID != "" {
		t.Fatalf("%d %q %q", code, errOut, st.Session().AccountID)
	}
	saveAccount(t, st, otherID)
	if _, _, code := runTeam(t, "", "team", "leave", "--yes", "--account", acmeID); code != 0 || st.Session().AccountID != otherID {
		t.Fatalf("another saved account stays: %d %q", code, st.Session().AccountID)
	}
}

func TestTeamRefusalsSayWhatToDo(t *testing.T) {
	for _, c := range []struct {
		status           int
		code, msg, extra string
		header           map[string]string
		want             string
	}{
		// The server's message says it all.
		{status: 403, code: "login_required", msg: "an API key belongs to the account, not to a person: sign in (atmee login, or OAuth over MCP) to see or manage people",
			want: "403 login_required: an API key belongs to the account, not to a person: sign in (atmee login, or OAuth over MCP) to see or manage people"},
		{status: 403, code: "not_allowed", msg: "your role in this account does not allow that: ask its owner or an admin",
			want: "403 not_allowed: your role in this account does not allow that: ask its owner or an admin"},
		{status: 409, code: "seats_full", msg: "every seat is taken", want: "409 seats_full: every seat is taken"},
		{status: 403, code: "app_token_not_allowed", msg: "connected apps cannot do this: sign in to Creator Studio", want: "403 app_token_not_allowed: connected apps cannot do this: sign in to Creator Studio"},
		{status: 403, code: "studio_only", msg: "an admin's invitation is sent in Creator Studio only", want: "403 studio_only: an admin's invitation is sent in Creator Studio only"},
		// One wait, for a person.
		{status: 429, code: "rate_limited", msg: "too many invitations sent: try again later", header: map[string]string{"Retry-After": "754"},
			want: "429 rate_limited: too many invitations sent: try again later (retry in 13m)"},
		{status: 429, code: "rate_limited", msg: "too many", extra: `,"retry_after_seconds":3601`, want: "429 rate_limited: too many (retry in 1h 1m)"},
		// What it leaves out, after one mark.
		{status: 402, code: "plan_required", msg: "This team has no active plan. Choose a plan to use this feature; member management still works.",
			want: "402 plan_required: This team has no active plan. Choose a plan to use this feature; member management still works; its owner or an admin picks the plan in Creator Studio, and `atmee accounts use` switches to another account"},
		{status: 403, code: "invite_email_mismatch", msg: "the invitation was sent to another email", want: "403 invite_email_mismatch: the invitation was sent to another email; sign in as that email with `atmee login`"},
		{status: 400, code: "account_required", msg: "name the account in X-Account-Id (accountId over MCP)",
			want: "400 account_required: name the account: there is no default here; use --account, ATMEE_ACCOUNT_ID or `atmee accounts use`"},
		{status: 403, code: "account_not_allowed", msg: "this login may not act for the account X-Account-Id names",
			want: `403 account_not_allowed: this login may not act for the account "` + acmeID + "\"; `atmee accounts use` picks one of yours, and `atmee accounts use --default` goes back to the default"},
	} {
		s, st := teamLogin(t)
		saveAccount(t, st, acmeID)
		msg, _ := json.Marshal(c.msg)
		s.status, s.header, s.body = c.status, c.header, `{"error":"`+c.code+`","message":`+string(msg)+c.extra+`}`
		out, errOut, code := runTeam(t, "", "team", "invite", "new@example.com", "--yes")
		if code != 1 || out != "" || !strings.HasSuffix(errOut, "\nError: "+c.want+"\n") {
			t.Errorf("%s: %d %q\n got %q\nwant %q", c.code, code, out, errOut, c.want)
		}
	}
	s, _ := teamLogin(t)
	s.noTeams = true
	for _, args := range [][]string{{"accounts", "list"}, {"team", "members"}, {"invites", "list"}} {
		if _, errOut, code := runTeam(t, "", args...); code != 1 || !strings.Contains(errOut, "does not offer accounts and teams") {
			t.Errorf("%v on a server without the routes: %d %q", args, code, errOut)
		}
	}
}

func TestLoginPicksAnAccountByName(t *testing.T) {
	home := isolate(t)
	f := newFakeAuth(t)
	srv := &teamServer{}
	for _, p := range []string{"GET /v1/account", "GET /v1/accounts"} {
		f.srv.Config.Handler.(*http.ServeMux).HandleFunc(p, srv.ServeHTTP)
	}
	t.Setenv("ATMEE_BASE_URL", f.srv.URL)
	browseFollowing(t)
	for _, name := range []string{"Acme Studio", "@acme", acmeID} {
		run(t, "", "logout")
		out, errOut, code := runTeam(t, "", "login", "--account", name)
		if code != 0 || savedAccount(t, home) != acmeID || f.lastAccount != acmeID || !strings.Contains(out, acmeID) {
			t.Fatalf("%s: %d %q %q %q", name, code, out, errOut, savedAccount(t, home))
		}
	}
	// None of theirs, or several: the sign-in stays, no account is saved.
	_, errOut, code := runTeam(t, "", "login", "--account", "Nope")
	if code != 2 || savedAccount(t, home) != "" || !strings.Contains(errOut, `no account of yours is "Nope"`) || !strings.Contains(errOut, acmeID) ||
		!strings.Contains(errOut, "You are signed in, on the default account: no account was saved") {
		t.Fatalf("%d %q %q", code, errOut, savedAccount(t, home))
	}
	if out, errOut, code := runTeam(t, "", "whoami"); code != 0 || !strings.Contains(out, "aaaaaaaa-0000-4000-8000-000000000001") {
		t.Fatalf("commands work on the default: %d %q %q", code, out, errOut)
	}
	if help, _, _ := runTeam(t, "", "login", "--help"); !strings.Contains(help, "Account (id, name or handle)") {
		t.Fatalf("help: %s", help)
	}
}

func TestWhoamiFailsForAnAccountThatIsNotTheirs(t *testing.T) {
	teamLogin(t)
	out, errOut, code := runTeam(t, "", "whoami", "--account", "Nope")
	if code != 2 || !strings.Contains(out, "Signed in as") || strings.Count(errOut, "no account of yours") != 1 {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	out, _, code = runTeam(t, "", "whoami", "--account", "Nope", "--json")
	if code != 2 || !json.Valid([]byte(out)) || !strings.Contains(out, "key_error") {
		t.Fatalf("--json: %d %q", code, out)
	}
}

func TestALockedAccountHasNoPlan(t *testing.T) {
	s, st := teamLogin(t)
	saveAccount(t, st, acmeID)
	s.locked = true
	for _, args := range [][]string{{"whoami"}, {"account"}} {
		out, errOut, code := runTeam(t, "", args...)
		if code != 0 || !strings.Contains(out, "Plan         none (locked)\n") || strings.Contains(out, "Growth") || strings.Contains(out, "credits a cycle") || strings.Contains(out, "cycle ends") {
			t.Fatalf("%v: %d %q %q", args, code, out, errOut)
		}
	}
	if out, _, _ := runTeam(t, "", "account", "--json"); !strings.Contains(out, "Growth") || !strings.Contains(out, `"locked": true`) {
		t.Fatalf("--json is the API's: %s", out)
	}
}

// The owner is told before anything is asked.
func TestAnOwnerCanNotLeaveOrBeRemoved(t *testing.T) {
	atTerminal(t)
	s, st := teamLogin(t)
	s.youOwn, s.acmeRole = true, "owner"
	for _, c := range []struct {
		account string
		args    []string
		want    string
	}{
		{acmeID, []string{"team", "remove", "lin"}, "that is you, the owner: an owner can't leave or be removed. Transfer or delete the team"},
		{acmeID, []string{"team", "leave"}, "you are the owner of Acme Studio: an owner can't leave. Transfer or delete the team"},
		{mineID, []string{"team", "remove", "lin"}, "that is you, and this is your Personal account: you can't leave it or be removed"},
		{mineID, []string{"team", "role", "lin", "member"}, "this is your Personal account: you can't change your own role on it"},
		{mineID, []string{"team", "leave"}, "this is your Personal account, which can't be left"},
	} {
		saveAccount(t, st, c.account)
		_, errOut, code := runTeam(t, "Personal\n", c.args...)
		if code != 2 || !strings.Contains(errOut, c.want) || strings.Contains(errOut, "Type the account's name") || len(s.sent) != 0 ||
			(c.account == mineID && strings.Contains(strings.ToLower(errOut), "transfer")) {
			t.Fatalf("%v: %d %q %v", c.args, code, errOut, s.sent)
		}
	}
}

// A role the caller can't change is refused before anything is asked.
func TestARoleIsTheOwnersToTakeAway(t *testing.T) {
	atTerminal(t)
	for _, c := range []struct{ role, who, want string }{
		{"admin", "ada", "only the owner of Acme Studio may take the admin role away: you are its admin"},
		{"member", "ada", "only the owner of Acme Studio may take the admin role away: you are its member"},
		{"owner", "lin", "you own Acme Studio and can't change your own role"},
	} {
		s, st := teamLogin(t)
		s.acmeRole = c.role
		saveAccount(t, st, acmeID)
		_, errOut, code := runTeam(t, "y\n", "team", "role", c.who, "member")
		if code != 2 || !strings.Contains(errOut, c.want) || strings.Contains(errOut, "[y/N]") || len(s.sent) != 0 {
			t.Errorf("%s: %d %q %v", c.role, code, errOut, s.sent)
		}
	}
}

// An invitation accepted before joins nothing again.
func TestAcceptingAgainSaysTheyAreIn(t *testing.T) {
	s, _ := teamLogin(t)
	s.noInvites = true
	out, errOut, code := runTeam(t, "", "invites", "accept", inviteID, "--yes")
	if code != 0 || !strings.HasPrefix(out, "You are already in Acme Studio ("+acmeID+") as member.") || strings.Contains(out, "joined") || len(s.sent) != 1 {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
}

// A refused --account is about the flag, not what is saved.
func TestARefusedRootAccountIsAboutTheFlag(t *testing.T) {
	s, st := teamLogin(t)
	saveAccount(t, st, acmeID)
	s.status, s.body = 403, `{"error":"account_not_allowed","message":"this login may not act for the account X-Account-Id names"}`
	_, errOut, code := runTeam(t, "", "team", "invite", "new@example.com", "--yes", "--account", "acme")
	if code != 1 || !strings.Contains(errOut, "--account takes the id, name or handle of one of your accounts (`atmee accounts list`)") || strings.Contains(errOut, "accounts use") {
		t.Fatalf("%d %q", code, errOut)
	}
}

func TestAMemberCanNotNameSomeoneByAnEmailTheyCanNotSee(t *testing.T) {
	s, st := teamLogin(t)
	saveAccount(t, st, acmeID)
	s.noEmails = true
	_, errOut, code := runTeam(t, "", "team", "remove", "ada@example.com", "--yes")
	if code != 2 || !strings.Contains(errOut, "only the owner and admins see other people's") || len(s.sent) != 0 {
		t.Fatalf("%d %q", code, errOut)
	}
	s.noEmails = false
	if _, errOut, _ = runTeam(t, "", "team", "remove", "nobody@example.com", "--yes"); !strings.Contains(errOut, "no member of this account is") {
		t.Fatalf("%q", errOut)
	}
}

// An API key would not help, so it is not offered.
func TestTeamCommandsOfferNoKeyToSignIn(t *testing.T) {
	isolate(t)
	for _, args := range [][]string{{"accounts", "list"}, {"accounts", "use", "x"}, {"team", "members"}, {"team", "invite", "a@b.co", "--yes", "--account", acmeID}, {"invites", "list"}, {"invites", "accept", inviteID, "--yes"}, {"keys", "list"}} {
		_, errOut, code := runTeam(t, "", args...)
		if code != 1 || errOut != "Error: not signed in: run `atmee login`\n" {
			t.Errorf("%v: %d %q", args, code, errOut)
		}
	}
	if _, errOut, _ := runTeam(t, "", "balance"); !strings.Contains(errOut, "ATMEE_API_KEY") {
		t.Errorf("balance takes a key: %q", errOut)
	}
}

// What is about the user names no account: a saved one they left, or an
// --account they have not joined yet, cannot get in the way.
func TestWhatIsAboutTheUserNamesNoAccount(t *testing.T) {
	s, st := teamLogin(t)
	saveAccount(t, st, otherID)
	for _, args := range [][]string{{"accounts", "list"}, {"invites", "list"}, {"invites", "accept", inviteID, "--yes"}, {"invites", "decline", inviteID, "--yes", "--account", "Not Joined Yet"}} {
		s.accounts = nil
		if _, errOut, code := runTeam(t, "", args...); code != 0 {
			t.Fatalf("%v: %d %q", args, code, errOut)
		}
		for path, acct := range s.accounts {
			if acct != "" {
				t.Fatalf("%v: %s named %s", args, path, acct)
			}
		}
	}
}

// A change that got no answer is not sent again, and says what to check.
func TestAChangeIsSentOnce(t *testing.T) {
	s, st := teamLogin(t)
	saveAccount(t, st, acmeID)
	var hits atomic.Int32
	srvHandler := s.ServeHTTP
	signedIn(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			hits.Add(1)
			c, _, _ := w.(http.Hijacker).Hijack()
			c.Close()
			return
		}
		srvHandler(w, r)
	})
	_, errOut, code := runTeam(t, "", "team", "invite", "new@example.com", "--yes", "--account", acmeID)
	if code != 1 || hits.Load() != 1 || !strings.Contains(errOut, "check `atmee team invites` before retrying") {
		t.Fatalf("%d, %d hits, %q", code, hits.Load(), errOut)
	}
}

// A credentials file an account was saved in still loads in a build without
// these commands, and the other way round.
func TestTheSavedAccountIsShared(t *testing.T) {
	_, st := teamLogin(t)
	runTeam(t, "", "accounts", "use", "acme")
	b, err := os.ReadFile(filepath.Join(st.Dir, "credentials.json"))
	if err != nil || !strings.Contains(string(b), `"account_id":"`+acmeID+`"`) {
		t.Fatalf("%v %s", err, b)
	}
	if out, _, code := run(t, "", "whoami"); code != 0 || !strings.Contains(out, acmeID) {
		t.Fatalf("%d %s", code, out)
	}
	if st.Session().ExpiresAt.Before(time.Now()) {
		t.Fatal("the sign-in is kept")
	}
}
