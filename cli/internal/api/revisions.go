package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/Atmanity/atmee-toolkit/cli/internal/revisionapi"
)

// An avatar's change history: its revisions, and restoring one.
type (
	Revisions      = revisionapi.AvatarRevisionList
	Revision       = revisionapi.AvatarRevision
	RevisionDetail = revisionapi.AvatarRevisionDetail
	RevisionActor  = revisionapi.AvatarRevisionActor
	RevisionChange = revisionapi.AvatarRevisionChange
	RestorablePart = revisionapi.AvatarRestorablePart
	RestoreResult  = revisionapi.AvatarRestoreResult
)

// RestoreParts are the parts a restore names; "all" is everything.
var RestoreParts = []string{"all", "profile", "persona", "knowledge", "voice", "look", "preview", "capture", "sharing", "conductor"}

// MaxRestoreNote is the longest note a restore takes, in characters.
const MaxRestoreNote = 280

// CodeNoRevisions stands for the 404 of a server without the history routes.
const CodeNoRevisions = "revisions_unavailable"

// revisions is the client of the history routes, sending as c.gen does.
func (c *Client) revisions() (*revisionapi.ClientWithResponses, error) {
	return revisionapi.NewClientWithResponses(c.BaseURL, revisionapi.WithHTTPClient(c.http), revisionapi.WithRequestEditorFn(c.sign))
}

// revisionAnswer decodes an answer of a history route. A path the server
// does not have (the history is off there) answers 404 without a code.
func revisionAnswer[T any](resp *http.Response, body []byte, err error) (*T, error) {
	out, err := decode[T](resp, body, err)
	var e *Error
	if errors.As(err, &e) && e.Status == http.StatusNotFound && (e.Code == "" || e.Code == "not_found") {
		return nil, &Error{Status: e.Status, Code: CodeNoRevisions, Message: "this Avatar API does not keep avatar history"}
	}
	return out, err
}

// ListRevisions is a page of the avatar's history, newest first. before and
// limit are left out when 0.
func (c *Client) ListRevisions(ctx context.Context, avatarID string, before, limit int) (*Revisions, error) {
	id, err := ParseID(avatarID)
	if err != nil {
		return nil, err
	}
	h, err := c.revisions()
	if err != nil {
		return nil, err
	}
	var p revisionapi.ListAvatarRevisionsParams
	if before > 0 {
		p.Before = &before
	}
	if limit > 0 {
		p.Limit = &limit
	}
	r, err := h.ListAvatarRevisionsWithResponse(ctx, id, &p)
	if r == nil {
		return nil, err
	}
	return revisionAnswer[Revisions](r.HTTPResponse, r.Body, err)
}

// GetRevision is one revision in full: the avatar then and now, and which
// parts can be restored.
func (c *Client) GetRevision(ctx context.Context, avatarID string, revision int) (*RevisionDetail, error) {
	id, err := ParseID(avatarID)
	if err != nil {
		return nil, err
	}
	h, err := c.revisions()
	if err != nil {
		return nil, err
	}
	r, err := h.GetAvatarRevisionWithResponse(ctx, id, revision)
	if r == nil {
		return nil, err
	}
	return revisionAnswer[RevisionDetail](r.HTTPResponse, r.Body, err)
}

// RestoreRevision brings parts of a revision back, as a new revision. It is
// sent once: after a network failure the error says what to check first.
// expected (the revision the caller read) is left out when negative.
func (c *Client) RestoreRevision(ctx context.Context, avatarID string, revision int, parts []string, expected int, note string) (*RestoreResult, error) {
	id, err := ParseID(avatarID)
	if err != nil {
		return nil, err
	}
	h, err := c.revisions()
	if err != nil {
		return nil, err
	}
	body := revisionapi.AvatarRestoreRequest{}
	for _, p := range parts {
		body.Parts = append(body.Parts, revisionapi.AvatarRestoreRequestParts(p))
	}
	if expected >= 0 {
		body.ExpectedRevision = &expected
	}
	if note != "" {
		body.Note = &note
	}
	r, err := h.RestoreAvatarRevisionWithResponse(ctx, id, revision, body)
	if r == nil {
		return nil, sentOnce(err, "check `atmee avatars revisions list "+avatarID+"`")
	}
	return revisionAnswer[RestoreResult](r.HTTPResponse, r.Body, err)
}
