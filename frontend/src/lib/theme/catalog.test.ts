import { describe, expect, it } from "vitest";
import { CATALOG, catalogEntry } from "./catalog";
import { derive } from "./derive";
import { parseTheme } from "./schema";
import { validateTheme } from "./validate";

// aria.fm-homx, and the gate aria.fm-njd2 asks for.
//
// A shipped theme that fails its own contrast floors is the exact failure this
// design exists to prevent, and it is invisible until someone selects it. So
// the catalog is held to the same validator as a palette a stranger pasted in.

describe("every built-in", () => {
  it.each(CATALOG.map((e) => [e.doc.name, e] as const))("%s parses", (_name, e) => {
    const r = parseTheme(e.doc);
    if (!r.ok) throw new Error(r.errors.map((x) => `${x.field}: ${x.message}`).join("; "));
    expect(r.ok).toBe(true);
  });

  it.each(CATALOG.map((e) => [e.doc.name, e] as const))("%s validates", (_name, e) => {
    const r = validateTheme(e.doc);
    expect(r.violations.map((v) => `${v.field}: ${v.message}`).join("; ")).toBe("");
  });

  it.each(CATALOG.map((e) => [e.doc.name, e] as const))(
    "%s derives without warning",
    (_name, e) => {
      expect(derive(e.doc).warnings).toEqual([]);
    },
  );
});

describe("the catalog as a whole", () => {
  it("has ten themes", () => {
    expect(CATALOG).toHaveLength(10);
  });

  it("has unique slugs, and finds them", () => {
    const slugs = CATALOG.map((e) => e.doc.slug);
    expect(new Set(slugs).size).toBe(slugs.length);
    expect(catalogEntry("nord")!.doc.name).toBe("Nord");
    expect(catalogEntry("no-such-theme")).toBeUndefined();
  });

  it("is dark-only until aria.fm-4vgw lands", () => {
    // Shipping a light built-in before the dark-only assumptions are removed
    // would put a known-broken theme in the picker.
    for (const e of CATALOG) expect(e.doc.mode, e.doc.name).toBe("dark");
  });

  it("ships tier B — the ramp is aria.fm's, not the palette's", () => {
    // Catppuccin's own surface0 sits 1.305 from its base where aria.fm's card
    // sits 1.098. Authoring the palette's ramp gives a differently-
    // proportioned aria.fm, not Catppuccin. See catalog.ts.
    for (const e of CATALOG) {
      expect(e.doc.tier, e.doc.name).toBe("B");
      expect(e.doc.tokens, e.doc.name).toBeUndefined();
      expect(e.doc.anchors, e.doc.name).toBeDefined();
    }
  });

  it("keeps each palette's accent without applying it", () => {
    // Inert until aria.fm-8tg5.1. Derived palettes must not contain it.
    for (const e of CATALOG) {
      expect(e.doc.accent, e.doc.name).toMatch(/^#[0-9a-f]{6}$/);
      const { tokens } = derive(e.doc);
      expect(Object.values(tokens), e.doc.name).not.toContain(e.doc.accent);
    }
  });

  it("carries attribution for every theme", () => {
    // docs/THEME-CREDITS.md is generated from these, and a theme shipped
    // without a licence line is a theme shipped without permission.
    for (const e of CATALOG) {
      expect(e.upstream, e.doc.name).toMatch(/\S+\/\S+/);
      expect(e.license, e.doc.name).toMatch(/^MIT(\/X11)?$/);
      expect(e.sourcedFrom.length, e.doc.name).toBeGreaterThan(20);
    }
  });
});
