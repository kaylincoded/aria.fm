# In-app bug reports

A listener can report a problem from inside aria.fm without an account,
anonymously or with an email address for follow-up questions. This document
is the design; the epic is `aria.fm-gxdu` and each section names its bead.

## Decisions

| Question | Decision |
|---|---|
| Receiving service | A Cloudflare Worker at `report.aria.fm` |
| Where reports land | Confidential issues in a private GitLab project (`cmdly/aria.fm-reports`) |
| Email retention | Erased when the report is closed, and 90 days after sending at the latest |
| What a report can carry | Description (required); app version and OS (always); recent log, a window screenshot and what was playing (each opt-in, each shown before sending) |

The app never holds a GitLab token. Anything shipped in the binary can be
pulled out of it, and a token would let anyone write to the project. The
Worker holds it, and the Worker is the only thing that talks to GitLab.

## What the listener sees

**Entry points**

- Preferences → About: "Report a problem".
- The held-playback toast. Its action is "Check for outages"; once pressed,
  the toast gives way to one that says "Spotify looks fine?" with the action
  "Report a problem", prefilled with the Playback category. Not before: the
  first thing someone whose music stopped needs is one obvious step.

**The form** (an overlay, like Preferences)

1. *What happened?*: required, 10 to 5,000 characters.
2. *What were you doing when it happened?*: optional, up to 5,000.
3. *Category*: Playback, Library, Sign-in, Looks wrong, Something else.
4. *Include with this report*, each with a "View" that shows exactly what
   would be sent:
   - App version and system: always, shown read-only.
   - Recent log: off. The last 200 KB of `aria.log`, scrubbed (below).
   - Screenshot of the aria.fm window: off. Previewed.
   - What was playing: off. The current track and the player's recent
     errors; it reveals listening, so it is never on by default.
5. *Can we contact you?*
   - "Send anonymously" (default).
   - "You can email me about this report" and an email field.

   Under it, in plain words: "Your email is kept only with this report, in a
   private project only aria.fm's maintainer can read. It's erased when the
   report is closed, or after 90 days at the latest, and never used for
   anything else." with a link to the full policy on aria.fm.
6. *Send*. While it sends, the button says so. On success the overlay shows
   the report's reference (`R-7KQ2M`) with Copy, and closes on Done.
   On failure it says why in a sentence, keeps everything typed, and offers
   Retry. A draft survives closing the overlay and restarting the app.

Anonymous means anonymous: no email, no install id, no account id, no
hostname. The Worker sees the sender's IP to rate-limit and does not store
it.

## Log scrubbing (in the app, before anything is shown)

Applied to the log and to "what was playing", in this order, each with a
fixture test:

- Access, refresh and client tokens, `Bearer …`, `authorization: …`,
  credential blobs, anything after `token=` / `code=` in a URL.
- The account's username and user id (replaced with `<user>`), and the
  Spotify Connect device name (`<device>`).
- The hostname (aria.fm's own device name includes it) and the home
  directory (`~`).
- IPv4 and IPv6 addresses, MAC addresses, email addresses.

The listener sees the scrubbed text, so what they approve is what is sent.

## The wire

```
GET  https://report.aria.fm/v1/challenge   -> {challenge, difficulty, expires, sig}
POST https://report.aria.fm/v1/reports     <- {challenge, sig, nonce, report}
                                           -> {reference}
```

- **Proof of work.** The challenge is 16 random bytes, an expiry five minutes
  out and a difficulty, signed with HMAC-SHA256. The app finds a nonce whose
  `SHA-256(challenge ‖ nonce)` starts with `difficulty` zero bits (about a
  second on a laptop at the default). The Worker checks the signature, the
  expiry and the work, and that the challenge was not used before (a used
  challenge is remembered until it expires). Raising the difficulty is a
  config change, so a flood can be made expensive without a release.
- **The report** is JSON, at most 4.5 MB on the wire (a 3 MB screenshot,
  base64-encoded, plus the rest). Every field is typed and length-capped, unknown fields are
  refused, and control characters other than newline and tab are stripped.
  The screenshot is a PNG: its signature, its IHDR and dimensions (at most
  4096 × 4096) are checked, and every ancillary chunk (text, EXIF, time) is
  dropped before upload.

## The Worker

**Abuse and DDoS, from the outside in**

1. Cloudflare's network absorbs volumetric attacks before the Worker runs.
2. A WAF rate-limiting rule on `/v1/` per IP (20 requests in 10 seconds,
   then blocked for 10 seconds) as the outer fence.
3. Per-address limits inside, counted exactly by the ledger Durable Object:
   10 challenges and 2 reports a minute. The ledger keys them by an HMAC of
   the address, never the address, and drops them after two minutes.
   Cloudflare's rate-limit bindings were tried first and dropped: they
   count per location and eventually, and let 30 challenges in a second
   through (aria.fm-gxdu.9).
4. Proof of work on every report, single-use.
5. A global cap (a Durable Object counter): past 500 reports in a day the
   Worker answers 503 and stops calling GitLab, so a flood cannot exhaust the
   project or the token's API quota.
6. Requests carrying an `Origin` header are refused: the app is not a
   browser, and this stops a web page from submitting through a visitor's
   browser.
7. Body size is checked from `Content-Length` before reading, and again while
   reading.

**Cross-site scripting and injection**

- The Worker serves no HTML. Every response is JSON with
  `Content-Type: application/json`, `X-Content-Type-Options: nosniff`,
  `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'` and
  `Cache-Control: no-store`. It never echoes input; errors are fixed strings.
- Everything the listener wrote goes into the GitLab issue inside a fenced
  code block whose fence is longer than any run of backticks in the text, so
  it renders as text and cannot become Markdown, HTML, a link, a mention, a
  quick action (`/close`) or an image. GitLab sanitizes its rendering as
  well; this does not rely on it.
- The title is built from the category and the reference only, never from
  user text.
- References are generated by the Worker (Crockford base32, no ambiguous
  letters).

**Into GitLab**

- One confidential issue per report, with labels `category::playback`,
  `os::linux`, `version::v0.7.4`, and `has-email` when there is one.
- The log and the screenshot are uploaded as project files and linked from
  the issue.
- The email, if given, goes in an **internal note**, never the description:
  GitLab keeps the description's edit history, and a deleted note is gone.
- The token is a project access token on `cmdly/aria.fm-reports` only, with
  the Reporter role and `api` scope, rotated yearly. Held as a Worker secret.

**Retention** (a scheduled Worker, daily)

- For each issue labeled `has-email` that is closed, or was opened more than
  90 days ago: delete the email note, remove the label, add `email-erased`.
- A failure is reported, not swallowed: the run logs each issue it could not
  clean and the next day's run tries it again.

## Privacy page

`aria.fm/privacy/bug-reports` (the site repo) says in plain words: what a
report contains and what is opt-in, that anonymous reports carry nothing that
identifies the sender, where reports are stored, who can read them, the email
retention promise, that IPs are used for rate limiting and not stored, and
how to ask for a report to be deleted (by its reference).

## Where the code lives

The Worker is its own repository, `aria.fm-report` (TypeScript, vitest,
wrangler); its README has the local smoke run and the stand-up steps.

## Who does what

Agents build and test the Worker, the app side and the page. These need a
human: a Cloudflare account and the `report.aria.fm` DNS record, the private
GitLab project and its token, setting the Worker's secrets, and the first
deploy.
