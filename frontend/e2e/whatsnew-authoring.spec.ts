import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "@playwright/test";
import { installBackend, installSocket, signedInDefaults } from "./fixtures/backend";

// aria.fm-a6ij. v0.7.6 shipped a modal where one bullet had a description and
// three were bare lines, and it reached users because this modal is awkward to
// see in development: it keys off the running version, and a dev build is
// 0.0.0-dev, which has no authored notes.
//
// internal/whatsnew guards the AUTHORING — every bullet carries a description.
// This guards the other half: that an authored description actually renders as
// a second line. Between the two there is no way for the shipped modal to look
// like 0.7.6's again without a test going red.
//
// Reads the real files rather than a fixture. A fixture would agree with itself
// forever; the defect was in authored copy, and the next one will be too.

const RELEASES = join(import.meta.dirname, "..", "..", "docs", "releases");

/** The whatsnew bullets of every authored release, straight off disk. */
function authoredReleases(): { version: string; bullets: string[] }[] {
  const out: { version: string; bullets: string[] }[] = [];
  for (const name of readdirSync(RELEASES)) {
    if (!name.startsWith("v") || !name.endsWith(".md")) continue;
    const text = readFileSync(join(RELEASES, name), "utf8");
    const front = /^---\n([\s\S]*?)\n---/.exec(text);
    if (!front) continue;
    const bullets = [...front[1].matchAll(/^\s+-\s+"(.*)"\s*$/gm)].map((m) =>
      // YAML double-quoted: the only escape these carry is \".
      m[1].replace(/\\"/g, '"'),
    );
    if (bullets.length > 0) out.push({ version: name.slice(0, -3), bullets });
  }
  return out;
}

const releases = authoredReleases();

test("there are authored releases to check", () => {
  // Without this the loop below would pass by doing nothing at all.
  expect(releases.length).toBeGreaterThan(0);
});

for (const release of releases) {
  test(`${release.version}: every bullet renders a headline and a description`, async ({
    page,
  }) => {
    await installBackend(page, {
      ...signedInDefaults,
      PendingWhatsNew: {
        version: release.version,
        changelog_url: `https://gitlab.com/cmdly/aria.fm/-/releases/${release.version}`,
        bullets: release.bullets,
      },
    });
    await installSocket(page);
    await page.goto("/");

    const dialog = page.getByRole("dialog");
    await expect(dialog.getByText(`What's new in ${release.version}`)).toBeVisible({
      timeout: 10_000,
    });

    const items = dialog.locator("ul > li");
    await expect(items).toHaveCount(release.bullets.length);

    for (let i = 0; i < release.bullets.length; i++) {
      // The emoji is a direct child of the li; the headline and the body are
      // the two spans in the text column beside it. One span means a bullet
      // rendered as a bare line — the 0.7.6 defect, seen from the outside.
      const lines = items.nth(i).locator("div > span");
      await expect(
        lines,
        `${release.version} bullet ${i + 1} renders as a bare line: ${release.bullets[i]}`,
      ).toHaveCount(2);
      // And neither line may be empty, which would render as a headline above
      // a blank row.
      await expect(lines.nth(0)).not.toBeEmpty();
      await expect(lines.nth(1)).not.toBeEmpty();
    }
  });
}
