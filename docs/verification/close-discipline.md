# Close discipline — the report, and what it says today

`scripts/close-discipline.sh` re-derives the audit's close-discipline numbers
in one command. Deriving them the first time took a full audit pass, which is
why the 73% figure for September 2026 was a surprise rather than a known
number (aria.fm-r20g, w6-proof-enforcement-11).

## Output, 2026-09-13

```
closed issues      280
bare close         97 (34%)
carries proof      62 (22%)
waived             3 (1%)

by month closed
month     closed  bare  proof  waived  bare rate
2026-05      124    55      0       0  44%
2026-07       66    22      4       0  33%
2026-08        7     4      0       0  57%
2026-09       83    16     58       3  19%
```

## The numbers reproduce

`--check` re-derives the three settled months against the figures recorded in
`docs/planning-artifacts/audit-remediation/w6-proof-enforcement.md`:

```
  ok    2026-05  closed=124 bare=55
  ok    2026-07  closed=66 bare=22
  ok    2026-08  closed=7 bare=4
```

Red-proven rather than trusted: changing an expected value to 999 produces
`FAIL 2026-05 closed=124 bare=55 (audit recorded closed=999 bare=55)` and
exit 1.

Those months are settled history — nothing closed in May can change unless the
database is rewritten — so a moved number means either the query drifted from
the one the audit ran, or the history did. Both are worth failing over.

## What it says

**September's bare-close rate went 73% → 19%**, and the mechanism is visible
in the raw counts: the month's bare closes are still **16**, exactly what the
audit recorded, while total closures went from 22 to 83. Not one bare close
has been added since the gate went in; the rate fell because everything
closed since carries evidence. The hook (`scripts/proof-gate.sh`) and
the CI backstop (`scripts/check-close-proof.sh`) are why — this session hit
the hook repeatedly and had to go back for evidence each time.

**The 97 bare closes are unchanged**, because nothing has been done about them
yet — they are history, and the gate deliberately only governs new closes.
Their triage is `aria.fm-eazm`. The total rate falling from 44% to 34% is
arithmetic, not improvement: the denominator grew.

**Three waivers exist.** That column is here so waivers stay visible as they
accumulate. `WAIVED:` is a legitimate outcome — some things genuinely cannot
be proven — but a climbing waiver rate is the same failure as a climbing
bare-close rate in better clothes. Three is worth glancing at; thirty would be
worth a conversation.
