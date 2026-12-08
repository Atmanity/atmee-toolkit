# How Atmee pricing works

## Contents

- Credits
- Plans and packs
- What costs credits
- Who pays
- Controlling spend
- Sponsoring
- Earnings

The structure below changes rarely. The numbers in it change often and are
never written here: read them from a live source (SKILL.md, Pricing) and say
the date you read them.

## Credits

- Everything is paid in credits. The API reports microcredits: divide by 100
  for credits.
- An account holds three buckets: **plan** credits (granted each billing
  cycle), **top-up** credits (bought as add-on credit packs) and **coupon**
  credits (promotions). `get_balance` shows each bucket, what running
  sessions hold, and the next expiry (`nextExpiry`, soonest first).
- Plan credits are spent first and expire at the end of each billing period.
  Pack credits expire one year after they were bought (`nextExpiry` shows
  the soonest); a downgrade doesn't cancel them.
- `spendableMicrocredits` is what a new session can start on. It is the only
  balance to report; ignore any balance another tool returns. There is
  one kind of credit: it pays for every model (V2 HD, V2, V1) at that
  model's rate.
- A session **reserves** credits when it starts and gives back the unused
  part when it ends (`billingMode: reserve`). Enterprise **metered** keys are
  billed for what they use, with no fixed session length; Atmee sets them up.

## Plans and packs

- A Free plan and paid monthly plans. A paid plan grants more credits each
  cycle and lifts the limits: longer sessions, more usage, more
  customisation. Names, prices and limits: Studio → Billing.
- For the account in hand, `get_account`: `plan` (its code and name, the
  credits it grants each cycle, when the cycle ends, a plan change scheduled
  for the cycle's end) and `limits` (longest session, sessions at once, how
  many API-created avatars, whether the API is on at all).
- Add-on credit packs top up without changing the plan. Every account,
  Free included, can buy them, and each pack grants the same credits on
  every plan. Prices and amounts: Studio → Billing or the public costs
  page.
  What a credit costs depends on how it was bought: plan credits come cheaper
  than packs (the public costs page has the figures).
- Every account has API access (keys, MCP, CLI), whatever its plan, Free
  included. Only an admin can switch it off for one account: then
  `get_account` `limits.apiAccess` is false, a key can't be created (`403
  api_access_not_in_plan`) and sessions answer `403 api_access_disabled`. Coupon
  credits are not held to the Free plan's daily limit.
- **Atmee V2.** Anyone can talk to any avatar, V2 and V2 HD included, on
  any credits at that model's rate. Building Atmee V2 avatars needs
  Pro and up (`403 v2_access_required` below Pro: upgrade to Pro, or make
  Atmee V1). Video clips are on every plan, Free
  included, and need no Atmee V2 access. Building Atmee V2 HD avatars
  needs Growth and up (`403 v2hd_access_required` below Growth: upgrade to
  Growth, or make Atmee V2). Existing V2 and V2 HD avatars keep chatting,
  sharing and embedding on any plan; editing them needs Pro and up for V2
  and Growth and up for V2 HD.
- **Atmee V2 HD** comes with Growth and up (Growth, Scale and custom
  plans; Pro includes Atmee V2, not V2 HD);
  `get_account` `limits.v2Pro` says whether this account may create it.
  Below Growth, upgrade to Growth (`get_account`
  `links.billing`) or make Atmee V2. It bills at its own rates, the
  `pricing.*V2Hd*` fields (`sessionV2HdPerMinuteMicrocredits` for a
  conversation, `renderV2HdPerMinuteMicrocredits` for an avatar session;
  quote the live figures; when a server does not report them, say so and
  point to `links.billing` rather than quoting a number).
  Existing V2 HD avatars keep working; a V2 HD call the account may not
  make answers `403 v2hd_access_required`.
- **Signature avatars** on atmee.ai (the monetized ones) take a paid plan's
  credits, pack credits or coupon credits, never the Free plan's.

## What costs credits

| What | Charged | Live price |
|---|---|---|
| A conversation through the Session API | per minute, counted from the moment both the visitor and the avatar are in the room; a v2 avatar can cost more than a v1 one; an Atmee V2 HD avatar has its own rate | `get_account` `pricing.sessionPerMinuteMicrocredits` for a v1 avatar, `pricing.sessionV2PerMinuteMicrocredits` for a v2 one (an older server without it charges the first for both), `pricing.sessionV2HdPerMinuteMicrocredits` for a V2 HD one |
| Rendering an avatar for the developer's own agent (the render path) | per minute while the render lasts, less than a conversation on the same engine | `pricing.renderV1PerMinuteMicrocredits`, `pricing.renderV2PerMinuteMicrocredits`, `pricing.renderV2HdPerMinuteMicrocredits` |
| A seed (a v2 avatar's captured talking clip) | per seed (can be zero) | `pricing.previewClipMicrocredits` |
| Generating portraits, enhancing a portrait, designing a voice through the avatars server | **per call**, charged when at least one output comes back: a portrait call makes up to two portraits (one from Gemini, one from Grok; `count: 1` makes the Gemini one only) for the same price, and so does an enhancement; a voice design is one price too. A paid plan's **free generation allowance** pays first and credits pay the rest; each answer splits it into `microcreditsFree` and `microcreditsCharged` | `get_account` `pricing.generation` (`portraitsMicrocredits` is one portrait call); what is left of the allowance this cycle: `pricing.generation.freeAllowance.remainingMicrocredits` |
| A speech session (speech-to-speech, no video) | per minute from the first usage report | `pricing.speechPerMinuteMicrocredits` |
| A clip (`generate_clip`, `atmee generate clip`, an mp4 of 1 to 15 seconds, with or without sound) | a price per clip by its size (a larger size costs more) and its length: up to 5, 10 or 15 seconds, charged at the next length up (a 7-second clip pays the 10-second price), only when it comes back; the free generation allowance never pays for clips; on every plan, Free included, no Atmee V2 access needed (`limits.videoGeneration` false, `403 video_generation_not_in_plan`, means video generation was turned off for the account: contact support) | `pricing.generation.clipPrices`: each size's `prices` (`upToSeconds`, `microcredits`). A server without `clipPrices` charges each size's `pricing.generation.clipSizes` `microcredits` for any length. An older server without it reports `clipPer15SecondsMicrocredits` (pro rata per 15 seconds) or `clipPerSecondMicrocredits` (times the seconds). None of them: clips aren't offered |
| Generating in Studio (portraits, enhancement, voice design, thumbnails, covers) | the same prices and free allowance as the avatars server: Studio calls the same API | shown on each button |
| A minute with a Signature (monetized) avatar on atmee.ai | per minute, paid by a visitor at more than the avatar's standard rate; its owner pays the standard rate, and API sessions are never charged it | `pricing.monetizedPerMinuteMicrocredits` for a v1 avatar, `pricing.monetizedV2PerMinuteMicrocredits` for a v2 one |

Nothing is charged for a session nobody joined (`no_user_joined`), a start
refused for capacity (`503 no_capacity`) or a v2 avatar not ready yet (`409
avatar_not_ready`). Selecting an older seed again captures nothing and
charges nothing.

To estimate what an app will cost: the account's per-minute price for its
path, times the minutes the developer expects, against the plan's limits
(session length and sessions at once bite before money does).

## Who pays

- Sessions started with an API key are billed to the key's account. The
  visitor needs no Atmee account and is never charged.
- On atmee.ai a signed-in visitor talks on their own credits, unless the
  avatar's owner sponsors them.

## Controlling spend

- **Per API key:** a spend cap per window (daily, monthly or total), a
  longest session, sessions at once, and optionally one avatar only. Keys
  are created in Studio → API or with `atmee keys create`; `get_api_key`
  shows the cap, what is spent and when the window resets. A new key gets
  a default monthly cap unless one is set; a key can also have no cap
  (`--spend-cap none`), and then it can spend the account's whole balance,
  auto top-ups included. A start or a generation past the cap answers
  `402 api_key_spend_cap_reached` (its message says how much is used and
  when it resets); a running session that reaches it ends with `endReason`
  `api_key_spend_cap_reached`, not `balance_exhausted`.
- **Per session:** `maxDurationSeconds`. The server grants the smallest of
  the request, the key's limit, the plan's limit and what the balance can pay
  for, and reports it as `actualDurationSeconds`.
- **Out of credits:** `402 insufficient_credits`. The owner tops up in Studio
  → Billing; never retry the start in a loop.

## Sponsoring

An avatar can have its own **sponsor pool**: credits moved from the account
into the avatar so that visitors talk on them instead of their own. Its
settings: the most one session may spend, how long one sponsored session may
last (`maxSessionSeconds`, at most the creator's plan length), what happens when the pool runs
out (pause, or spend the account's balance), automatic top-up, and whether
visitors with no Atmee account may talk (with a daily allowance per
visitor). Credits that no session holds can be withdrawn back.

A signed-in agent or user can sponsor directly, as can Studio → Billing or an
API key with `billing:write`. On a shared account, a signed-in user must be
its owner or an admin. To let anyone talk free without an account:

1. Make the avatar public or unlisted (`update_avatar`, or `atmee avatars
   update ID --visibility unlisted`).
2. Fund it (`grant_sponsor`, or `atmee avatars sponsor grant ID MICROCREDITS`).
3. Turn on anonymous access (`update_sponsor`, or `atmee avatars sponsor
   update ID --anonymous --anonymous-daily-seconds N`).

The money tools (`grant_sponsor`, `update_sponsor`, `withdraw_sponsor`) need
`confirm: true`: ask the user first. Refusals name the next step:

- `avatar_not_budget_managed`: nothing was funded yet; grant credits or turn
  on auto top-up first.
- `avatar_not_shared`: the avatar is private; make it public or unlisted.
- `auto_topup_incomplete`: `autoTopupEnabled` needs a threshold and an amount;
  send both with it.
- `monetized_avatar_cannot_be_sponsored`: turn monetization off first, or
  leave it unsponsored.

## Earnings

Verified creators on atmee.ai turn avatars into Signature avatars and earn
for the minutes visitors pay for with plan, pack or coupon credits.
`get_account` doesn't report what they earn a minute:
quote no figure, and point to the Help Center through the docs
(`get_account`'s `links.docs`). The creator must be 18 or older, verified
(or hold documented authorisation for the person the avatar represents) and
selected by Atmee: `https://www.atmee.ai/creator-monetization-terms`.

- Earnings are switched on per avatar in Studio (the Finalize step), for a
  public or unlisted avatar that meets the eligibility rules Studio shows; a
  plan allows a limited number of earning avatars.
- Payouts go to the creator's Stripe Connect account, on request, above a
  minimum.
- Sponsored sessions and the owner's own sessions earn nothing, and a
  sponsored avatar can't also earn.
- Sessions started through an API key never earn: the account is talking to
  its own avatar.
