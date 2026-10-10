# Polish notes — External Live Queues PRD (2026-10-10)

Three passes over `prd.md` and `addendum.md`: decisions D39–D42 applied, then a structure pass and a prose pass. Both editorial skills were present (`~/.claude/skills/bmad-editorial-review-structure/SKILL.md`, `~/.claude/skills/bmad-editorial-review-prose/SKILL.md`). Neither references other files. Both are written to *propose* changes; at the caller's request I applied the changes in place instead of emitting recommendation tables.

## Word counts (`wc -w`)

| File | Before | After |
|---|---|---|
| `prd.md` | 10,580 | 8,842 |
| `addendum.md` | 1,467 | 3,405 |
| Total | 12,047 | 12,247 |

The PRD came out about 16% shorter but missed the ≤ 8k aim by about 840 words. Three things account for that:
- **New content (about +450 words):** the D39–D42 consequences, D43 owners and revisit points on 11 OQs, two NFR-2 states, a new §9 entry and the §8.1 server-mute note.
- **Kept on purpose (about 1,150 words):** the Glossary (580, terms and definitions verbatim) and the Assumptions Index (213), both required.
- **Testable consequences:** what remains is mostly these. To cut further, I would have had to move FR bodies (the FR-20 role contract, the FR-18 state list) or delete consequences. I did neither (see "Not changed").

Counting only alphanumeric tokens (table pipes, `—` and `·` excluded), the PRD went from 10,016 to about 8,420.

## Step 1 — decisions applied

| Decision | Where | What |
|---|---|---|
| D39 | FR-9 | The picker opens with the top-ranked candidate pre-selected and focus on the list. Arrow keys change the selection; Enter confirms the highlighted candidate. Replaces "Default focus is OQ-15". |
| D40 | FR-12, FR-16 | Removal is immediate with no confirmation. The toast offers Undo for about 5 s, restoring the entry to the slot it held. `/remove`'s reply carries an Undo button with the same effect and window. No tag, since the number is decided. |
| D41 | FR-19 (retitled "Leaves when idle, and moderator moves"), FR-3, FR-2, FR-16 | The Live Queue follows a mod's move. Old-channel aria.fm users see "embeddable.music moved to {channel}" and drop to busy elsewhere. A mod disconnect counts as `/leave` and discards the queue. |
| D42 | FR-25 (retitled "...restarts and..."), FR-16, FR-18, A5 | The Live Queue (including Now Playing and its position) survives a restart or redeploy. The bot rejoins within N minutes `[ASSUMPTION: N = 2]` and resumes near its position, and a failed rejoin is announced. A restart is not a leave. FR-18 publishes restart outcomes. |
| D43 | §8 | Every open OQ now ends with an owner and a revisit point. OQ-11, -12, -15 and -16 are marked "Resolved by D-n (FR-x)", in the same style as OQ-8. |

New provisional reason codes are in A7.2: `session.agent_moved` (D41) and `session.rejoin_failed` (D42). NFR-2 now lists "bot moved by a mod" and "bot failed to rejoin after a restart".

**Assumptions:** 19 inline tags, and §9 matches them one for one. The only new tag is FR-25 N = 2. No tag was removed. The `[ASSUMPTION]` in §0 describes the convention and is not counted. The addendum has no tags.

## Step 2 — what moved where

Sixteen blocks moved from the PRD into five addendum sections: A6 extended, A7–A10 new. Wherever the PRD points to one of them, it says that the content is part of the requirement.

| From (PRD) | To (addendum) | Kind |
|---|---|---|
| FR-10 state copy table | A7.1 | Copy table; the PRD keeps the state → code rule. |
| FR-21 reason-code copy table | A7.2 | Copy table; the PRD keeps the declared capabilities. |
| FR-2 invite-block helper text and picker note | A7.3 | Copy |
| FR-9 picker title, duration line and field list | A7.4 | Copy and layout |
| Toast strings collected from FR-13, FR-16, FR-23 | A7.5 | Copy (the key strings also stay inline) |
| FR-4 menus-per-surface table | A8.1 | UI spec |
| FR-4 channel-name rendering (bidi isolate, stripped controls, clamped combining marks, fallback) | A8.2 | Mechanism |
| FR-13 output-switch layout (output group, divider, 40 px, icons, rose, max width, accessible names) | A8.3 | UI spec |
| FR-22 Alt+Up/Down, boundary announcement, 300 ms step batching | A8.4 | Mechanism |
| FR-23 in-place acknowledgement (4 s mark, 4 s toast coalescing, every source list) | A8.5 | UI spec |
| §6.3 five decisions for the Live Queue SDK ADR | A6 (numbered list above the table) | One source of truth with the A6 table that already cited "item 1..5" |
| §0 FR-ID ordering explanation | A9 | Rationale |
| §6.1 "why remove and reorder are in v1" paragraph, and §6.2's "moved into v1" aside | A9 | Rationale |
| §4.7 why Live Queue is a new role, not Remote Devices | A9 | Rationale |
| NFR-6 probe, sync and match-quality procedures | A10.1–A10.3 | Proof how-to; NFR-6 keeps a one-sentence summary and the 20-track tag. |
| NFR-8 proof-discipline list | A10.4 | Proof how-to |

New, not moved: an A5 "Restart persistence" bullet (D42 direction for architecture), and a header paragraph at the top of the addendum explaining the A1–A5 vs A6–A10 split.

Other structural changes inside the PRD:
- §0 shrank from four paragraphs of meta to three short ones.
- Feature descriptions became one or two sentences each, because they restated their FRs.
- FR-2's invite sub-list became one paragraph.
- FR-10's 11-row table became one rule that points to A7.1.
- FR-13's single 250-word bullet became three bullets.
- FR-22's three rejection and reconcile bullets became one.

## Step 3 — prose

- Active voice where the actor was hidden, for example "Tokens are held by the core's secret store" became "The core's secret store holds the tokens", and "Isolation is enforced by embeddable.music's server" became "embeddable.music's server enforces isolation".
- Filler removed, for example "From then on aria.fm knows, without the user doing anything" and "the same as".
- Bare "embeddable" in prose became "embeddable.music" (NFR-4, §6.4 host row, A5). These stayed: the literal grep string "embeddable" (FR-20), the codename `embeddable.bot` (Glossary, A3, A4), and `api.embeddable.music`.
- No bare "aria" anywhere.
- Glossary term names are unchanged. One definition was reworded: "*Exactly the bot today's code calls embeddable.bot*" became "*Today's code calls it embeddable.bot*". Two others had small grammatical trims that keep the meaning: Requester ("whether from" became "from") and Live Queue ("Exactly one Live Queue exists per…, so at most one per server"). The rest is verbatim.
- Addendum A1–A5 prose was tightened the same way, and file:line references were kept.

## Checks run

- The set of FR/NFR/UJ/SM/OQ IDs is identical before and after (`grep -oE` diff, no output).
- Inline `[ASSUMPTION]` tags: 19 = 19 §9 entries.
- Every A7.x, A8.x and A10.x cited in the PRD exists in the addendum.

## Not changed, and why

- **Glossary:** kept verbatim as instructed. It is the largest remaining section (580 words).
- **The FR-20 role-contract list and the FR-18 state list** stay inline even though they read as technical how. Moving them would leave FR-20 and FR-18 with no body of their own.
- **Risks, Non-Goals, MVP scope, Success Metrics, Open Questions, §8.1 and §9:** kept, with prose tightening only.
- **UJ-1–UJ-3:** prose trims only, with the same beats and quotes.
- **Inline copy strings inside consequences** (for example "Play in ✌️・ｖｉｂｉｎｇ", "Only songs can be played in a voice channel.") stay where the string *is* the testable consequence. Only tables and layout moved.

## For Kaylin to look at

1. **D41 vs FR-3 / FR-2 busy-elsewhere.** D41's notice names the channel the bot moved to. FR-3 previously guaranteed that a busy-elsewhere user receives no channel name, and FR-2 said busy elsewhere "never names that channel". I applied D41 as a single, explicit exception in both places: the name is sent once, in the move notice, and nothing else about that channel. If that isn't what you meant, the notice should drop `{channel}`.
2. **D41 doesn't cover server-mute**, which the old OQ-11 asked about. I added it to §8.1 as deferred rather than inventing behavior.
3. **D42 doesn't say what happens to the Live Queue after a failed rejoin** (kept, or discarded as on leave). FR-25 requires only that the failure is announced.
4. **Undo and rejoin-failure copy** is marked "to be set in `bmad-ux`" in A7, not drafted.
5. **OQ-12** counts as resolved, but D43 keeps its bound N with architecture, so the OQ line names Winston as the owner of N.
