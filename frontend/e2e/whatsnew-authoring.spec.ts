import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "@playwright/test";
import { installBackend, installSocket, signedInDefaults } from "./fixtures/backend";

// aria.fm-a6ij. The modal is hard to see in development (a dev build has no
// authored notes), so this renders every authored release. internal/whatsnew
// guards that every bullet has a description; this guards that it renders as
// a second line. Reads the real files, since the defects live in authored copy.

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
      // The headline and the body are the two spans beside the emoji. One span
      // means a bullet rendered as a bare line.
      const lines = items.nth(i).locator("div > span");
      await expect(
        lines,
        `${release.version} bullet ${i + 1} renders as a bare line: ${release.bullets[i]}`,
      ).toHaveCount(2);
      // And neither line may be empty.
      await expect(lines.nth(0)).not.toBeEmpty();
      await expect(lines.nth(1)).not.toBeEmpty();
    }
  });
}
