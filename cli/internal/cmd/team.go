package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/Atmanity/atmee-toolkit/cli/internal/api"
	"github.com/Atmanity/atmee-toolkit/cli/internal/creds"
)

// The accounts of a signed-in user, the people on them and the invitations to
// them: the accounts, team and invites commands. teamSetup adds the root
// --account, and an account's name, role, plan and seats to what login, whoami
// and account print.

const teamNeedLogin = "Needs a signed-in user (`atmee login`): an API key belongs to the account, not to a person."

const teamWriteNote = "Acts on the account named by --account, ATMEE_ACCOUNT_ID or `atmee accounts use`, never on a default. " +
	"Asks before anything changes; --yes answers for you, and without a terminal it is required. " + teamNeedLogin

func (a *app) teamSetup(root *cobra.Command) {
	argHints["INVITATION_ID"] = "find it with `atmee team invites`, or `atmee invites list` for one sent to you"
	argHints["MEMBER"] = "a user id, username or email: `atmee team members`"
	argHints["EMAIL"] = "who to invite"
	root.PersistentFlags().StringVar(&a.accountFlag, "account", "", "Account (id or name) this one command acts for, over ATMEE_ACCOUNT_ID and the one saved; ignored with an API key")
	pre := root.PersistentPreRun
	root.PersistentPreRun = nil
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if pre != nil {
			pre(cmd, args)
		}
		a.accountFlag = strings.TrimSpace(a.accountFlag)
		// `login --account ""` is login's own flag.
		if a.accountFlag == "" && root.PersistentFlags().Changed("account") {
			return usagef("--account needs an account's id or name (`atmee accounts list`)")
		}
		return nil
	}
	a.resolveAccount = a.resolveMembership
	a.accountFacts = accountFactsOf
	a.errorHint = teamHint
	a.planInstead = lockedPlan
	a.savedBy = "`atmee accounts use` (or `atmee login --account`)"
	a.flagHint = "--account takes the id, name or handle of one of your accounts (`atmee accounts list`)"
	a.pickAccount = "`atmee accounts use` picks one of yours, and `atmee accounts use --default` goes back to the default"
	if c, _, err := root.Find([]string{"login"}); err == nil {
		c.Flags().Lookup("account").Usage = "Account (id, name or handle) to act for, when your login belongs to several (default: the Personal one, or the one picked before; \"\" forgets that pick)"
	}
}

// clean drops control characters from text other people wrote (account and
// user names), which could otherwise rewrite the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

// facts are what GET /v1/account says of the account beyond the public fields.
type facts struct {
	Name        string            `json:"name"`
	Handle      string            `json:"handle"`
	Kind        string            `json:"kind"`
	Role        string            `json:"role"`
	Seats       *api.AccountSeats `json:"seats"`
	MemberCount *int              `json:"memberCount"`
	Locked      bool              `json:"locked"`
	EndsAt      *time.Time        `json:"commitmentEndsAt"`
}

// factFields are the fields of it --json repeats, as the server sent them.
var factFields = []string{"name", "handle", "kind", "role", "seats", "memberCount", "locked", "commitmentEndsAt"}

// accountFactsOf is app.accountFacts: nothing where the server sent no name.
func accountFactsOf(x *api.Account) ([]string, map[string]json.RawMessage) {
	b, _ := json.Marshal(x.Extra)
	var f facts
	if json.Unmarshal(b, &f) != nil || f.Name == "" {
		return nil, nil
	}
	name := clean(f.Name)
	if f.Kind == "team" {
		name += " (team)"
	}
	if f.Handle != "" {
		name += "  @" + clean(f.Handle)
	}
	lines := []string{"Name         " + name}
	if f.Role != "" {
		lines = append(lines, "Role         "+clean(f.Role))
	}
	if f.Seats != nil {
		lines = append(lines, "Seats        "+seatsLine(*f.Seats))
	}
	if f.Locked {
		lines = append(lines, "Locked       no active plan: its owner or an admin picks one in Creator Studio")
	}
	if f.EndsAt != nil {
		lines = append(lines, "Commitment   ends "+day(*f.EndsAt))
	}
	out := map[string]json.RawMessage{}
	for _, k := range factFields {
		if v, ok := x.Extra[k]; ok {
			out[k] = v
		}
	}
	return lines, out
}

// lockedPlan is the plan of a locked account: the API still names the one it
// had, which gives it nothing.
func lockedPlan(x *api.Account) string {
	if string(x.Extra["locked"]) == "true" {
		return "none (locked)"
	}
	return ""
}

func seatsLine(s api.AccountSeats) string {
	line := fmt.Sprintf("%d of %d used", s.Used, s.Limit)
	if s.Pending > 0 {
		line += fmt.Sprintf(" (%d waiting for an answer)", s.Pending)
	}
	return line
}

// teamHint is app.errorHint: what to do about a refusal that its message does
// not say already.
func teamHint(err error) string {
	var e *api.Error
	if !errors.As(err, &e) {
		return ""
	}
	switch e.Code {
	case "plan_required":
		return "its owner or an admin picks the plan in Creator Studio, and `atmee accounts use` switches to another account"
	case "invite_email_mismatch":
		return "sign in as that email with `atmee login`"
	case "account_required":
		return "use --account, ATMEE_ACCOUNT_ID or `atmee accounts use`"
	}
	return ""
}

// userClient is the client of a call about the signed-in user and not an
// account: it names none, so neither a saved account they left nor --account
// can refuse it.
func (a *app) userClient(what string) (*api.Client, error) {
	if a.store.APIKey() != "" {
		return nil, loginOnly(what)
	}
	if err := a.userLogin(); err != nil {
		return nil, err
	}
	cred, err := a.sessionCredential()
	if err != nil {
		return nil, err
	}
	if u, ok := cred.(*userSession); ok {
		u.noAccount = true
	}
	return a.client(cred)
}

// memberships are the signed-in user's accounts.
func (a *app) memberships() ([]api.Membership, error) {
	cl, err := a.userClient("listing your accounts")
	if err != nil {
		return nil, err
	}
	list, err := cl.Accounts(ctx())
	if err != nil {
		return nil, err
	}
	return list.Accounts, nil
}

func loginOnly(what string) error {
	return usagef("%s needs a signed-in user, but an API key is in use (ATMEE_API_KEY, or one saved by `atmee login --api-key`): unset ATMEE_API_KEY and run `atmee login`", what)
}

// resolveMembership turns an account's id or name (or handle) into its id.
// An id needs no lookup: the API refuses one that is not the user's.
func (a *app) resolveMembership(name string) (string, error) {
	if id, err := uuid.Parse(name); err == nil {
		return id.String(), nil
	}
	list, err := a.memberships()
	if err != nil {
		return "", err
	}
	m, err := pickMembership(list, name)
	if err != nil {
		return "", err
	}
	return m.Id, nil
}

// pickMembership finds the one account an id, a name or a handle means.
func pickMembership(list []api.Membership, name string) (*api.Membership, error) {
	var found []api.Membership
	for _, m := range list {
		if strings.EqualFold(m.Id, name) || strings.EqualFold(m.Name, name) ||
			(m.Handle != nil && strings.EqualFold(*m.Handle, strings.TrimPrefix(name, "@"))) {
			found = append(found, m)
		}
	}
	switch len(found) {
	case 1:
		return &found[0], nil
	case 0:
		return nil, usagef("no account of yours is %q. Yours:\n%s", name, choices(list))
	}
	return nil, usagef("%q is the name of several accounts: give the id.\n%s", name, choices(found))
}

func choices(list []api.Membership) string {
	var b strings.Builder
	for i, m := range list {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "  %s  %s (%s)", m.Id, clean(m.Name), m.Role)
	}
	return b.String()
}

// explicitAccount is the account the user named: --account, ATMEE_ACCOUNT_ID
// or the one saved. "" when they named none; the API's default does not count.
func (a *app) explicitAccount() (string, error) {
	if a.accountFlag != "" {
		return a.namedAccount()
	}
	if s := a.store.Session(); s != nil {
		return accountID(*s), nil
	}
	return "", nil
}

// interactive says whether a person can answer a question; tests replace it.
var interactive = func(a *app) bool {
	f, ok := a.in.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// mayChange refuses a change nobody can confirm, before anything is sent.
func (a *app) mayChange(yes bool) error {
	if !yes && !interactive(a) {
		return usagef("not changed: there is no terminal to confirm on. Pass --yes once the person has agreed")
	}
	return nil
}

// startChange is the client and the account of a change to an account's
// people. It says which account on stderr before anything is asked or sent.
func (a *app) startChange(yes bool) (*api.Client, *api.Membership, error) {
	if a.store.APIKey() != "" {
		return nil, nil, loginOnly("managing people")
	}
	if err := a.userLogin(); err != nil {
		return nil, nil, err
	}
	if err := a.mayChange(yes); err != nil {
		return nil, nil, err
	}
	if _, err := a.sessionCredential(); err != nil {
		return nil, nil, err
	}
	id, err := a.explicitAccount()
	if err != nil {
		return nil, nil, err
	}
	if id == "" {
		return nil, nil, usagef("name the account: --account <id or name>, ATMEE_ACCOUNT_ID, or `atmee accounts use <id or name>`. A change to people has no default account")
	}
	list, err := a.memberships()
	if err != nil {
		return nil, nil, err
	}
	var acct *api.Membership
	for i := range list {
		if strings.EqualFold(list[i].Id, id) {
			acct = &list[i]
		}
	}
	if acct == nil {
		return nil, nil, usagef("account %s is not one of yours. Yours:\n%s", clean(id), choices(list))
	}
	cl, err := a.api()
	if err != nil {
		return nil, nil, err
	}
	a.note("Acting on %s (%s).\n", clean(acct.Name), acct.Id)
	return cl, acct, nil
}

// ask confirms a change, unless --yes did.
func (a *app) ask(yes bool, question string) error {
	if yes {
		return nil
	}
	return a.confirm(question + " [y/N]")
}

// askName confirms a change by the account's name, unless --yes did.
func (a *app) askName(yes bool, what string, acct *api.Membership) error {
	if yes {
		return nil
	}
	name := clean(acct.Name)
	ans, err := a.prompt(what+fmt.Sprintf(" Type the account's name (%s) to go on", name), false)
	if err != nil {
		return err
	}
	if ans != name {
		return usagef("not changed: that is not the account's name")
	}
	return nil
}

func ref(r api.AccountRef) string { return fmt.Sprintf("%s (%s)", clean(r.Name), r.Id) }

func (a *app) table(head string, rows func(row func(cells ...string))) {
	w := tabwriter.NewWriter(a.out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, head)
	rows(func(cells ...string) { fmt.Fprintln(w, strings.Join(cells, "\t")) })
	_ = w.Flush()
}

func yesFlag(c *cobra.Command, yes *bool) {
	c.Flags().BoolVar(yes, "yes", false, "Change it without asking (the person already agreed)")
}

// --- accounts ---

func (a *app) accountsCmd() *cobra.Command {
	return group("accounts", "The accounts you belong to, and which one the commands act for (list, use; signed-in user only)",
		a.accountsListCmd(), a.accountsUseCmd())
}

func (a *app) accountsListCmd() *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "list",
		Short: "List the accounts you belong to.",
		Long: "List the accounts you belong to: your Personal account and your teams, with your role, the plan and the seats. " +
			"* marks the one the commands act for. " + teamNeedLogin,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			list, err := a.memberships()
			if err != nil {
				return err
			}
			if jsonOut {
				return a.printJSON(api.Memberships{Accounts: list})
			}
			current, err := a.explicitAccount()
			if err != nil {
				return err
			}
			a.table("\tNAME\tKIND\tROLE\tPLAN\tSEATS\tID", func(row func(...string)) {
				for _, m := range list {
					mark := ""
					if strings.EqualFold(m.Id, current) || (current == "" && m.IsDefault) {
						mark = "*"
					}
					plan := clean(deref(m.Plan.Name))
					if m.Locked {
						plan = "none (locked)"
					}
					row(mark, clean(m.Name), string(m.Kind), string(m.Role), orDash(plan), fmt.Sprintf("%d/%d", m.Seats.Used, m.Seats.Limit), m.Id)
				}
			})
			return nil
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

func (a *app) accountsUseCmd() *cobra.Command {
	var back bool
	c := &cobra.Command{
		Use:   "use [ACCOUNT]",
		Short: "Choose the account the commands act for (an id or a name).",
		Long: "Choose the account the commands act for, by id, name or handle, for the sign-in you have: no browser opens. --default goes " +
			"back to the API's default (your Personal account). --account and ATMEE_ACCOUNT_ID still win for a command or a shell. " + teamNeedLogin,
		Example: `  atmee accounts use "Acme Studio"
  atmee accounts use --default`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if back == (len(args) == 1) {
				return usagef("give an account's id or name, or --default")
			}
			if a.store.APIKey() != "" {
				return loginOnly("choosing an account")
			}
			if err := a.userLogin(); err != nil {
				return err
			}
			if _, err := a.sessionCredential(); err != nil {
				return err
			}
			picked := ""
			var m *api.Membership
			if !back {
				list, err := a.memberships()
				if err != nil {
					return err
				}
				if m, err = pickMembership(list, strings.TrimSpace(args[0])); err != nil {
					return err
				}
				picked = m.Id
			}
			// Read again: the lookup may have renewed and saved the tokens.
			s := a.store.Session()
			if s == nil {
				return errors.New("not signed in: run `atmee login`")
			}
			s.AccountID = picked
			if err := a.store.SaveSession(*s); err != nil {
				return err
			}
			if m == nil {
				a.printf("Commands act for the API's default account again (your Personal account).\n")
			} else {
				a.printf("Commands now act for %s (%s), as %s.\n", clean(m.Name), m.Id, m.Role)
				if m.Locked {
					a.note("It has no active plan: only its people can be managed until its owner or an admin picks one in Creator Studio.\n")
				}
			}
			if creds.EnvAccountID() != "" {
				a.note("ATMEE_ACCOUNT_ID is set and wins over this in this shell.\n")
			}
			return nil
		},
	}
	c.Flags().BoolVar(&back, "default", false, "Go back to the API's default account")
	return c
}

// --- team ---

func (a *app) teamCmd() *cobra.Command {
	return group("team", "The people on an account: members, usage, invitations, roles (signed-in user only)",
		a.teamMembersCmd(), a.teamUsageCmd(), a.teamInvitesCmd(), a.teamInviteCmd(), a.teamRoleCmd(), a.teamRemoveCmd(), a.teamLeaveCmd())
}

func (a *app) teamMembersCmd() *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "members",
		Short: "List the account's members.",
		Long: "List the account's members, the owner first. Emails, last activity and API keys created are the owner's and admins' to see; " +
			"anyone sees their own. " + teamNeedLogin,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cl, err := a.loginAPI("listing members")
			if err != nil {
				return err
			}
			r, err := cl.Members(ctx())
			if err != nil {
				return err
			}
			if jsonOut {
				return a.printJSON(r)
			}
			a.printf("Account  %s\n", ref(r.Account))
			a.table("USER\tEMAIL\tROLE\tJOINED\tLAST ACTIVE\tKEYS\tID", func(row func(...string)) {
				for _, m := range r.Members {
					who, last, keys := orDash(clean(deref(m.Username))), "-", "-"
					if m.IsYou {
						who += " (you)"
					}
					if m.LastActiveAt != nil {
						last = day(*m.LastActiveAt)
					}
					if m.ApiKeysCreated != nil {
						keys = fmt.Sprint(*m.ApiKeysCreated)
					}
					row(who, orDash(clean(deref(m.Email))), string(m.Role), day(m.JoinedAt), last, keys, m.UserId)
				}
			})
			return nil
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

// periodTime reads a date or an RFC 3339 time as the API takes it.
func periodTime(flag, s string) (*string, error) {
	if s == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			v := t.UTC().Format(time.RFC3339)
			return &v, nil
		}
	}
	return nil, usagef("--%s takes a date (2026-11-01) or an RFC 3339 time (2026-11-01T00:00:00Z)", flag)
}

func (a *app) teamUsageCmd() *cobra.Command {
	var from, to string
	var jsonOut bool
	c := &cobra.Command{
		Use:   "usage",
		Short: "Show what each member used of the account.",
		Long: "Show what each member used of the account's credits: the last 30 days, or --from to --to (a date is that day at 00:00 UTC; --to is " +
			"not included). The owner and admins see everyone, a plain member their own row. " + teamNeedLogin,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var p api.UsagePeriod
			var err error
			if p.From, err = periodTime("from", from); err != nil {
				return err
			}
			if p.To, err = periodTime("to", to); err != nil {
				return err
			}
			cl, err := a.loginAPI("usage by member")
			if err != nil {
				return err
			}
			r, err := cl.MemberUsage(ctx(), p)
			if err != nil {
				return err
			}
			if jsonOut {
				return a.printJSON(r)
			}
			a.printf("Account  %s\n", ref(r.Account))
			// The period is asked for in UTC, so it is shown in UTC.
			a.printf("Period   %s to %s (UTC)\n", r.From.UTC().Format("2006-01-02 15:04"), r.To.UTC().Format("2006-01-02 15:04"))
			if len(r.Members) == 0 {
				a.printf("No usage.\n")
				return nil
			}
			a.table("USER\tCREDITS\tSESSIONS\tMINUTES\tCLIPS\tID", func(row func(...string)) {
				for _, m := range r.Members {
					who := orDash(clean(deref(m.Username)))
					if m.UserId == nil {
						who = "(no member)"
					}
					row(who, fmt.Sprintf("%.2f", m.CreditsUsed), fmt.Sprint(m.Sessions), fmt.Sprintf("%.1f", float64(m.SessionSeconds)/60),
						fmt.Sprint(m.Clips), orDash(deref(m.UserId)))
				}
			})
			return nil
		},
	}
	c.Flags().StringVar(&from, "from", "", "Start of the period (default: 30 days before --to)")
	c.Flags().StringVar(&to, "to", "", "End of the period (default: now)")
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

func (a *app) teamInvitesCmd() *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "invites",
		Short: "List the account's invitations (owner or admin).",
		Long: "List the account's invitations that wait for an answer, and the declined ones not cleared yet. A link is only ever emailed to " +
			"the invitee. For invitations sent to you, see `atmee invites list`. " + teamNeedLogin,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cl, err := a.loginAPI("listing invitations")
			if err != nil {
				return err
			}
			r, err := cl.Invitations(ctx())
			if err != nil {
				return err
			}
			if jsonOut {
				return a.printJSON(r)
			}
			a.printf("Account  %s\n", ref(r.Account))
			if len(r.Invitations) == 0 {
				a.printf("No invitations.\n")
				return nil
			}
			a.table("EMAIL\tROLE\tSTATUS\tINVITED BY\tSENT\tEXPIRES\tID", func(row func(...string)) {
				for _, i := range r.Invitations {
					row(clean(i.Email), string(i.Role), string(i.Status), orDash(clean(deref(i.InvitedByUsername))), day(i.CreatedAt), day(i.ExpiresAt), i.Id.String())
				}
			})
			return nil
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

// printSent says what became of an invitation. Its link is in the email only.
func (a *app) printSent(verb string, s *api.SentInvitation, jsonOut bool) error {
	if jsonOut {
		return a.printJSON(s)
	}
	a.printf("%s %s to %s as %s (invitation %s).\n", verb, clean(s.Invitation.Email), ref(s.Account), s.Invitation.Role, s.Invitation.Id)
	if s.EmailSent {
		a.printf("The link was emailed to them.\n")
	} else {
		a.printf("The invitation stands, but its email did not go: `atmee team invite resend %s`, or copy its link in Creator Studio.\n", s.Invitation.Id)
	}
	return nil
}

func (a *app) teamInviteCmd() *cobra.Command {
	var yes, jsonOut bool
	c := &cobra.Command{
		Use:   "invite EMAIL",
		Short: "Invite someone to the account, as a member (owner or admin).",
		Long: "Invite someone to the account by email. They join as a member; an admin is invited in Creator Studio. The link is emailed to " +
			"them and never shown. " + teamWriteNote,
		Example: `  atmee team invite ada@example.com --account "Acme Studio"
  atmee team invite resend INVITATION_ID
  atmee team invite revoke INVITATION_ID`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			email := strings.TrimSpace(args[0])
			if at := strings.Index(email, "@"); at < 1 || at == len(email)-1 || strings.ContainsAny(email, " \t\r\n") {
				return usagef("%q is not an email address", email)
			}
			cl, acct, err := a.startChange(yes)
			if err != nil {
				return err
			}
			if err := a.ask(yes, fmt.Sprintf("Invite %s to %s as a member? They share its credits, avatars and API keys.", clean(email), clean(acct.Name))); err != nil {
				return err
			}
			s, err := cl.Invite(ctx(), email)
			if err != nil {
				return err
			}
			return a.printSent("Invited", s, jsonOut)
		},
	}
	yesFlag(c, &yes)
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	c.AddCommand(a.teamInviteResendCmd(), a.teamInviteRevokeCmd())
	return c
}

func (a *app) teamInviteResendCmd() *cobra.Command {
	var yes, jsonOut bool
	c := &cobra.Command{
		Use:   "resend INVITATION_ID",
		Short: "Email an invitation again, with a fresh link.",
		Long:  "Email an invitation again, with a fresh link; the earlier link stops working. " + teamWriteNote,
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := api.ParseInvitationID(args[0])
			if err != nil {
				return usagef("%v", err)
			}
			cl, acct, err := a.startChange(yes)
			if err != nil {
				return err
			}
			if err := a.ask(yes, fmt.Sprintf("Send invitation %s to %s again?", id, clean(acct.Name))); err != nil {
				return err
			}
			s, err := cl.ResendInvitation(ctx(), id)
			if err != nil {
				return err
			}
			return a.printSent("Sent again:", s, jsonOut)
		},
	}
	yesFlag(c, &yes)
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

func (a *app) teamInviteRevokeCmd() *cobra.Command {
	var yes, jsonOut bool
	c := &cobra.Command{
		Use:   "revoke INVITATION_ID",
		Short: "Revoke a waiting invitation, or clear a declined one.",
		Long:  "Revoke a waiting invitation: its link stops working and its seat is free. A declined one is cleared. " + teamWriteNote,
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := api.ParseInvitationID(args[0])
			if err != nil {
				return usagef("%v", err)
			}
			cl, acct, err := a.startChange(yes)
			if err != nil {
				return err
			}
			if err := a.ask(yes, fmt.Sprintf("Revoke invitation %s to %s?", id, clean(acct.Name))); err != nil {
				return err
			}
			r, err := cl.RevokeInvitation(ctx(), id)
			if err != nil {
				return err
			}
			if jsonOut {
				return a.printJSON(r)
			}
			a.printf("Revoked the invitation of %s to %s.\n", clean(r.Invitation.Email), ref(r.Account))
			return nil
		},
	}
	yesFlag(c, &yes)
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

// findMember is the member an id, a username or an email means.
func findMember(list []api.Member, who string) (*api.Member, error) {
	var found []api.Member
	for _, m := range list {
		if strings.EqualFold(m.UserId, who) || (m.Email != nil && strings.EqualFold(*m.Email, who)) ||
			(m.Username != nil && strings.EqualFold(*m.Username, strings.TrimPrefix(who, "@"))) {
			found = append(found, m)
		}
	}
	switch len(found) {
	case 1:
		return &found[0], nil
	case 0:
		if i := strings.Index(who, "@"); i > 0 && hidesEmails(list) {
			return nil, usagef("no member you can see has the email %q: only the owner and admins see other people's. Give a username or a user id (`atmee team members`)", who)
		}
		return nil, usagef("no member of this account is %q: `atmee team members` lists them", who)
	}
	lines := make([]string, len(found))
	for i, m := range found {
		lines[i] = fmt.Sprintf("  %s  %s (%s)", m.UserId, memberName(&m), m.Role)
	}
	return nil, usagef("%q means several members: give the id.\n%s", who, strings.Join(lines, "\n"))
}

// hidesEmails says whether the list leaves out other people's emails, as it
// does for a plain member.
func hidesEmails(list []api.Member) bool {
	for _, m := range list {
		if !m.IsYou && m.Email == nil {
			return true
		}
	}
	return false
}

func memberName(m *api.Member) string {
	name := clean(deref(m.Username))
	if e := clean(deref(m.Email)); e != "" {
		if name == "" {
			return e
		}
		return name + " <" + e + ">"
	}
	if name == "" {
		return m.UserId
	}
	return name
}

// startMemberChange is startChange with the member the command names.
func (a *app) startMemberChange(yes bool, who string) (*api.Client, *api.Membership, *api.Member, error) {
	cl, acct, err := a.startChange(yes)
	if err != nil {
		return nil, nil, nil, err
	}
	r, err := cl.Members(ctx())
	if err != nil {
		return nil, nil, nil, err
	}
	m, err := findMember(r.Members, strings.TrimSpace(who))
	return cl, acct, m, err
}

func (a *app) teamRoleCmd() *cobra.Command {
	var yes, jsonOut bool
	c := &cobra.Command{
		Use:   "role MEMBER member",
		Short: "Make an admin a member (owner).",
		Long: "Make an admin a member; MEMBER is a user id, a username or an email. Only that way: making someone an admin, and transferring " +
			"the account, happen in Creator Studio. " + teamWriteNote,
		Example: `  atmee team role ada member --account "Acme Studio"`,
		Args:    exactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[1] != "member" {
				return usagef("the role can only be member: making someone an admin happens in Creator Studio")
			}
			cl, acct, m, err := a.startMemberChange(yes, args[0])
			if err != nil {
				return err
			}
			switch {
			case acct.Role != "owner":
				return usagef("only the owner of %s may take the admin role away: you are its %s", clean(acct.Name), acct.Role)
			case m.IsYou && acct.Kind == "personal":
				return usagef("this is your Personal account: you can't change your own role on it")
			case m.IsYou:
				return usagef("you own %s and can't change your own role: transfer it in Creator Studio", clean(acct.Name))
			}
			if err := a.ask(yes, fmt.Sprintf("Make %s (%s) a member of %s?", memberName(m), m.Role, clean(acct.Name))); err != nil {
				return err
			}
			r, err := cl.DemoteMember(ctx(), m.UserId)
			if err != nil {
				return err
			}
			if jsonOut {
				return a.printJSON(r)
			}
			a.printf("%s is now a %s of %s.\n", memberName(m), r.Member.Role, ref(r.Account))
			return nil
		},
	}
	yesFlag(c, &yes)
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

func (a *app) teamRemoveCmd() *cobra.Command {
	var yes, jsonOut bool
	c := &cobra.Command{
		Use:   "remove MEMBER",
		Short: "Remove a member from the account (owner or admin).",
		Long: "Remove someone from the account and email them that; MEMBER is a user id, a username or an email. What they made stays with the " +
			"account, API keys included. Asks for the account's name. " + teamWriteNote,
		Example: `  atmee team remove ada --account "Acme Studio"`,
		Args:    exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, acct, m, err := a.startMemberChange(yes, args[0])
			if err != nil {
				return err
			}
			switch {
			case m.Role == "owner" && m.IsYou && acct.Kind == "personal":
				return usagef("that is you, and this is your Personal account: you can't leave it or be removed")
			case m.Role == "owner" && m.IsYou:
				return usagef("that is you, the owner: an owner can't leave or be removed. Transfer or delete the team in Creator Studio first")
			case m.Role == "owner":
				return usagef("that is the owner, who can't be removed")
			case m.IsYou:
				return usagef("that is you: use `atmee team leave`")
			}
			if err := a.askName(yes, fmt.Sprintf("Remove %s (%s) from %s?", memberName(m), m.Role, clean(acct.Name)), acct); err != nil {
				return err
			}
			r, err := cl.RemoveMember(ctx(), m.UserId)
			if err != nil {
				return err
			}
			if jsonOut {
				return a.printJSON(r)
			}
			a.printf("Removed %s from %s. The API keys they created keep working until revoked (`atmee keys list`).\n", memberName(m), ref(r.Account))
			if !r.EmailSent {
				a.printf("The email telling them did not go.\n")
			}
			return nil
		},
	}
	yesFlag(c, &yes)
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

func (a *app) teamLeaveCmd() *cobra.Command {
	var yes, jsonOut bool
	c := &cobra.Command{
		Use:   "leave",
		Short: "Leave the account.",
		Long:  "Leave the account. The owner can't: they transfer or delete it in Creator Studio. Asks for the account's name. " + teamWriteNote,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cl, acct, err := a.startChange(yes)
			if err != nil {
				return err
			}
			switch {
			case acct.Role == "owner" && acct.Kind == "personal":
				return usagef("this is your Personal account, which can't be left")
			case acct.Role == "owner":
				return usagef("you are the owner of %s: an owner can't leave. Transfer or delete the team in Creator Studio first", clean(acct.Name))
			}
			if err := a.askName(yes, fmt.Sprintf("Leave %s? You need a new invitation to come back.", clean(acct.Name)), acct); err != nil {
				return err
			}
			r, err := cl.LeaveAccount(ctx())
			if err != nil {
				return err
			}
			// A saved account that is no longer yours would fail every call.
			if s := a.store.Session(); s != nil && strings.EqualFold(s.AccountID, r.Account.Id) {
				s.AccountID = ""
				if err := a.store.SaveSession(*s); err != nil {
					return err
				}
				a.note("Commands act for the API's default account again (your Personal account).\n")
			}
			if jsonOut {
				return a.printJSON(r)
			}
			a.printf("You left %s.\n", ref(r.Account))
			return nil
		},
	}
	yesFlag(c, &yes)
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

// --- invites ---

func (a *app) invitesCmd() *cobra.Command {
	return group("invites", "The invitations sent to you (list, accept, decline; signed-in user only)",
		a.invitesListCmd(), a.invitesAcceptCmd(), a.invitesDeclineCmd())
}

func (a *app) invitesListCmd() *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "list",
		Short: "List the invitations that wait for your answer.",
		Long:  "List the invitations sent to your confirmed email that wait for your answer. " + teamNeedLogin,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cl, err := a.userClient("listing your invitations")
			if err != nil {
				return err
			}
			r, err := cl.MyInvitations(ctx())
			if err != nil {
				return err
			}
			if jsonOut {
				return a.printJSON(r)
			}
			if len(r.Invitations) == 0 {
				a.printf("No invitations.\n")
				return nil
			}
			a.table("ACCOUNT\tKIND\tROLE\tINVITED BY\tSENT\tEXPIRES\tID", func(row func(...string)) {
				for _, i := range r.Invitations {
					row(clean(i.Account.Name), string(i.Kind), string(i.Role), orDash(clean(deref(i.InvitedByUsername))), day(i.CreatedAt), day(i.ExpiresAt), i.Id.String())
				}
			})
			return nil
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

// startAnswer is the client for answering an invitation, and what it is to.
// The invitation names the account, so none other is named.
// waiting is false for one that no longer waits for an answer.
func (a *app) startAnswer(yes bool, arg string) (cl *api.Client, id uuid.UUID, what string, waiting bool, err error) {
	id, err = api.ParseInvitationID(arg)
	if err != nil {
		return nil, id, "", false, usagef("%v", err)
	}
	if err := a.mayChange(yes); err != nil {
		return nil, id, "", false, err
	}
	cl, err = a.userClient("answering an invitation")
	if err != nil {
		return nil, id, "", false, err
	}
	mine, err := cl.MyInvitations(ctx())
	if err != nil {
		return nil, id, "", false, err
	}
	for _, i := range mine.Invitations {
		if i.Id == id {
			what := fmt.Sprintf("%s as %s", ref(i.Account), i.Role)
			a.note("The invitation is to %s.\n", what)
			return cl, id, what, true, nil
		}
	}
	// One already answered, or someone else's: the API says which.
	return cl, id, "the account of invitation " + id.String(), false, nil
}

func (a *app) invitesAcceptCmd() *cobra.Command {
	var yes, jsonOut bool
	c := &cobra.Command{
		Use:   "accept INVITATION_ID",
		Short: "Accept an invitation sent to you.",
		Long: "Accept an invitation sent to you and join its account. Asks first; --yes answers for you, and without a terminal it is required. " +
			teamNeedLogin,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, id, what, waiting, err := a.startAnswer(yes, args[0])
			if err != nil {
				return err
			}
			if err := a.ask(yes, "Join "+what+"?"); err != nil {
				return err
			}
			r, err := cl.AcceptInvitation(ctx(), id)
			if err != nil {
				return err
			}
			if jsonOut {
				return a.printJSON(r)
			}
			role := ""
			if r.Role != nil {
				role = " as " + string(*r.Role)
			}
			verb := "You joined"
			if !waiting {
				// The API answers one accepted before again, to a member.
				verb = "You are already in"
			}
			a.printf("%s %s%s. Act for it with `atmee accounts use %s`.\n", verb, ref(r.Account), role, r.Account.Id)
			return nil
		},
	}
	yesFlag(c, &yes)
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

func (a *app) invitesDeclineCmd() *cobra.Command {
	var yes, jsonOut bool
	c := &cobra.Command{
		Use:   "decline INVITATION_ID",
		Short: "Decline an invitation sent to you.",
		Long: "Decline an invitation sent to you; the account sees that. Asks first; --yes answers for you, and without a terminal it is required. " +
			teamNeedLogin,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, id, what, _, err := a.startAnswer(yes, args[0])
			if err != nil {
				return err
			}
			if err := a.ask(yes, "Decline the invitation to "+what+"?"); err != nil {
				return err
			}
			r, err := cl.DeclineInvitation(ctx(), id)
			if err != nil {
				return err
			}
			if jsonOut {
				return a.printJSON(r)
			}
			a.printf("You declined the invitation to %s.\n", ref(r.Account))
			return nil
		},
	}
	yesFlag(c, &yes)
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}
