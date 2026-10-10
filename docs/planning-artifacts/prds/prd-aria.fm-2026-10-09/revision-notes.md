# Revision notes — 2026-10-10

Revision of `prd.md` and `addendum.md` against D33–D38 and the four reviews. Only those two files were edited. FR/NFR/UJ/SM IDs are unchanged; new ones continue the sequence.

**Dispositions (128 findings):** applied 112 · folded to OQ 5 · deferred 9 · rejected 2.

**New IDs:** FR-24 (Live Queue API access), FR-25 (Play-time failure and source availability), FR-26 (Local actions on Voice channel rows), NFR-8 (Proof discipline across repositories), NFR-9 (Accessibility). New sections: §6.4 Risks, §8.1 Deferred edge cases, addendum A6.

**New OQs:** OQ-10 to OQ-16. OQ-8 is marked resolved (D29). OQ-1, OQ-2, OQ-3, OQ-4, OQ-7 and OQ-9 were reworded.

## Decisions D33–D38

- [x] D33: §6.4 Risks (YouTube terms accepted, yt-dlp breakage, privileged intents, one voice connection per server, host capacity); FR-25 (auto-update with pinned fallback, "playback source unavailable", kill switch); §6.3 dependency.
- [x] D34: `/move` in FR-16 with the D29 rule; FR-11/FR-22 Discord claims now hold.
- [x] D35: FR-26 (ISRC then metadata re-resolution, disabled with reason); Non-Goal rewritten; FR-4 menu table.
- [x] D36: `/leave` mod-only (FR-16); auto-leave and discard on leave (FR-19).
- [x] D37: FR-12, FR-21, FR-22, FR-15 (hidden row affordances, disabled menu items with reason, transport disabled with reason). The FR-15 assumption is removed as resolved.
- [x] D38: every item in the autofix set (below).

## reconcile-decision-log.md (fixes 1–24)

| Fix | Disposition | Where |
|---|---|---|
| 1 §4.4 "can't be edited" | applied | §4.4 description |
| 2 FR-12 heading/lead | applied | FR-12 |
| 3 §6.1 scope + D27 bullets | applied | §6.1 |
| 4 Discord reorder command | applied (D34) | FR-16 `/move` |
| 5 FR-21 hide vs show, reason string | applied (D37 resolution, not the fix's wording) | FR-21; `control.external` copy aligned with FR-15 |
| 6 FR-20 contract additions | applied | FR-20 |
| 7 OQ order, OQ-8 tombstone | applied | §8 (bulleted list, OQ-8 resolved) |
| 8 Voice Session glossary vs bot idle | applied (D38 sub-states) | §3, FR-2, FR-4, FR-13, FR-23 |
| 9 Mirrored Playback glossary | applied | §3 |
| 10 OQ-1 | applied | §8 OQ-1 |
| 11 FR-5 append assumption | applied (confirmed by D27/D28; tag and index entry removed) | FR-5, §9 |
| 12 FR-13 citation D25 | applied | FR-13 |
| 13 count badge vs constant label | applied | FR-10, FR-23 |
| 14 boundary rule vs embeddable.music copy | applied | §0 copy convention, FR-20, FR-21, §6.3 item 1 |
| 15 UJ-1 climax | applied | UJ-1 |
| 16 NFR-2 states | applied | NFR-2 |
| 17 A5 lookup | applied | addendum A5 |
| 18 A5 identity scope | applied (direction: `guilds`, with fallback; architecture picks) | addendum A5 |
| 19 FR-2 invite hierarchy + D32 text | applied | FR-2 |
| 20 Non-Goal "mixing" | applied (D35) | §5, FR-26 |
| 21 FR order note | applied | §0 |
| 22 NFR-7 codename | applied | NFR-7 |
| 23 FR-18 per-entry flags | applied | FR-18 |
| 24 FR-1 vs FR-10 signed out | applied (tab hidden) | FR-1 |

## review-rubric.md

| # | Finding | Disposition | Where |
|---|---|---|---|
| RB-1 | [critical] YouTube terms / yt-dlp | applied (D33) | §6.4, FR-25, NFR-1, NFR-2, §6.3 |
| RB-2 | [high] one voice connection per server | applied | §3, FR-3 setup, FR-2 busy elsewhere, §6.4, OQ-4 |
| RB-3 | [medium] OQ-2 not open | applied | OQ-2 rewritten as the remaining architecture question |
| RB-4 | [medium] NFR-5 unbounded | applied | NFR-5 (+ assumption) |
| RB-5 | [low] no journey for an embeddable.music user | folded to OQ | OQ-7 |
| RB-6 | [high] SM-2 quality half unmeasurable | applied (independent monthly audit) | SM-2; report action is OQ-13 |
| RB-7 | [medium] SM-4 no target/instrument | folded to OQ | OQ-14 |
| RB-8 | [medium] scope growth unjustified | applied | §6.1 closing sentence |
| RB-9 | [high] hide vs show | applied (D37) | FR-12, FR-21, FR-22 |
| RB-10 | [high] no Discord reorder | applied (D34) | FR-16 |
| RB-11 | [medium] busy-elsewhere state | applied | §3, FR-2, FR-10 |
| RB-12 | [medium] Mirrored Playback exit states | applied | FR-13 |
| RB-13 | [medium] signed-out action state | folded to OQ | OQ-7 |
| RB-14 | [medium] match test checks only MVs | applied | FR-8 wrong-version rate |
| RB-15 | [medium] SM-3 vs FR-14 bounds | applied (p95 in both) | FR-14, SM-3 |
| RB-16 | [low] FR-9 ranking untestable | applied | FR-9 ordering case |
| RB-17 | [high] read-only statements | applied | §4.4, FR-12, §6.1 |
| RB-18 | [medium] Non-Goal vs Add to queue | applied (D35) | §5, FR-26 |
| RB-19 | [low] FR-5 refusal tagged assumption | applied | FR-5 (tag removed) |
| RB-20 | [high] provider-neutral rule vs copy | applied | §0, FR-20, FR-21, §6.3 |
| RB-21 | [medium] Voice Session glossary | applied | §3 |
| RB-22 | [medium] backend under-specified | applied | FR-24 |
| RB-23 | (same finding) move FR-13 pixel/colour detail to the UX spec | **rejected** | Moving it would delete testable consequences, which this revision may not do. Kept in FR-13. |
| RB-24 | [low] new interactions have no journey | applied | UJ-2 (sequential drags), UJ-3 (removing own pick) |
| RB-25 | mechanical: ID continuity, OQ order | applied | §0 note, §8 |
| RB-26 | mechanical: D31/D32 not cited | applied | FR-2 |
| RB-27 | mechanical: glossary drift (server/guild, mod tier, "Up next") | applied | §3 Server, Mod tier, "Up next" tab; FR-11 "server" |
| RB-28 | mechanical: Risks section missing | applied | §6.4 |
| RB-29 | mechanical: YouTube/yt-dlp dependency | applied | §6.3 |

## reconcile-adr-mock.md

| # | Disposition | Where |
|---|---|---|
| 1.1 FR-20 grep vs copy | applied | §0, FR-20 (grep shown failing first), FR-21 table, NFR-7, §6.3 item 1 |
| 1.2 remediation steps / install affordance | applied | FR-2 (provider help content, install URL, may-install), FR-20, §6.3 item 1 |
| 1.3 identity mark | applied | FR-4, FR-10, §6.3 item 2, A6 |
| 1.4 new canonical actions | applied | §6.3 item 3; generic noun "voice channel" folded into OQ-1 |
| 1.5 provider-owned queue vs §8 | applied | §3 Live Queue, FR-26, §5, §6.3 item 4 |
| 1.6 Remote Devices not used | applied (rationale in §4.7; glossary separates output switch from ADR §8 Output instead of renaming the term) | §4.7, §3 |
| 1.7 reason codes | applied | FR-21 table; FR-10 state → code |
| 1.8 history from a non-controller | applied | FR-13, §6.3 item 5 |
| 1.9 trust tier, runtime, token flow | applied | §6.3; token flow in OQ-2 |
| 2.1 menus per surface | applied | FR-4 table; Now Playing has no Remove (FR-12) |
| 2.2 reason inline, copy by code | applied | FR-4, FR-12, FR-21 |
| 2.3 empty-state copy, independent gates, icon dimming | applied | FR-10 table and gates; missing mock states are now specified in FR-10 (mocking them is UX work) |
| 2.4 idle summon skipped matcher | applied (mock already corrected) | FR-7, FR-9, FR-16 |
| 2.5 Match Candidates dialog | applied | FR-9, FR-11 picked chip; default focus is OQ-15 |
| 2.6 toasts, badge, sent marker | applied | FR-10 badge, FR-23 |
| 2.7 keyboard focus, undo, Now Playing excluded | applied | FR-12, FR-22; undo is OQ-16 |
| 2.8 sub-line, origin, avatar stack, switch a11y | applied | FR-13, FR-11, FR-18 origin; avatar stack stays under OQ-5 |
| 2.9a reduced motion / a11y NFR; Now Playing drag vs Add to queue | applied | NFR-9; FR-22 (pinned) + FR-26 |
| 2.9b "Next up" section label vs "Up next" tab | deferred (UX spec) | — |
| 2.9c mock eyebrow says "v0" | **rejected** | The mock is outside this revision's edit scope (prd.md and addendum.md only). |
| 3.1 permission proof | applied | NFR-6 |
| 3.2 sync proof instrument | applied | NFR-6, addendum A5 |
| 3.3 stale stream, OQ-9 gate | applied | FR-14, FR-10, FR-2, NFR-6 |
| 3.4 frozen test set, independent judge | applied | NFR-6, addendum A5 |
| 3.5 proof discipline | applied | NFR-8 |
| 3.6 NFR-3 proof | applied | NFR-3 |
| Hygiene: OQ numbering | applied | §8 |
| Hygiene: §6.1 read-only | applied | §6.1 |

## review-edge-cases.md

| EC | Sev | Disposition | Where |
|---|---|---|---|
| EC-01 | high | applied | §3 sub-states; FR-2, FR-4, FR-13, FR-23 |
| EC-02 | high | applied | FR-2 busy elsewhere (channel not named), FR-10 |
| EC-03 | med | applied | FR-16 serialized summons |
| EC-04 | critical | applied | FR-5 channel ID, FR-23 per-channel toasts |
| EC-05 | med | applied | FR-23 drop target re-evaluates |
| EC-06 | high | applied | FR-9 picker tied to Voice Session |
| EC-07 | high | folded to OQ | OQ-11 |
| EC-08 | high | folded to OQ (durability, OQ-12); outage display and full snapshot applied in FR-14 | OQ-12, FR-14 |
| EC-09 | med | deferred | §8.1 |
| EC-10 | med | applied | FR-14 (desktop client measured, mobile best effort) |
| EC-11 | low | applied | FR-2 signed-in identity shown |
| EC-12 | med | deferred | §8.1 |
| EC-13 | critical | applied | FR-18, FR-3, NFR-6 |
| EC-14 | med | applied | FR-19 |
| EC-15 | high | applied (D36) | FR-16 |
| EC-16 | med | applied | FR-17 |
| EC-17 | med | applied | FR-17 |
| EC-18 | med | applied | FR-11 |
| EC-19 | low | deferred | §8.1 |
| EC-20 | med | applied | §3 Queue Entry, FR-11 |
| EC-21 | critical | applied | FR-22, FR-16 |
| EC-22 | high | applied | FR-12, FR-17, FR-18, FR-22 |
| EC-23 | med | applied | FR-12, FR-22 (Now Playing pinned, not removable) |
| EC-24 | low | applied | FR-22 |
| EC-25 | med | applied | FR-22 |
| EC-26 | low | deferred | §8.1 |
| EC-27 | low | applied | FR-10 badge |
| EC-28 | high | applied | FR-7 |
| EC-29 | high | applied (album/playlist links refused, FR-16); direct YouTube URL folded to OQ-10 | FR-16, OQ-10 |
| EC-30 | med | applied | FR-4 |
| EC-31 | high | applied | FR-8, addendum A2 |
| EC-32 | high | applied | FR-25 |
| EC-33 | med | applied | FR-9 |
| EC-34 | high | applied | FR-9 (serialized, announced timeout, append on choice, no summon before match) |
| EC-35 | med | applied | FR-9 |
| EC-36 | med | applied | FR-5 pending entry |
| EC-37 | med | applied | FR-14 |
| EC-38 | med | applied (D35) | FR-26 |
| EC-39 | med | applied | FR-13 |
| EC-40 | med | applied | FR-13 |
| EC-41 | low | applied | FR-13 |
| EC-42 | med | deferred | §8.1 |
| EC-43 | med | deferred | §8.1 |
| EC-44 | high | applied | FR-14, FR-10 |
| EC-45 | low | deferred | §8.1 |
| EC-46 | low | deferred | §8.1 |
| EC-47 | med | applied | FR-4, FR-13 |

## Assumptions Index changes

Removed (resolved): FR-5 appends (D27/D28), FR-5 refusal of non-members (now a requirement), FR-15 transport disabled (D37). Reworded: FR-14 (p95), FR-17 (strict majority). Added: FR-14 5 s heartbeat, FR-25 three consecutive failures, NFR-5 underrun bound, NFR-6 at least 20 tracks, SM-2 monthly audit of 50. 18 inline tags, 18 index entries, one-to-one.
