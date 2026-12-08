# CLI Reference

`atmee` is a single Go binary, released with the plugin as prebuilt binaries
that the toolkit's `install.sh` installs, and as source that `go install` builds. Avatar commands use the
public Avatar API as a signed-in user (`atmee login`) or with an API key. To install it
and get started, see the [README](../README.md#install). For building an app around an
avatar (sessions, app tools, agendas), see the `build-avatar-app` skill's
[references](../plugins/atmee/skills/build-avatar-app/references/). Every command also has
`--help`.

## Configuration

| Variable | Default | Used by |
|---|---|---|
| `ATMEE_BASE_URL` | `https://api.atmanity.us` (local mock `http://localhost:8091`) | every command that calls the API, and `atmee login` |
| `ATMEE_API_KEY` | the key saved by `atmee login --api-key` | every command that calls the API |
| `ATMEE_ACCOUNT_ID` | the account chosen with `atmee login --account`, else the API's default (your only account, or your Personal one) | a signed-in user who belongs to several accounts; ignored with an API key |
| `ATMEE_HOME` | `~/.atmee` | where the saved sign-in or key lives |
| `ATMEE_NO_BROWSER` | unset | print the sign-in and candidate picker addresses instead of opening a browser |

The saved sign-in or key lives in `~/.atmee/credentials.json` (mode 600); saving one
replaces the other. `ATMEE_API_KEY`, when set, wins over both.

## Auth

```bash
atmee login [--account <id>] [--no-browser] [--json]   # sign in with the browser
atmee login --api-key [--json]  # or: prompt (hidden) for an Avatar API key and save it
atmee whoami [--json]          # who the commands act as, the server, and from the API: the user and account, or the key's name, scopes, avatar, spend cap
atmee logout                   # remove the saved sign-in or key from this machine
```

`atmee logout` forgets the sign-in on this machine. It stays listed in your account settings
on atmee.ai (Connected agents, or Connected apps) until you revoke it there.

`atmee login` prints `Signed in as <email> -> <base URL>`, the account id (the API returns
no account name) and how that account was picked. It is the
same sign-in as the MCP server's: it finds the Avatar API's
authorization server (`/.well-known/oauth-protected-resource`), registers the CLI there
for a `127.0.0.1` redirect, opens the sign-in page with PKCE, and saves the tokens. The
commands then act as you, on your account (`Authorization: Bearer`); the access token is
renewed before it expires. A login that belongs to several accounts acts for the Personal
one, unless you pick another with `--account` or `ATMEE_ACCOUNT_ID` (sent as
`X-Account-Id`). Signing in again as the same user on the same API keeps the `--account`
you picked, unless you may no longer act for it; another user starts from the default,
and so does `atmee login --account ""`. Only when the API can't tell which account is
Personal does it answer `409 account_ambiguous`: the CLI then lists your accounts. A sign-in is for the
`ATMEE_BASE_URL` it was made against: set `ATMEE_BASE_URL` first, and sign in again to use
another API. An account the API refuses is not saved: `login` says so and exits 1, signed in
on the default account. The sign-in must finish within 5 minutes. `--no-browser` prints the link
instead of opening it; the page redirects to `127.0.0.1` on the machine running `atmee`,
so open it in a browser on that machine (or forward the port).

`whoami` reads the caller from `GET /v1/api_keys/current`. When the API cannot be reached
(offline, a wrong `ATMEE_BASE_URL`) or refuses the credentials, it prints the saved ones and
the server and says why on stderr; it still exits 0, unless it is the account that is refused. `--json` adds `key` (the API's answer)
and `account_source` (`api_key`, `env`, `login` or `default`: how the account was picked),
or `key_error` (with `accounts`, the choices, when the API lists them).
`atmee login --json` adds `account_source` and `accounts` the same way, and `account_error`
when the account you named was not saved.

An API key acts for its own account: with a key, `ATMEE_ACCOUNT_ID` is ignored, and the
commands say so on stderr (never with `--json`).

Local files go up in the create or replace request itself, so the CLI does not use
`POST /v1/uploads`, which is for clients that cannot send a file in the same request.

## Account

```bash
atmee balance [--json]         # credits left on your account
atmee account [--json]         # plan, limits, prices per minute, v2 and V2 HD sizes, capture quota, payout status, v2 access
```

Both work for a signed-in user, and for a key with `sessions` or `avatars:read` (an
avatar-scoped key works too); any other key gets `403 insufficient_scope`. Amounts show in credits (100 microcredits = 1
credit); `--json` is the API's answer, in microcredits.

```
$ atmee balance
Spendable  50,000.00 credits
  Plan     1,000.00
  Top-up   49,000.00
  Coupon   0.00
Next expiry  1,000.00 plan credits on 2026-11-01

$ atmee account
Account 11111111-1111-4111-8111-111111111111
Plan         Scale (scale) · 1,000.00 credits a cycle · cycle ends 2026-11-01
API access   on
Limits       session length no plan cap · 7 at once · 50 API avatars
Per minute   conversation v1 1.00/min, v2 2.00/min, V2 HD 3.00/min · avatar session v1 0.50/min, v2 1.50/min, V2 HD 2.00/min
Preview clip 0.00 credits
Generation   portraits 1.00 · enhance 1.00 · voice 1.00 credits
Clip sizes   480x480 0.10/0.30/0.50, 640x480 0.10/0.30/0.50, 480x640 0.10/0.30/0.50, 832x468 0.30/0.70/1.00, 468x832 0.30/0.70/1.00, 720x720 0.50/1.00/1.50, 960x720 0.50/1.00/1.50, 720x960 0.50/1.00/1.50, 1280x720 0.80/1.40/2.00, 720x1280 0.80/1.40/2.00 credits a clip up to 5/10/15 s, charged at the next length up (--resolution)
v2 sizes     512x512, 672x384, 384x672, 576x448, 448x576 (--resolution)
V2 HD        yes (--engine v2hd)
V2 HD sizes  640x640, 864x480, 480x864, 736x544, 544x736 (--resolution)
Captures     0 of 10 queued or running
Payouts      verified since 2026-09-01
```

**Spendable** is what a session can be started on. There is one kind of credit: it pays for
every model (V2 HD, V2, V1) at its rate, and anyone can talk to any avatar. (An older server may
still say a metered key spends plan and top-up credits only, in its coupon line.) Credits held by running sessions
are already out of the buckets; what a session does not use comes back when it ends.
**Payouts** is the status of the account's payout account (`not started`, `unverified`,
`pending`, `verified` or `suspended`); monetizing an avatar needs it verified, and payouts
are set up in Creator Studio. **Per minute** shows a conversation rate for each engine; a server
that doesn't report the v2 rate shows one `conversation` rate, which then applies to both.
Atmee V2 HD's own rates (conversation and avatar session) appear where the server
reports them; elsewhere its price is not shown.
**Clip sizes** are the sizes `generate clip --resolution` takes on this server, each with its
price per clip for up to 5, 10 and 15 seconds: a clip pays the next length up, so a 7-second
clip pays the 10-second price (`pricing.generation.clipPrices` in `--json`). A server without `clipPrices`, which priced
each size the same for any length, shows one price per size.
An older server without them shows one clip price per 15 seconds on the **Generation** line
instead. **v2 sizes** (shown when the deployment offers only some of the sizes the rule
allows) are the frame sizes an avatar's `--resolution` takes (`limits.v2Resolutions`; on an
older server, `pricing.generation.clipResolutions`). **Video clips** appears only when video
generation was turned off for the account (`limits.videoGeneration` false; clips are on every
plan otherwise), and says to contact us through Creator Studio's help center. **V2 HD** appears only where the server reports Atmee V2 HD (`limits.v2Pro`):
`yes` on Growth and up (an admin can also switch it per account),
`yes, where Atmee V2 is on this account` when Atmee V2 isn't on it yet, or `can't build`
below Growth (Pro included), which says Atmee V2 HD needs Growth and up. **v2 avatars** says whether the account may build Atmee V2:
it comes with Pro and up; below Pro it says `can't build` and creates default to V1. Clips never need it.
Existing V2 and V2 HD avatars keep chatting, sharing and embedding on any plan; editing them needs Pro and up for V2 and Growth and up for V2 HD (otherwise `403 v2_view_only` / `v2hd_view_only`). The CLI adds `See plans:` and the account's plans page.
**V2 trial** appears only where the server reports a trial window in `limits.v2Trial` (`state`, `days`, `startsAt`, `endsAt`); none shows when `days` is 0 (no trial offered).
Where the server reports `limits.v2Unlock` (`level`, `source`, `expiresAt`, `permanentLevel`), a timed unlock (`expiresAt` set) shows as **V2 trial**: `Atmee V2 trial ends` (level `v2`) or `Atmee V2 and V2 HD trial ends` (level `v2hd`) and the date, or `Atmee V2 HD trial ends` where V2 stays after it (`permanentLevel` `v2`; where what stays covers the level, the unlock reads as permanent); a permanent one shows as **V2 unlock**: `Atmee V2 unlocked` or `Atmee V2 and V2 HD unlocked`; beside a **V2 trial** window line, a timed unlock is also labelled **V2 unlock**, so the two dates stay apart.
**V2 HD sizes** are the frame sizes a V2 HD avatar's `--resolution` takes on this server
(`limits.v2ProResolutions`, 640x640 first); the example above is one server's list.

## Accounts and teams

```bash
atmee accounts list [--json]                    # your Personal account and your teams: role, plan, seats; * marks the one in use
atmee accounts use ACCOUNT | --default          # the account the commands act for (id, name or handle); no browser opens
atmee team members [--json]                     # the people on the account, the owner first
atmee team usage [--from DATE] [--to DATE] [--json]   # credits each member used (last 30 days by default)
atmee team invites [--json]                     # the account's invitations waiting for an answer (owner or admin)
atmee team invite EMAIL [--yes] [--json]        # invite someone, as a member (owner or admin)
atmee team invite resend|revoke INVITATION_ID [--yes]
atmee team role MEMBER member [--yes]           # make an admin a member (owner)
atmee team remove MEMBER [--yes]                # remove a member (owner or admin)
atmee team leave [--yes]                        # leave the account (not its owner)
atmee invites list [--json]                     # invitations sent to you
atmee invites accept|decline INVITATION_ID [--yes]
```

These need a signed-in user (`atmee login`): an API key belongs to its account, not to a
person, so it can't list accounts or manage people. A login acts for the API's default
account (your Personal one) until you pick another: `atmee accounts use` saves the pick with
the sign-in, `ATMEE_ACCOUNT_ID` overrides it for a shell and the root `--account ID|NAME`
for one command. `login`, `whoami` and `account` then show the account's name, your role, its
plan and seats where the server reports them.

Everyone on an account shares its credits, avatars, clips and API keys. The owner can do
everything; admins too, except payouts and earnings and other admins; a member makes and
edits avatars and clips and manages API keys, but not billing or other people. A team needs a
plan: without one it is locked, and every call but managing its people answers `402
plan_required` until its owner or an admin picks one in Creator Studio.

A change (`invite`, `resend`, `revoke`, `role`, `remove`, `leave`, `accept`, `decline`) acts
only on an account you named with `--account`, `ATMEE_ACCOUNT_ID` or `accounts use`, never on
the default, and asks first (`remove` and `leave` ask for the account's name); `--yes`
answers, and without a terminal it is required. `MEMBER` is a user id, username or email. An
invitation's link is only ever emailed to the invitee. Inviting an admin, making someone an
admin, transferring or deleting a team, plans and payouts stay in Creator Studio.

## API keys

```bash
atmee keys list [--all] [--json]                 # the account's keys; secrets are never shown
atmee keys create --name NAME [--scopes S,...] [--avatar AVATAR_ID] [--max-session 15m] \
  [--max-concurrent N] [--spend-cap CREDITS|none] [--spend-cap-window daily|monthly|total] \
  [--visitor-memory] [--out FILE [--env-var NAME]] [--json]
atmee keys update KEY_ID [--name NAME] [--scopes S,...] [--avatar AVATAR_ID | --any-avatar] \
  [--max-session 15m] [--max-concurrent N] [--spend-cap CREDITS|none] [--spend-cap-window daily|monthly|total] \
  [--visitor-memory[=false]] [--json]
atmee keys rotate KEY_ID [--out FILE [--env-var NAME]] [--json]
atmee keys revoke KEY_ID [--yes] [--json]
```

Any signed-in member of the account (`atmee login`) manages its
keys; with an API key in use (`ATMEE_API_KEY`, or one saved by `atmee login --api-key`)
the commands stop before sending anything (the API answers a key `403 login_required`,
so a key cannot mint keys), and a user who is not a member gets `403 owner_or_admin_required`. A secret in
`--out .env` is not picked up by `atmee` itself: keep `ATMEE_API_KEY` out of the shell
that manages keys.

- **A secret exists once**, in the answer to `create` or `rotate`. With `--out FILE` the
  CLI writes it to the file as `ATMEE_API_KEY=...` (`--env-var` names another variable),
  replacing that variable's line and keeping every other one, readable by you only, and
  never prints it; a symlinked file keeps its link. `--out` is checked before anything is
  sent. Without `--out` it is printed once (also with `--json`), with a warning.
- **Keep keys narrow**: `sessions` (start and end conversations) is always included; add
  `avatars:read`, `avatars:write`, `billing:write` or `generation:write` only when the app needs them (giving a key
  `billing:write`, or rotating one that has it, takes the account's owner or an admin), bind a
  key that serves one avatar with `--avatar`, and set a spend cap. Unset caps take the
  database's defaults (the plan is the ceiling); the spend cap defaults to 500 credits a month.
- **No spend cap**: `--spend-cap none` (or `unlimited`) creates a key without one, and on
  `update` removes the cap; a number sets one again. A key without a cap can spend the
  account's whole balance, auto top-ups included, so keep it for backends you trust. Its
  limits show `no limit on spend`, and `--json` has `"spendCapMicrocredits": null`.
- **A key past its cap** gets `402 api_key_spend_cap_reached`, whose message says how much
  of the cap is used and when it resets; a running session ends with `endReason`
  `api_key_spend_cap_reached` (not `balance_exhausted`: the account may still have credits).
- **Update** changes only the flags you pass and keeps the secret. `--scopes` replaces the
  whole set, `--any-avatar` widens a bound key to the account. The plan's ceilings apply
  again on every edit, also to limits you did not pass, so read the limits from the answer.
  A revoked key is `409 api_key_revoked`. An edit that fails partway is safe to send again.
- **Rotate** keeps the key's id, name, scopes and caps and issues a new secret; the old one
  stops working within about 30 seconds. **Revoke** is for good (again is no error);
  running sessions keep going. `list` hides revoked keys unless `--all`.

```
$ atmee keys create --name "stream app" --avatar 11111111-2222-4333-8444-555555555555 --spend-cap 50 --out .env
Created key "stream app" (aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee); its secret is in .env as ATMEE_API_KEY.
stream app  aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee
  Secret      sk_atmee_01234567…89ab
  Scopes      sessions
  Avatars     only 11111111-2222-4333-8444-555555555555
  Limits      50.00 credits a month · sessions up to 1h0m0s · 3 at once
  Created     2026-10-22 · never used
```

The MCP server's `create_api_key` tool keeps the secret out of the conversation: rotate
the new key here with `--out` to get one.

## Avatars

```bash
atmee avatars create --name NAME [--image IMG] [--voice SAMPLE] [flags] [--wait] [--json]   # without one: a draft
atmee avatars duplicate ID [--name NAME] [--engine v2hd|v2|v1] [--wait] [--json]   # a private copy, on its own engine or any other
atmee avatars list [--sort created|updated|name|users|avgChat|totalChat] [--order asc|desc] [--q TEXT] [--visibility LIST] [--engine LIST] [--frame LIST] [--badge LIST] [--sponsored true|false] [--limit 50] [--offset N] [--all] [--json]   # newest created first; each row with users, average and total chat minutes, and the V2 copy made from it by an upgrade
atmee avatars list --before CURSOR [--limit 50] [--all] [--json]   # page by creation time instead (no usage)
atmee avatars get ID [--json]                    # status, and what was set: persona, language, facts and knowledge summary, public page
atmee avatars get-knowledge ID [--json]          # the --facts text, questionnaire answers, knowledge files with links
atmee avatars questionnaire ID [--json]          # Studio's knowledge questions, numbered, with the answers
atmee avatars get-appearance ID [--out FILE] [--json]   # the portrait last given (a link valid for an hour, or saved)
atmee avatars get-voice ID [--out FILE] [--json]        # the voice sample last given
atmee avatars wait ID [--timeout 900] [--json]   # until ready, a v2 pick is needed, or it is a draft
atmee avatars update ID [field flags] [--json]
atmee avatars replace-appearance ID FILE        # also completes a draft
atmee avatars replace-voice ID FILE             # also completes a draft
atmee avatars replace-knowledge ID [FILE...]     # no files clears the set (the --facts text keeps its own file)
atmee avatars thumbnail set ID IMAGE [--json]    # the Explore thumbnail: jpg, png or webp, at most 10 MB
atmee avatars thumbnail remove ID [--yes] [--json]   # asks first; Explore shows the portrait instead
atmee avatars monetization ID [--json]           # monetized, 30-day eligibility, the plan's cap, earnings (owner only on a shared account)
atmee avatars delete ID [--yes]
```

`--image` is the portrait: front-facing, the face at least a third of the frame, lips
slightly parted as if about to speak (a closed mouth makes the first second of speech
fail; the build refuses a clearly bad portrait with a `portrait_*` reason). The same
goes for `replace-appearance`.

`--image` and `--voice` are optional. Without one the avatar is a **draft**
(`status: draft`, with `missingInputs`): its persona and knowledge build, and
`replace-appearance` / `replace-voice` complete it, in either order (`--wait` returns
the draft at once). A v1 avatar with only `--image` is render-only.

**Runtime seed (v2).** Two seeds shape a v2 avatar: the candidate's seed picks
the take (its look and lip sync; you choose it with `candidates`), and the
runtime seed varies the motion while it talks in a conversation. Most avatars
are fine on the default (42); if the motion during conversations looks off
while the take itself is good, try another with `atmee avatars update ID
--runtime-seed 7`. It applies from the next session and rebuilds nothing;
`avatars get` shows the one in use, and `--runtime-seed 42` goes back to the
default. It is an API setting only: Creator Studio doesn't show it.

**Resolution (v2).** `--resolution WIDTHxHEIGHT` sets the frame size an avatar's
candidates, previews and conversations render at: 512x512 (1:1, the default), 672x384
(16:9), 384x672 (9:16), 576x448 (4:3) or 448x576 (3:4), as the server offers them. A size
the deployment does not offer is `400 invalid_input`, and the message lists the ones it does
(`atmee account` shows them as `v2 sizes`); avatars already built at an older size keep
it. The portrait is
framed at that size, so on `update` a new size builds a new version with new candidates, as
a new portrait does, while the current candidate keeps serving; the current size sent again
builds nothing. v1 avatars refuse it. `avatars get` shows it, e.g. `Resolution: 672x384`.
A V2 HD avatar has its own sizes, the ones the server lists as `V2 HD sizes` in
`atmee account`: 640x640 (1:1, the default), 864x480 (16:9), 480x864 (9:16), 736x544 (4:3)
or 544x736 (3:4); 512x512 and the other v2 sizes are not V2 HD sizes. The CLI checks the size against the engine's rule
and, where `atmee account` lists sizes, against that list before sending; the server has the
last word.

**Atmee V2 HD (`--engine v2hd`) is for Growth and up** (Atmee V2 is for Pro and up).
`atmee account` shows whether the account may build it (the `V2 HD` line,
`limits.v2Pro`); below Growth, upgrade to Growth, or use v2. A larger
v2 model, on its own GPUs: it builds, previews and serves exactly like v2 (candidates,
versions, the conductor, the runtime seed) at larger frame sizes, at its own per-minute rates
(`atmee account` shows them on the **Per minute** line). Existing V2 HD avatars keep
chatting, sharing and embedding on any plan (editing them needs Growth and up, otherwise `403 v2hd_view_only`): `avatars list` and `get` show their engine as `v2hd`, and they take the same
commands as v2 ones. `--engine v2pro`, its first name, still works. A V2 HD create, capture or
rebuild the account may not make answers `403 v2hd_access_required`; a server without V2 HD
answers `503 engine_unavailable`; the CLI adds what to do. Video clips are the same whatever
engine you use.

`create` flags: `--engine v2hd|v2|v1` (default v2; v1 for an account that cannot build v2: below Pro (`atmee account` shows `v2 avatars` can't build), or a v2 create refused with `v2_access_required`; v2hd for Atmee V2 HD, Growth and up, above), `--candidates 1-10`
(default 1 on v2), `--seed-selection auto|manual` (default auto on v2: the first candidate
finished is used; both need `--image` and `--voice`, a v2 draft takes one candidate,
used automatically, once completed), `--preview-message` (v2: at most 300
characters), `--runtime-seed` (v2: 0-2147483647, default 42; also on `update`, see below), `--resolution WxH` (v2: default
512x512; also on `update`, see above), `--who-prompt` (Studio's "Who are you"), `--what-prompt` ("What are we doing"), `--greeting`, `--self-intro`,
`--guardrail` (repeatable), `--facts`/`--facts-file` (text it knows, up to 32,000
characters, saved as Studio's "Facts with context"), `--knowledge FILE` (repeatable; v1
conversations use knowledge, v2 ones do not yet),
`--alias`, `--language`, `--visibility`, `--previews`/`--no-previews`,
`--sponsor-microcredits N` (fund the sponsor pool on create; needs `billing:write`;
`--sponsor-max-per-session N` is deprecated, set the length afterwards with
`sponsor update --max-session-minutes`), `--config FILE|-`.

Image, voice and knowledge are all https URLs or all local files; local files are sent as
one zip bundle. A create is sent once: after a network failure, check `atmee avatars list`
before running it again.

`--personality`/`--who` and `--scenario`/`--what` are older names of `--who-prompt` and `--what-prompt`, on
`create` and `update`; they still work but are hidden from `--help`.

`update` flags: `--name`, `--description`, `--visibility` (private, unlisted or public), `--language`, `--who-prompt`,
`--what-prompt`, `--greeting`, `--self-intro`, `--guardrail`, `--alias`, `--spoken-name` (how the name is pronounced),
`--known-alias` (repeatable; other names people call it, no commas),
`--habit NAME=LEVEL` (repeatable; Studio's conversational style sliders: engagement, wordiness, delivery, inquiry, focus = low|medium|high; the others keep their level), `--preview-message`,
`--facts`/`--facts-file` (replaces the text; other knowledge files stay),
`--answer QUESTION=ANSWER` (repeatable; a question of Studio's knowledge questionnaire, its text or its number in
`atmee avatars questionnaire`; the other answers stay, an empty answer removes that one),
`--runtime-seed` (v2: 0-2147483647; `42` goes back to the default; applies from the next session),
`--resolution WxH` (v2: a new size builds new candidates),
the Explore profile (below), `--monetize on|off` and `--confirm-sponsor-withdrawal`,
and `--clear FIELD` (repeatable) to remove a value. Fields you leave out stay unchanged.
`--clear` sends the field empty and takes `description`, `greeting`, `alias`, `spoken-name`, `known-aliases`, `habits`,
`guardrails`, `facts`, `questionnaire`, `title`, `subtitle`, `tags`, `socials`, `statement` (resets it) and
`preview-message` (back to the default sentence); the who and what prompts and self-introduction cannot be
emptied. `list` takes `--limit`, `--before` and `--all`.

**Explore profile.** What Creator Studio's "Share to community" card edits, on either engine; nothing is
rebuilt: `--title` (at most 100 characters), `--subtitle` (200), `--description` (280), `--tag` (repeatable,
the whole set: at most 5, case-insensitive duplicates dropped), `--social TYPE=URL` (repeatable, the whole set:
instagram, tiktok, facebook, twitter or youtube, each once, with an https URL), and the thumbnail
(`atmee avatars thumbnail set ID IMAGE`). `--visibility public` needs a title, a tag, a subtitle, a description
and a thumbnail; the API answers `409 public_requirements_missing` with what is missing, and the CLI names the
flags that give it. `--statement self|representative|fictional` records who the avatar depicts (self and
representative are verified in Creator Studio; changing it clears the verification and is refused while the
avatar is monetized).

**Monetization.** `atmee avatars monetization ID` shows whether it is on, the last 30 days (your own
conversations left out) against the requirements, the plan's cap on monetized avatars and the earnings in
credits. On an account with more than one member, only its signed-in owner sees the earnings; anyone else, and any
API key, sees the rest. `update --monetize on` needs a statement (`fictional`, or a verified self or representative one),
verified payouts (`atmee account`), the 30-day requirements and room under the cap; each refusal (`409
statement_required`, `identity_not_verified`, `payouts_not_ready`, `monetization_eligibility_not_met`,
`monetization_limit_reached`, `avatar_is_earning`) is printed with what to do. When the sponsor pool holds
credits, monetizing withdraws them to the account: the CLI asks first (like `delete`), and
`--confirm-sponsor-withdrawal` answers yes. `--monetize off` always works.

```
$ atmee avatars monetization 11111111-2222-4333-8444-555555555555
Monetized    no
Eligible     no
Last 30 days ✓ 12 of 10 conversations · ✗ 40.50 of 60 minutes · ✗ 3 of 5 people
Account      1 monetized · plan cap 3
Earnings     2.50 credits this cycle (1 session) · 1,234.56 credits all time (40 sessions)
```

### Duplicate

`atmee avatars duplicate ID` makes a new avatar from one of yours (or from a public
avatar whose owner lets others copy it), without giving the
portrait, voice, persona or knowledge again; the source is left as it is. Without
`--engine` the copy keeps the source's engine. `--engine v2` is how a v1 avatar moves
to Atmee V2: an avatar's engine can't change in place. `--engine` may also name an older
model (v2 or v2hd onto v1, v2hd onto v2). Between v2 and v2hd the copy takes the engine's
size nearest the source's shape; v1 works best with a front-facing, shoulders-up
portrait. The engine is checked as
on create (`402 insufficient_v2_credits`, `403 v2_access_required`, `503
engine_unavailable`, each printed with what to do). A V2 HD copy (`--engine v2hd`) needs
Growth and up (`403 v2hd_access_required` otherwise). `--name` renames the copy (1-100 characters; default: the
source's name).

- **Copied:** the name and description, language, persona (`--who-prompt`,
  `--what-prompt`, alias, spoken name, known aliases, self-introduction, guardrails,
  habits; the greeting only onto a v1 copy), the preview message and `--previews`,
  the knowledge (the `--facts` text, the questionnaire answers and every knowledge
  file), the portrait and the voice sample. The files are copied inside storage.
- **Not copied:** sharing and money. The copy is private and not monetized, with no
  sponsor pool, Explore profile or thumbnail, statement or conductor. A v2 copy builds
  its own candidate (a few minutes) instead of taking the source's; a preview message
  over v2's 300 characters is left out of a v2 copy, which speaks the default line.

It prints `Created NEW_ID from ID (engine, status)` like create (a v1 source with a
portrait and no voice gives a ready render-only v1 copy, or a v2 draft that needs
`replace-voice`); `--wait` follows the build. A v2 copy's capture counts against the
capture limit like a create. `409 source_file_missing` names a file of the source that
can no longer be copied: replace it on the source and try again. `409
avatar_limit_reached` means the account has as many avatars as its plan allows. A
server from before duplication answers `this server cannot duplicate avatars yet`.

```bash
atmee avatars duplicate 11111111-2222-4333-8444-555555555555 --engine v2 --name "Ada (V2)" --wait
```

### Config file

`--config` takes a JSON object (or `-` for stdin) with the create fields in snake_case.
Flags win over it, and its `name` is ignored (`--name` is the name). An unknown field is
an error, so a typo never creates an avatar with defaults. `personality` and `scenario` are still read as the
older names of `who_prompt` and `what_prompt` (giving both names of one field is an error). `resolution` takes `"672x384"` or the
API's `{"width": 672, "height": 384}`. Relative file paths are read
from the directory you run `atmee` in.

```bash
# set "image" and "voice" in the file to your own portrait and voice sample first
atmee avatars create --name Coach --config examples/create_with_config.json --wait
```


```json
{
  "image": "https://example.com/face.png",
  "voice": "https://example.com/voice.wav",
  "engine": "v2",
  "seed_selection": "auto",
  "seed_previews": 1,
  "preview_message": "Hi! Want to talk plants?",
  "who_prompt": "A cheerful gardener.",
  "what_prompt": "Helps visitors choose houseplants.",
  "guardrails": ["No medical advice."],
  "facts": "Favourite plant: basil.",
  "language": "en",
  "sponsor_microcredits": 1000,
  "sponsor_max_per_session": 200,
  "runtime_seed": 7,
  "resolution": "512x512"
}
```

## v2 candidates

```bash
atmee avatars candidates list ID [--all] [--json]         # with preview links and quota; --all adds older versions
atmee avatars candidates pick ID [--more 3] [--timeout 300]  # side by side in the browser; waits until the pick serves
atmee avatars candidates add ID [--count 1] [--wait]      # sent once; list before re-running after a network failure
atmee avatars candidates select ID CANDIDATE_ID [--wait=false] [--timeout 300] [--json]  # waits until the pick serves
atmee avatars candidates sheet ID [--out candidates.png]  # needs ffmpeg
```

A new portrait, voice sample or preview message starts a new version; older versions'
candidates are kept. Selecting a completed one of an older version (`list --all`) goes back
to that version: nothing is captured again or charged, and the persona, greeting,
guardrails, knowledge and name stay as they are.

The contact sheet has one row per completed candidate: twelve mouth crops spread over the
preview clip. A row whose lips never part is a dead candidate.

## v2 conductor

```bash
atmee avatars conductor set ID --graph FILE.json [--speak-after SECONDS] [--json]  # FILE may be - (stdin)
atmee avatars conductor get ID [--json] [--out FILE.json]
atmee avatars conductor delete ID [--yes]                 # asks first
```

A conductor is a fixed agenda for a v2 avatar's conversations, a graph of steps run by
Causeur ([conductor.md](../plugins/atmee/skills/build-avatar-app/references/conductor.md)
for the format and limits). `--graph` takes the graph itself (`{"start", "nodes"}`) or a
whole request body (`{"graph", "speakAfterS"}`, what `get --out` saves); a top-level
`graph` key marks the second. `--speak-after` (0.1-10 s) replaces the file's
`speakAfterS`. `set` and `get` print the node and edge counts, the start node and each
step's edges; `avatars get` shows `Conductor: N nodes` on a v2 avatar.

It applies from the next session and rebuilds nothing. A v1 avatar is refused
(`409 not_v2_avatar`); a refused graph names the field (`400 invalid_conductor` at
`/graph/nodes/0/edges/1/weight: ...`, with the path in a bare-graph file too); `get` with
none set is `404 conductor_not_set`.

## Avatar revisions

```bash
atmee avatars revisions list AVATAR_ID [--limit N] [--before N] [--json]
atmee avatars revisions show AVATAR_ID REVISION [--json]
atmee avatars revisions restore AVATAR_ID REVISION --parts all|PART,... [--note TEXT] [--expected-revision N] [--yes] [--json]
```

A server without the history answers `does not keep avatar history`. Every change to what an avatar is
configured with is a numbered revision: who made it (a member, an API key, Atmee support or
Atmee), from where (`studio`, `api`, `mcp`, `cli`, `restore`, ...; a restore adds where it was
made, `restore · cli`), the parts that changed and each field before and after; the first
revision says `Created`. `list` prints them newest first (`*` marks the one the avatar is
at now; `--before` takes the number the hint prints for the next page); `show` prints one with
its changes, what differs from now and whether each part can be restored.

`restore` brings a revision back as a new revision: nothing in the history is removed, so a
restore is undone the same way. `--parts all` restores everything as it ran then; or name
parts: `profile`, `persona`, `knowledge`, `sharing`, `conductor`, and `voice`, `look`,
`preview` on v1 or `capture` (look, voice and preview line together) on v2. Billing settings
never restore. It reads the revision first, says what will change and asks (`--yes` answers;
without a terminal it is required). It sends `expectedRevision`, the revision the avatar was
at when read (or `--expected-revision`), so a change made since is refused (`409
revision_conflict`, naming who saved which revision in between when the API knows). Restoring
what the avatar already is writes nothing (`Nothing to restore`). A part the revision says
cannot come back (files deleted, a build that never finished, recorded before full snapshots, or the other engine's: `capture` on v1, `voice`/`look`/`preview` on v2)
is refused before the question; the API's `422 part_not_restorable` covers a race. Persona,
knowledge, voice and look rebuild as after any edit, at no credit cost (`Rebuilding:`).

## Earnings

```bash
atmee earnings [--json]                         # the creator wallet: earned, paid out, balance
```

`earnings` is what monetized avatars earned, not the credits sessions spend (`atmee
balance`); it works signed in or with an account-wide key with `avatars:read`
(on an account shared by several people, for its signed-in owner only).

## Generate

```bash
atmee generate portraits --description TEXT [--engine v2hd|v2|v1] [--idempotency-key K] [--json]
atmee generate enhance --image PATH|URL|upload:ID [--prompt TEXT] [--engine v2hd|v2|v1 | --avatar ID] \
  [--idempotency-key K] [--json]
atmee generate voice --description TEXT [--name NAME] [--language LANG] [--text SAMPLE] \
  [--idempotency-key K] [--json]
atmee generate clip --image PATH|URL|upload:ID --prompt TEXT [--audio PATH|URL|upload:ID] \
  [--duration SECONDS] [--resolution WxH] [--seed N] [--idempotency-key K] [--json]
atmee generate clip --avatar ID --transcript TEXT [--prompt TEXT] [--resolution WxH] [--seed N] \
  [--idempotency-key K] [--json]
atmee generate clip-status REQUEST_ID [--wait] [--json]
atmee generate list [--kind clip|portrait|voice] [--mode picture,avatar,unknown] [--made-by me,apiKeys,former,ID] \
  [--status rendering,ready,expiringSoon,expired,deleted] [--since DATE|72h|7d] [-q TEXT] \
  [--limit N] [--cursor C | --all] [--json]
atmee generate summary [--made-by ...] [--status ...] [--since ...] [-q TEXT] [--json]
atmee generate delete REQUEST_ID [--operation OP] [--yes]
```

Each answers with `upload:<uploadId>` references and links to look or listen that
work until they expire (`urlExpiresAt` in `--json`).
`avatars create --image/--voice` and `avatars replace-appearance/replace-voice` take a
reference as they are, as they do an https URL (with `create`, not mixed with local
files). A reference works once and lasts 7 days (a clip, 30).

- **`portraits`** is for invented characters only. For a real person, with their
  permission, use `enhance` on their own photo.
- **Prices:** `portraits`, `enhance` and `voice` each cost one price per call (`atmee account`),
  charged when something comes back. `portraits` and `enhance` make up to two portraits, one from Gemini and one from
  Grok, and one costs the same as two. A paid plan's free generation allowance pays first.
- **`enhance`** keeps the subject's identity; with `--prompt` it restyles the photo. A local
  file (jpg, png or webp, at most 10 MB) goes up through `POST /v1/uploads` first.
- **`--engine`** is the engine the avatar will be created with; pass it on both. Without it the
  API uses v1, which turns the face to the camera, frames it from the shoulders up and, in
  `enhance`, blurs the background. v2 keeps the photo's pose, hands, framing and background
  and only improves quality; a v2 `portraits` call frames the character half-body unless the
  description sets another framing. With `--prompt` the restyle is the same for both.
- **`--avatar`** is for a new photo of an existing avatar: the avatar's own engine is used, so
  leave `--engine` out (a different one is refused as `invalid_input`).
- **`voice`** makes previews of 10 to 60 seconds. `--description` is 20 to 1000 characters;
  `--text` is what every preview says, in `--language`.
- **`clip`** renders an mp4 from an image and a prompt, silent or speaking
  `--audio`; no avatar is made or needed. `--duration` is required with `--audio`, set to the
  audio's length, because it is not read from the file. Give a silent clip a `--duration` too,
  any whole number of seconds up to the limit: without it the clip runs 8 seconds. Prices come
  in tiers of up to 5, 10 and 15 seconds, and a clip pays the tier its length falls in.
  `--audio` is what the person says: a speech recording, its words and voice kept as recorded,
  that moves the lips and face; set `--duration` to its length, rounded up. Other sound (music, ambience) plays back as given without moving lips. `--image` can be
  any picture: a person, a drawn character, an animal, a product or a scene.
  `--prompt` is limited in tokens, not characters: the model reads at most 1,024 of its
  tokens (about 5,000 characters of English, about 1,400 of Chinese). A longer prompt is
  refused as `invalid_input` naming the prompt, at no charge; 8,000 characters is a hard cap
  on top.
  A clip lasts at least 1 second, up to the server's limit: 15 seconds on current servers
  (an older server allowed more); a longer `--duration` is refused by the server, which names
  its limit. `--resolution` is one of the sizes the server serves: `atmee account` lists them
  (`Clip sizes`), and on a current server each is priced by the clip's length, charged at the
  next length up (a 7-second clip pays the 10-second price), the same with or without audio.
  For example, a current server serves:

  | Size | Up to 5 s | Up to 10 s | Up to 15 s |
  |---|---|---|---|
  | 480x480 (the default), 640x480, 480x640 | 0.10 | 0.30 | 0.50 |
  | 832x468, 468x832 | 0.30 | 0.70 | 1.00 |
  | 720x720, 960x720, 720x960 | 0.50 | 1.00 | 1.50 |
  | 1280x720, 720x1280 | 0.80 | 1.40 | 2.00 |

  1080p sizes (1080x1080 and the wider 1080p shapes) are coming soon: a current server refuses
  them with `400 invalid_input`, so pick 1280x720 or 720x1280 for the largest clip.

  The CLI checks only that `--resolution` is two even numbers; a size the server doesn't
  serve is `400 invalid_input`, and the message lists the ones it does. Without
  `--resolution` the server's own default size is used. The renderer works at each side rounded up to a multiple of 32 and crops the
  centre. Local files go up through `POST /v1/uploads` first. Clips are on every
  plan, Free included, and need no Atmee V2 access; `403
  video_generation_not_in_plan` means video generation was turned off for the account (contact
  us through Creator Studio's help center). Credits pay for it. It comes back as an `upload:<uploadId>` with a download
  link that expires sooner; the clip itself lasts 30 days (`clip-status` signs a new link).
- **`clip --avatar ID --transcript TEXT`** makes an avatar clip: a saved V1 or V2 avatar
  speaks. Its saved picture is the first frame, its Fish Audio voice speaks the transcript
  (1 to 1000 characters, moderated with the prompt) and the lips follow, so the avatar looks
  and sounds the same from clip to clip. `--avatar` and `--transcript` go together; `--prompt`
  is optional (by default the avatar speaks to camera), and `--image`, `--audio` and
  `--duration` are refused before anything is sent. The clip runs as long as the speech plus
  0.4 seconds of silence before and after, rounded up to whole seconds, at most 15: speech past
  14.2 seconds is cut, so make a longer video from several clips, splitting the script at
  sentence breaks. It is charged at the tier its actual length falls in, but the balance must
  cover the size's 15-second price before the speech is made, so it costs from the size's
  up-to-5-seconds price to its 15-second price; the summary prints the actual length and
  charge. An avatar with no Fish Audio voice is `400 invalid_input` at no charge, and an
  avatar that isn't the account's is `404 avatar_not_found`. An API key needs `avatars:read`
  next to `generation:write`.
- **`clip-status`** reads a clip by its request id, the `--idempotency-key` a `clip` call was
  given or printed when it stopped waiting, through `GET /v1/generation/clips/{requestId}`. It
  charges nothing and never starts a render, so it works from another shell or machine with
  the same account. It prints `rendering` (`--wait` keeps reading, up to 10 minutes), the clip
  and a newly signed download link when `ready`, the upload when `expired` (made, but its
  30 days are over or it was deleted; it is not made again), or, for `stalled` (the call stopped without
  finishing), how to resume it: run `clip` again with the same inputs and
  `--idempotency-key`, charged at most once, and it exits non-zero. A request id with no
  clip is `404 clip_not_found`: the call ended without a clip and charged nothing. It needs
  `generation:write`, `avatars:read` or `avatars:write`.
- **`list`** is the account's generation history (`GET /v1/generation`), newest first: every
  clip, portrait and voice call that finished (charged) or is still running, with its request
  id, who made it, what it charged, the text it was made from and its outputs, each ready one
  with a fresh download link. A flagged, refused or failed call charged nothing and is not
  listed. A clip is kept 30 days, a portrait or voice 7; an output an avatar was made from
  reads `used`. Filters combine; `--mode` implies clips. A page prints the `--cursor` for the
  next one (pass the same filters); `--all` fetches every page. Any member sees all of the
  account's generations; an API key scoped to an avatar only its avatar's.
- **`summary`** counts the history by kind and clips by mode under the same `--made-by`,
  `--status`, `--since` and `-q` filters (`GET /v1/generation/summary`), and lists everyone who
  made any generation, with the user id or key id `--made-by` takes.
- **`delete`** deletes a generation's outputs (`DELETE /v1/generation/{requestId}`, asks first;
  `--yes` skips the question): the files go at once and their links stop working, nothing is
  refunded, and the list shows it as `deleted` with its inputs kept. A generation still
  rendering is `409 generation_rendering`; a request id used for more than one operation needs
  `--operation` (`clip`, `portrait_generation`, `portrait_enhancement`, `voice_design`), or it
  is `409 generation_ambiguous`. `list` and `summary` need `generation:write`, `avatars:read`
  or `avatars:write`; `delete` needs `generation:write` or `avatars:write`.

Apart from `delete`, none of these asks first.

The price is in `atmee account`, charged only when something comes back. A call still
running is waited for with the same key, up to 10 minutes, and so is a call the account's
rate limit turned away (`429 rate_limited` with a `Retry-After`; nothing was charged). A clip
that outlasted the server's wait comes back as a replay of the CLI's own first attempt, so
its summary shows the clip's price, charged once, not the replay's 0 (`--json` keeps the
API's `microcreditsCharged: 0` with `replayed: true`). After a network failure nothing
is sent again: the error prints the key, and `--idempotency-key` retries it without
charging twice. They work signed in, or with a key holding `generation:write` and
`avatars:write`.

## Sponsor and sessions

```bash
atmee avatars sponsor show ID
atmee avatars sponsor update ID [--when-exhausted pause|spend_balance]
                                [--anonymous|--no-anonymous] [--anonymous-daily-seconds N]
                                [--max-session-minutes N] [--clear-max-per-session]
                                [--clear-anonymous-daily-seconds] [--clear-max-session]
atmee avatars sponsor grant ID MICROCREDITS [--idempotency-key K]   # 100 microcredits = 1 credit
atmee avatars sponsor withdraw ID [--microcredits N]                 # all unreserved by default

atmee avatars session chat ID [--open] [--max-seconds N] [--visitor-id ID] [--language L]
                              [--no-welcome] [--check-in-after SECONDS]
                              [--tools FILE] [--tool-instructions FILE|-]
atmee avatars session render ID --livekit-url URL --livekit-token TOKEN [--agent-identity A]
                                [--max-seconds N] [--wait-joined]
atmee avatars session status SESSION_ID
atmee avatars session end SESSION_ID
```

`sponsor` and `session` commands always print JSON; `--json` is accepted for consistency.

`--max-per-session` (deprecated) was a sponsor budget one conversation may spend, in
microcredits, not its length; it still works, and `--clear-max-per-session` removes one. `--max-session-minutes N` is the longest sponsored conversation (1 to 240 minutes, sent
as `maxSessionSeconds`): visitors without an account get it, signed-in visitors the longer of it
and their own plan's length. It is capped at your plan's session length (a larger value is
stored as that length; `sponsor show` reads it back); `--clear-max-session` goes back to the
plan length, which is also what an absent `maxSessionSeconds` means.

Avatar-only starts (`session render`) of a v2 avatar retry `503 avatar_warming` (a
rendering node is fetching the newly published avatar) after `Retry-After` seconds, for up
to 10 minutes, and say so on stderr. v1 avatars and full sessions (`session chat`) report
it at once, like every other error, `no_capacity` included. On a cold v2 pool the start
itself can take minutes: pass `--wait-joined`, with which each attempt waits up to 10 minutes
for the join (on top of any warm-up retries); without it each attempt gives up after the
60 s request timeout.

Two tips for an avatar-only session (`session render`, or `livekit-plugins-atmee`):

- **Use the avatar's own voice.** An Atmee V2 or V2 HD avatar learns its mouth movement from
  the voice it was built with, so lip sync is best when your agent speaks with that voice (for
  example a clone of the uploaded voice sample), and worse the further the voice is from it: a
  different gender, pitch, speaking pace or language shows most. To switch voices, replace the
  avatar's voice (`atmee avatars replace-voice`) so it is rebuilt with the new one, rather than
  feeding a different voice into the same avatar.
- **Response time is your stack's.** The avatar starts speaking as soon as your agent's audio
  arrives, so how fast it answers is up to your speech, model and voice. Use streaming
  text-to-speech and a fast, non-reasoning model: a reasoning model, or text-to-speech that
  returns whole clips, adds seconds before the avatar talks.

`session chat` is for an app's own client, or for testing one: to give someone a link to
talk to an avatar, send its chat page, `links.chat` from `atmee avatars get ID --json`,
which needs no session or token. Besides this session's LiveKit Meet link, `session chat` prints the avatar's website chat page on stderr
from the start's `links.chat`, when the API returns it. `session chat` returns once the avatar is in the room. Join with `serverUrl` and
`userToken` within 60 seconds, or the session ends and the room is deleted. Leave the room
to end it; `--max-seconds` caps it. `session end` and `session status` are for
avatar-only sessions (`session render`).

`--visitor-id` unlocks that visitor's memory across sessions: use an unguessable id your
server derives (16-256 characters), never one from the browser.

`--no-welcome` starts without the avatar's self-introduction or welcome back, for an app
that has already met the user: the avatar waits for them to speak, though a long silence
still gets its check-in (`--check-in-after` sets it or turns it off). Only a v2 avatar on
the default conversation runtime (every avatar built through the API) honours it; any other
(a v1 avatar, or one with a launch URL of its own) ignores it, starts as usual and speaks
first. A speech session does the same with
`{"welcome": false}` in `--settings`. `session render` has no welcome: the avatar says only
what your agent sends.

`--check-in-after SECONDS` sets how long a silence lasts before the avatar speaks up, 0 to
3600, `0` for no check-in; a second check-in waits twice as long, then it stays quiet until
the user speaks. Left out, it keeps the default, about 10 seconds. Only a v2 avatar on the
default conversation runtime honours it; any other ignores it and keeps its usual check-in,
billed the same either way. A speech session does the same
with `{"checkin_after_s": 0}` in `--settings`. `session render` has no check-in.

### App tools on `session chat`

`--tools FILE` declares functions the avatar may call in this conversation: a JSON array
of 1 to 30 function tools (`type`, `name`, `description`, `parameters` as JSON Schema
2020-12, optional `strict` (ignored) and `x-atmee` `{mode, timeoutSeconds}`; see
[server.md](../plugins/atmee/skills/build-avatar-app/references/server.md#app-tools)). `--tool-instructions
FILE` (`-` reads stdin) is one text for all the tools, saying how and when to use them;
it needs `--tools`. The CLI sends both as `appTools: {tools, instructions}`. It only
checks the file is a JSON array of objects with a string `name` and sends it as written;
the API checks the limits (count, names, sizes, values) and answers `400 invalid_tools`,
naming the rule.

Every call reaches the visitor's LiveKit client as the RPC `atmee.tool`, which the page
that joins the room answers; `x-atmee.mode` `await` (with `timeoutSeconds`, 1 to 28) makes
the avatar wait for the answer. That page must be your own LiveKit client: LiveKit Meet
(`--open`, or the link the command prints) answers no `atmee.tool` call, so `await` calls
fail and `notify` calls are lost there. With `--tools` the command warns about it on
stderr.


## Speech sessions

```bash
atmee speech start --avatar ID [--max-seconds N] [--language L] [--settings FILE] [--instructions FILE] [--json]
atmee speech get SESSION_ID [--json]
atmee speech end SESSION_ID [--json]
```

A speech session is a speech-to-speech conversation over a WebSocket, without video, with
an avatar: it uses the avatar's persona and always its voice (`--avatar` is required; an
avatar without a voice answers `avatar_has_no_voice`). `start` reserves one and prints its
id, WebSocket `url`, when the connection token expires (60 seconds), the length granted
(and, when you asked for one, whether the key, plan or balance capped it) and the billing mode;
the token itself is printed only with `--json`, for the client that connects.
`--max-seconds` takes 60 to 3600 (default 600).

`--settings FILE` (`-` reads stdin) pins `session.start` fields from your backend: a JSON
object with any of `instructions`, `persona`, `facts`, `scenario`, `agenda`, `directive`,
`avatar_name`, `user_name`, `self_introduction`, `input`, `delegation`, `avatar_timezone`
and `user_timezone`. The client cannot set a pinned field, and pinned persona fields
override the avatar's. `--instructions FILE` pins the instructions alone (with
`--settings`, the file must not pin them too). The CLI refuses an unknown field; the API
checks the limits (`422 invalid_settings` names the field).

`get` shows the state, when billing started, `endsAt`, the end reason and cost, and, while
a connection is open after an `end`, when the end was requested. `end` settles a session
with no connection at once; with a connection open the session ends at its next usage
report, within 30 seconds, and is billed until then (`end` answers `active` and `get`
reads it `completed` once it settled). It is safe to repeat. A session nobody connects to
costs nothing and closes by itself (`failed`, `no_user_joined`) on the account's next read
or start once its token has been expired 30 seconds, otherwise within about 5 minutes. The
CLI streams no audio.

## Output and exit codes

- `--json` prints the Avatar API's own JSON (camelCase fields, e.g. `avatarId`,
  `selectionRequired`, `candidateId`). `create --wait --json` prints the settled avatar.
- Progress and notes go to stderr, so `--json` output can be piped.
- Exit 0 success, 1 failure (API error, failed build), 2 bad usage.
- Errors read `Error: <status> <code>: <message>`; a 429 adds `(retry in Ns)`.
