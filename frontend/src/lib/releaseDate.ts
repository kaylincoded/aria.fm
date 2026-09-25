// Spotify's release_date is not a date. It is a string of one of three
// shapes — "1981", "1981-12" or "1981-12-25" — and release_date_precision
// says which ("year" | "month" | "day"). Older catalogue is routinely
// year-only (aria.fm-px0i).
//
// So formatting is not a formatting problem, it is a truthfulness one.
// `new Date("1981")` parses, and toLocaleDateString would happily render it
// as "January 1, 1981" — a month and a day Spotify never claimed. Every
// function here is written to say only as much as it was told.
//
// Parsed by hand rather than through Date. A bare "1981-12-25" is treated as
// UTC midnight, which in any timezone behind UTC renders as the 24th; adding
// a time to force local parsing is a second thing to get wrong. The parts are
// already in the string.

export type ReleasePrecision = "year" | "month" | "day";

const MONTHS = [
  "January", "February", "March", "April", "May", "June",
  "July", "August", "September", "October", "November", "December",
];

/**
 * How much of the date is usable. Prefers Spotify's own precision, and falls
 * back to counting the parts when it is absent — a response that predates the
 * field being plumbed through, or any other caller that omits it.
 */
export function precisionOf(
  date: string | undefined,
  stated?: string,
): ReleasePrecision | null {
  if (!date) return null;
  if (stated === "year" || stated === "month" || stated === "day") return stated;
  const parts = date.split("-");
  // A four-character first part is not a year — "nope" is four characters.
  // Digits, or this reports a precision for a string it cannot read.
  if (!/^\d{4}$/.test(parts[0])) return null;
  if (parts.length >= 3) return "day";
  if (parts.length === 2) return "month";
  if (parts.length === 1) return "year";
  return null;
}

/** The year alone, for surfaces too small for more. */
export function releaseYear(date: string | undefined): string | undefined {
  if (!date) return undefined;
  const year = date.slice(0, 4);
  return /^\d{4}$/.test(year) ? year : undefined;
}

/**
 * The fullest honest rendering of a release date:
 *
 *   day    "December 25, 1981"
 *   month  "December 1981"
 *   year   "1981"
 *
 * Returns undefined rather than a partial guess when the string is not a
 * shape we recognise — the caller renders nothing, which is what it did
 * before this existed.
 */
export function formatReleaseDate(
  date: string | undefined,
  stated?: string,
): string | undefined {
  const precision = precisionOf(date, stated);
  if (!date || !precision) return undefined;

  const [y, m, d] = date.split("-");
  if (!/^\d{4}$/.test(y)) return undefined;
  if (precision === "year") return y;

  const monthIndex = Number(m) - 1;
  const month = MONTHS[monthIndex];
  // A precision that claims more than the string carries is the response
  // disagreeing with itself. Fall back to what is actually there.
  if (!month) return y;
  if (precision === "month") return `${month} ${y}`;

  const day = Number(d);
  if (!Number.isInteger(day) || day < 1 || day > 31) return `${month} ${y}`;
  return `${month} ${day}, ${y}`;
}
