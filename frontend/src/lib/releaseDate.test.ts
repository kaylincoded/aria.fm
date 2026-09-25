import { describe, expect, it } from "vitest";
import { formatReleaseDate, precisionOf, releaseYear } from "./releaseDate";

// aria.fm-px0i. The album page showed a bare year because release_date was
// sliced to four characters. Showing the full date is only possible when
// Spotify says there IS a full date: release_date is "1981", "1981-12" or
// "1981-12-25", and release_date_precision says which.
//
// The failure these exist to prevent is not a wrong format, it is an invented
// one — rendering "1981" as "January 1, 1981", a month and a day nobody
// claimed.

describe("formatReleaseDate", () => {
  it("renders the fullest form it was actually given", () => {
    expect(formatReleaseDate("1981-12-25", "day")).toBe("December 25, 1981");
    expect(formatReleaseDate("1981-12", "month")).toBe("December 1981");
    expect(formatReleaseDate("1981", "year")).toBe("1981");
  });

  it("never invents a month or a day", () => {
    // THE regression. Date("1981") parses fine and toLocaleDateString would
    // render a January the first that Spotify never said existed.
    expect(formatReleaseDate("1981", "year")).not.toMatch(/January/);
    expect(formatReleaseDate("1981-12", "month")).not.toMatch(/\d{1,2},/);
  });

  it("does not drift a day across the timezone boundary", () => {
    // A bare ISO date is UTC midnight, so anywhere behind UTC a Date-based
    // implementation renders the 25th as the 24th. Parsed by hand for this.
    expect(formatReleaseDate("1981-12-25", "day")).toContain("25");
    expect(formatReleaseDate("2020-01-01", "day")).toBe("January 1, 2020");
  });

  it("falls back to counting parts when precision is absent", () => {
    // Responses cached before the field was plumbed through, and any caller
    // that does not pass it.
    expect(formatReleaseDate("1981-12-25")).toBe("December 25, 1981");
    expect(formatReleaseDate("1981-12")).toBe("December 1981");
    expect(formatReleaseDate("1981")).toBe("1981");
  });

  it("believes the string over a precision that claims more than it carries", () => {
    // A response disagreeing with itself must not produce "undefined 1981".
    expect(formatReleaseDate("1981", "day")).toBe("1981");
    expect(formatReleaseDate("1981-12", "day")).toBe("December 1981");
  });

  it("renders nothing rather than a guess for junk", () => {
    for (const v of [undefined, "", "not-a-date", "81", "19811225"]) {
      expect(formatReleaseDate(v as string | undefined)).toBeUndefined();
    }
    expect(formatReleaseDate("1981-13-01", "day")).toBe("1981");
    expect(formatReleaseDate("1981-12-99", "day")).toBe("December 1981");
  });
});

describe("precisionOf", () => {
  it("prefers what Spotify said", () => {
    expect(precisionOf("1981-12-25", "year")).toBe("year");
    expect(precisionOf("1981", "day")).toBe("day");
  });

  it("infers from the shape when unstated, and rejects nonsense", () => {
    expect(precisionOf("1981-12-25")).toBe("day");
    expect(precisionOf("1981-12")).toBe("month");
    expect(precisionOf("1981")).toBe("year");
    expect(precisionOf("nope")).toBeNull();
    expect(precisionOf(undefined)).toBeNull();
  });
});

describe("releaseYear", () => {
  it("is the year of any shape, or nothing", () => {
    expect(releaseYear("1981-12-25")).toBe("1981");
    expect(releaseYear("1981")).toBe("1981");
    expect(releaseYear("junk")).toBeUndefined();
    expect(releaseYear(undefined)).toBeUndefined();
  });
});
