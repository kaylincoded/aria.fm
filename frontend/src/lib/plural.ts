// Counts with the right noun. "1 tracks" shipped on every album with a single
// track — which is every single, so it was on screen constantly (aria.fm-o27b).
//
// Seven call sites each interpolated a count and a hardcoded plural noun, so
// each was independently wrong and none of them looked wrong: the bug only
// appears at exactly one, and the sample data everyone develops against has
// more than one of everything.

/**
 * `count` followed by the noun, agreeing in number:
 *
 *   plural(1, "track")   -> "1 track"
 *   plural(0, "track")   -> "0 tracks"
 *   plural(1234, "track") -> "1,234 tracks"
 *
 * The plural form defaults to the singular plus "s"; pass one explicitly for
 * anything that does not inflect that way.
 *
 * Grouped with toLocaleString because every call site was already doing it, or
 * should have been — a four-figure library reads badly without it.
 */
export function plural(count: number, singular: string, pluralForm?: string): string {
  const word = count === 1 ? singular : (pluralForm ?? `${singular}s`);
  // A non-finite count is a bug upstream, but rendering "NaN tracks" is a
  // better failure than throwing inside a render.
  const n = Number.isFinite(count) ? count.toLocaleString() : String(count);
  return `${n} ${word}`;
}
