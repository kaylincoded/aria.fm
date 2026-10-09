// Counts with the right noun (aria.fm-o27b).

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
 * Grouped with toLocaleString: a four-figure library reads badly without it.
 */
export function plural(count: number, singular: string, pluralForm?: string): string {
  const word = count === 1 ? singular : (pluralForm ?? `${singular}s`);
  // A non-finite count is a bug upstream, but rendering "NaN tracks" is a
  // better failure than throwing inside a render.
  const n = Number.isFinite(count) ? count.toLocaleString() : String(count);
  return `${n} ${word}`;
}
