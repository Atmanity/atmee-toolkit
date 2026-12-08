package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/Atmanity/atmee-toolkit/cli/internal/teamapi"
)

// The accounts of a signed-in user and the people on them. No answer carries
// an invitation's link or token, and the types have no field for one.
type (
	Membership     = teamapi.AccountChoice
	Memberships    = teamapi.AccountChoices
	Members        = teamapi.AccountMembers
	Member         = teamapi.AccountMember
	MemberUsage    = teamapi.AccountUsage
	Invitations    = teamapi.AccountInvitations
	SentInvitation = teamapi.SentInvitation
	InvitationDone = teamapi.InvitationChange
	MemberChange   = teamapi.MemberChange
	MemberRemoval  = teamapi.MemberRemoval
	AccountLeft    = teamapi.AccountLeft
	AccountJoined  = teamapi.AccountJoined
	MyInvitations  = teamapi.MyInvitations
	InvitationNo   = teamapi.InvitationDeclined
	AccountRef     = teamapi.AccountRef
	AccountSeats   = teamapi.AccountSeats
	UsagePeriod    = teamapi.GetAccountUsageParams
)

// team is the client of the team routes, sending as c.gen does.
func (c *Client) team() (*teamapi.ClientWithResponses, error) {
	return teamapi.NewClientWithResponses(c.BaseURL, teamapi.WithHTTPClient(c.http), teamapi.WithRequestEditorFn(c.sign))
}

// CodeNoTeams stands for the 404 of a server without the team routes.
const CodeNoTeams = "teams_unavailable"

// teamAnswer decodes an answer of a team route. A path the server does not
// have answers 404 without a code.
func teamAnswer[T any](resp *http.Response, body []byte, err error) (*T, error) {
	out, err := decode[T](resp, body, err)
	var e *Error
	if errors.As(err, &e) && e.Status == http.StatusNotFound && (e.Code == "" || e.Code == "not_found" || e.Code == "teams_disabled") {
		return nil, &Error{Status: e.Status, Code: CodeNoTeams, Message: "this Avatar API does not offer accounts and teams"}
	}
	if e != nil && e.Code == "account_required" {
		e.Message = "name the account: there is no default here"
	}
	return out, err
}

func parseTeamID(what, s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return id, fmt.Errorf("%q is not %s's id (a UUID)", s, what)
	}
	return id, nil
}

// ParseInvitationID validates an invitation id before any request.
func ParseInvitationID(s string) (uuid.UUID, error) { return parseTeamID("an invitation", s) }

// Accounts are the accounts the signed-in user belongs to.
func (c *Client) Accounts(ctx context.Context) (*Memberships, error) {
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.ListAccountsWithResponse(ctx)
	if r == nil {
		return nil, err
	}
	return teamAnswer[Memberships](r.HTTPResponse, r.Body, err)
}

// Members are the account's members, the owner first.
func (c *Client) Members(ctx context.Context) (*Members, error) {
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.ListAccountMembersWithResponse(ctx)
	if r == nil {
		return nil, err
	}
	return teamAnswer[Members](r.HTTPResponse, r.Body, err)
}

// MemberUsage is what each member used of the account.
func (c *Client) MemberUsage(ctx context.Context, p UsagePeriod) (*MemberUsage, error) {
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.GetAccountUsageWithResponse(ctx, &p)
	if r == nil {
		return nil, err
	}
	return teamAnswer[MemberUsage](r.HTTPResponse, r.Body, err)
}

// Invitations are the account's open and declined invitations.
func (c *Client) Invitations(ctx context.Context) (*Invitations, error) {
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.ListAccountInvitationsWithResponse(ctx)
	if r == nil {
		return nil, err
	}
	return teamAnswer[Invitations](r.HTTPResponse, r.Body, err)
}

// The changes below are sent once: after a network failure the error says
// what to check first.
const (
	checkInvites = "check `atmee team invites`"
	checkMembers = "check `atmee team members`"
	checkMine    = "check `atmee accounts list`"
)

// Invite invites an email to the account, as a member.
func (c *Client) Invite(ctx context.Context, email string) (*SentInvitation, error) {
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.InviteAccountMemberWithResponse(ctx, teamapi.InviteRequest{Email: email})
	if r == nil {
		return nil, sentOnce(err, checkInvites)
	}
	return teamAnswer[SentInvitation](r.HTTPResponse, r.Body, err)
}

// ResendInvitation emails the invitee a fresh link.
func (c *Client) ResendInvitation(ctx context.Context, id uuid.UUID) (*SentInvitation, error) {
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.ResendAccountInvitationWithResponse(ctx, id)
	if r == nil {
		return nil, sentOnce(err, checkInvites)
	}
	return teamAnswer[SentInvitation](r.HTTPResponse, r.Body, err)
}

// RevokeInvitation revokes a waiting invitation, or clears a declined one.
func (c *Client) RevokeInvitation(ctx context.Context, id uuid.UUID) (*InvitationDone, error) {
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.RevokeAccountInvitationWithResponse(ctx, id)
	if r == nil {
		return nil, sentOnce(err, checkInvites)
	}
	return teamAnswer[InvitationDone](r.HTTPResponse, r.Body, err)
}

// DemoteMember makes an admin a member, the only change of role there is here.
func (c *Client) DemoteMember(ctx context.Context, userID string) (*MemberChange, error) {
	id, err := parseTeamID("a member", userID)
	if err != nil {
		return nil, err
	}
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.SetAccountMemberRoleWithResponse(ctx, id, teamapi.MemberRoleRequest{Role: "member"})
	if r == nil {
		return nil, sentOnce(err, checkMembers)
	}
	return teamAnswer[MemberChange](r.HTTPResponse, r.Body, err)
}

// RemoveMember takes someone off the account.
func (c *Client) RemoveMember(ctx context.Context, userID string) (*MemberRemoval, error) {
	id, err := parseTeamID("a member", userID)
	if err != nil {
		return nil, err
	}
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.RemoveAccountMemberWithResponse(ctx, id)
	if r == nil {
		return nil, sentOnce(err, checkMembers)
	}
	return teamAnswer[MemberRemoval](r.HTTPResponse, r.Body, err)
}

// LeaveAccount takes the signed-in user off the account.
func (c *Client) LeaveAccount(ctx context.Context) (*AccountLeft, error) {
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.LeaveAccountWithResponse(ctx)
	if r == nil {
		return nil, sentOnce(err, checkMine)
	}
	return teamAnswer[AccountLeft](r.HTTPResponse, r.Body, err)
}

// MyInvitations are the invitations sent to the signed-in user.
func (c *Client) MyInvitations(ctx context.Context) (*MyInvitations, error) {
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.ListMyInvitationsWithResponse(ctx)
	if r == nil {
		return nil, err
	}
	return teamAnswer[MyInvitations](r.HTTPResponse, r.Body, err)
}

// AcceptInvitation joins the account.
func (c *Client) AcceptInvitation(ctx context.Context, id uuid.UUID) (*AccountJoined, error) {
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.AcceptInvitationWithResponse(ctx, id)
	if r == nil {
		return nil, sentOnce(err, checkMine)
	}
	return teamAnswer[AccountJoined](r.HTTPResponse, r.Body, err)
}

// DeclineInvitation turns an invitation down.
func (c *Client) DeclineInvitation(ctx context.Context, id uuid.UUID) (*InvitationNo, error) {
	t, err := c.team()
	if err != nil {
		return nil, err
	}
	r, err := t.DeclineInvitationWithResponse(ctx, id)
	if r == nil {
		return nil, sentOnce(err, "check `atmee invites list`")
	}
	return teamAnswer[InvitationNo](r.HTTPResponse, r.Body, err)
}
