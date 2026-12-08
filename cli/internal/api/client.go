// Package api wraps the generated Avatar API client with what every command
// needs: the API key or sign-in, error mapping, X-RateLimit quota, and calls that start
// GPU work or pay sent without blind resends.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Atmanity/atmee-toolkit/cli/internal/avatarapi"
	"github.com/Atmanity/atmee-toolkit/cli/internal/webpage"
	"github.com/google/uuid"
)

// DefaultBaseURL is production; ATMEE_BASE_URL points the CLI elsewhere, such
// as the local mock http://localhost:8091.
const DefaultBaseURL = "https://api.atmanity.us"

const (
	// MaxCandidatesPerRequest mirrors the API so mistakes fail before a request.
	MaxCandidatesPerRequest = 10
	// MaxPrimeTextChars bounds a v2 preview message (Unicode code points; ~30 s).
	MaxPrimeTextChars = 300
	// JoinWaitTimeout covers a cold v2 pool before the avatar joins a room,
	// and the retries while it warms up.
	JoinWaitTimeout = 10 * time.Minute

	inProgressWaits = 15
)

// Client is the Avatar API for one key or signed-in user.
type Client struct {
	BaseURL string
	gen     *avatarapi.ClientWithResponses
	// http and sign are what gen sends with, for clients of routes outside
	// the generated Avatar API client.
	http *http.Client
	sign func(context.Context, *http.Request) error
	// Sleep is time.Sleep; tests replace it.
	Sleep func(time.Duration)
	// InProgressSleep is the pause before re-sending a request whose first
	// attempt is still running (409 idempotency_key_in_progress).
	InProgressSleep time.Duration
	// MockScenario is sent as X-Mock-Scenario on every request (the local
	// mock's failure injection; production ignores it).
	MockScenario string
	// JoinTimeout bounds each attempt of an avatar-only session start that
	// waits for the join; New sets JoinWaitTimeout.
	JoinTimeout time.Duration
	// WarmingTimeout bounds the resends of an avatar-only start while a v2
	// avatar warms up, counted from the first send. It is a budget of its
	// own: an attempt sent near its end still gets all of JoinTimeout to
	// join. New sets JoinWaitTimeout.
	WarmingTimeout time.Duration
	// OnWarming, when set, hears each wait before an avatar-only start of a
	// v2 avatar is sent again after 503 avatar_warming.
	OnWarming func(wait time.Duration)
	// now is time.Now; tests replace it.
	now func() time.Time
	// sleepCtx is the warming wait: it ends early with ctx's error once ctx
	// is done, so a cancelled start does not sit out a Retry-After. Tests
	// replace it.
	sleepCtx func(ctx context.Context, d time.Duration) error
}

// sleepCtx waits d, or until ctx is done (returning ctx's error).
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Credential signs each request: an API key, or a signed-in user's token.
type Credential interface {
	Authorize(ctx context.Context, r *http.Request) error
}

// APIKey sends the key as X-Api-Key.
type APIKey string

func (k APIKey) Authorize(_ context.Context, r *http.Request) error {
	r.Header.Set("X-Api-Key", string(k))
	return nil
}

// New returns a client for baseURL that signs requests with cred.
func New(baseURL string, cred Credential, timeout time.Duration) (*Client, error) {
	if k, ok := cred.(APIKey); cred == nil || (ok && strings.TrimSpace(string(k)) == "") {
		return nil, errors.New("not signed in: run `atmee login`, or set ATMEE_API_KEY (create one in Atmee Studio -> API keys)")
	}
	baseURL = strings.TrimRight(baseURL, "/")
	c := &Client{BaseURL: baseURL, Sleep: time.Sleep, InProgressSleep: 2 * time.Second, JoinTimeout: JoinWaitTimeout, WarmingTimeout: JoinWaitTimeout, now: time.Now, sleepCtx: sleepCtx}
	c.http = &http.Client{Transport: defaultTimeout{http.DefaultTransport, timeout}}
	c.sign = func(ctx context.Context, r *http.Request) error {
		if err := cred.Authorize(ctx, r); err != nil {
			return err
		}
		if c.MockScenario != "" {
			r.Header.Set("X-Mock-Scenario", c.MockScenario)
		}
		return nil
	}
	gen, err := avatarapi.NewClientWithResponses(baseURL,
		avatarapi.WithHTTPClient(c.http), avatarapi.WithRequestEditorFn(c.sign))
	if err != nil {
		return nil, err
	}
	c.gen = gen
	return c, nil
}

// Error is a non-2xx answer from the Avatar API.
type Error struct {
	Status  int
	Code    string
	Message string
	// Set on 409 (request_in_progress), 429 rate_limited (reason pending_cap)
	// and 503: the seconds from Retry-After.
	Reason     string
	RetryAfter int
	// What a refused share, statement or monetization change found (see
	// ProfileRefusal in the spec): the fields public still needs, the
	// plan's cap on monetized avatars and how many are, the payout
	// account's status, the sponsor pool's credits, the moderation state.
	Missing                 []string
	Cap, MonetizingAvatars  *int
	PayoutsStatus           string
	SponsorPoolMicrocredits int64
	ModerationState         string
	// Accounts are the accounts a 409 account_ambiguous offers.
	Accounts []AccountChoice
	// A 409 refusing a change made on an older read, when the API knows:
	// the avatar's revision now and who saved it.
	CurrentRevision *int
	SavedBy         *SavedBy
	// A 422 refusing one part of a change: the part (Reason says why).
	Part string
	// A 503 saved_incomplete: whether the whole change is saved, and the
	// step after the save that failed (config, persona, rebuild, read_back).
	Saved *bool
	Step  string
}

// SavedBy is who saved the revision a change made on an older read ran
// into; Label is empty when the API has no name for them.
type SavedBy struct {
	Label  string     `json:"label"`
	Source string     `json:"source"`
	At     *time.Time `json:"at"`
}

// CodeSavedIncomplete answers an edit that was saved (in part, when Saved
// is false) but whose next step failed; sending the same edit again is safe.
const CodeSavedIncomplete = "saved_incomplete"

// CodeAccountAmbiguous refuses a user of several accounts who named none,
// when the API cannot tell which one is Personal.
const CodeAccountAmbiguous = "account_ambiguous"

// CodeAccountNotAllowed refuses a user who named an account they may not act for.
const CodeAccountNotAllowed = "account_not_allowed"

// AccountChoice is an account a signed-in user may act for; Username is
// empty when the account has none.
type AccountChoice struct {
	ID       string `json:"id"`
	Username string `json:"username,omitempty"`
}

func (e *Error) Error() string {
	msg := e.Message
	if (e.Status == 429 || e.Status == 503) && e.RetryAfter > 0 {
		msg += " (retry in " + WaitText(e.RetryAfter) + ")"
	}
	if e.Code != "" {
		return fmt.Sprintf("%d %s: %s", e.Status, e.Code, msg)
	}
	return fmt.Sprintf("%d: %s", e.Status, msg)
}

// WaitText is a wait for a person: seconds under two minutes, then minutes
// and hours, rounded up.
func WaitText(seconds int) string {
	if seconds < 120 {
		return fmt.Sprintf("%ds", seconds)
	}
	m := (seconds + 59) / 60
	switch {
	case m < 60:
		return fmt.Sprintf("%dm", m)
	case m%60 == 0:
		return fmt.Sprintf("%dh", m/60)
	}
	return fmt.Sprintf("%dh %dm", m/60, m%60)
}

// plainAccountMessage is an account refusal's message for a person: the API's
// names the header, which is the CLI's to send. named is what it sent.
func plainAccountMessage(code, named, msg string) string {
	switch {
	case code == CodeAccountNotAllowed && named != "":
		return fmt.Sprintf("this login may not act for the account %q", named)
	case code == CodeAccountAmbiguous && strings.Contains(msg, "X-Account-Id"):
		return "this login may act for more than one account, and the API could not tell which one is Personal"
	}
	return msg
}

// check turns a non-2xx response into *Error.
func check(resp *http.Response, body []byte) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	var b struct {
		Error   string `json:"error"`
		Code    any    `json:"code"`
		Message string `json:"message"`
		// A string on most errors; an object on some (a view-only
		// refusal's cause and required plan), whose message says it all.
		Detail json.RawMessage `json:"detail"`
		Reason string          `json:"reason"`

		Missing                 []string `json:"missing"`
		Cap                     *int     `json:"cap"`
		MonetizingAvatars       *int     `json:"monetizingAvatars"`
		PayoutsStatus           string   `json:"payoutsStatus"`
		SponsorPoolMicrocredits int64    `json:"sponsorPoolMicrocredits"`
		ModerationState         string   `json:"moderationState"`

		Accounts json.RawMessage `json:"accounts"`

		CurrentRevision *int     `json:"currentRevision"`
		SavedBy         *SavedBy `json:"savedBy"`
		Part            string   `json:"part"`
		Saved           *bool    `json:"saved"`
		Step            string   `json:"step"`
		// Seconds, as in Retry-After.
		RetryAfterSeconds int `json:"retry_after_seconds"`
	}
	_ = json.Unmarshal(body, &b)
	e := &Error{Status: resp.StatusCode, Code: b.Error, Message: b.Message, Reason: b.Reason,
		Missing: b.Missing, Cap: b.Cap, MonetizingAvatars: b.MonetizingAvatars, PayoutsStatus: b.PayoutsStatus,
		SponsorPoolMicrocredits: b.SponsorPoolMicrocredits, ModerationState: b.ModerationState,
		CurrentRevision: b.CurrentRevision, SavedBy: b.SavedBy, Part: b.Part, Saved: b.Saved, Step: b.Step}
	if e.Code == "" {
		if s, ok := b.Code.(string); ok {
			e.Code = s
		}
	}
	if e.Code == CodeAccountAmbiguous {
		_ = json.Unmarshal(b.Accounts, &e.Accounts)
	}
	if e.Message == "" {
		_ = json.Unmarshal(b.Detail, &e.Message)
	}
	// The OpenAPI validator appends the schema and value; the first line is
	// the useful part.
	if i := strings.Index(e.Message, "\nSchema:"); i >= 0 {
		e.Message = strings.TrimSpace(e.Message[:i])
	}
	if e.Message == "" && webpage.Is(resp.Header.Get("Content-Type"), body) {
		e.Message = webpage.Message(e.Status)
	}
	if e.Message == "" {
		e.Message = strings.TrimSpace(string(body))
	}
	named := ""
	if resp.Request != nil {
		named = resp.Request.Header.Get("X-Account-Id")
	}
	e.Message = plainAccountMessage(e.Code, named, e.Message)
	if e.Status == 401 && e.Message == "" {
		e.Message = "missing or invalid API key or sign-in"
	}
	if e.Status == 429 && e.Code == "" {
		e.Code = "rate_limited"
	}
	if e.Status == 409 || e.Status == 429 || e.Status == 503 {
		// A full or cold pool (503) says when to come back, like a capture limit.
		e.RetryAfter, _ = strconv.Atoi(resp.Header.Get("Retry-After"))
		if e.RetryAfter == 0 {
			e.RetryAfter = b.RetryAfterSeconds
		}
	}
	return e
}

// Quota is the account's capture room from X-RateLimit-* headers: Limit
// captures may be queued or running at once, and Remaining more fit now.
type Quota struct {
	Limit     int `json:"limit"`
	Remaining int `json:"remaining"`
}

func quotaOf(h http.Header) *Quota {
	if h.Get("X-RateLimit-Limit") == "" {
		return nil
	}
	q := &Quota{}
	q.Limit, _ = strconv.Atoi(h.Get("X-RateLimit-Limit"))
	q.Remaining, _ = strconv.Atoi(h.Get("X-RateLimit-Remaining"))
	return q
}

// sentOnce marks a transport failure of a GPU-starting call that carries no
// key: the request may have arrived, so a blind resend could start the work
// twice. The CLI does not resend; the error says what to check first.
func sentOnce(err error, check string) error {
	var apiErr *Error
	if err == nil || errors.As(err, &apiErr) {
		return err
	}
	return fmt.Errorf("%w (it may have reached the server; %s before retrying)", err, check)
}

// idempotent runs a paying call with one Idempotency-Key.
// It waits out a first attempt the server reports still running (409
// in_progress). It does not re-send after a network failure, where it cannot
// tell whether the first attempt arrived; the error carries the key instead,
// so a deliberate retry can reuse it and get the first result back.
func idempotent[T any](c *Client, key string, call func(key string) (T, error)) (T, error) {
	if key == "" {
		key = uuid.NewString()
	}
	waits := 0
	for {
		out, err := call(key)
		if err == nil {
			return out, nil
		}
		var apiErr *Error
		switch {
		case errors.As(err, &apiErr):
			if apiErr.Code != "idempotency_key_in_progress" {
				return out, err
			}
			if waits >= inProgressWaits {
				return out, fmt.Errorf("%w (still running; reuse Idempotency-Key %s to get its result)", err, key)
			}
			waits++
			c.Sleep(c.InProgressSleep)
		default: // transport error: the request may or may not have arrived
			return out, fmt.Errorf("%w (it may have reached the server; check before retrying, and reuse Idempotency-Key %s)", err, key)
		}
	}
}
