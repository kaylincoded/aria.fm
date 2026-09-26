import { useEffect } from "react";
import { X } from "lucide-react";
import type { WhatsNewNotes } from "../types/ui";

// What's New (aria.fm-7lx1). One content component, two entry points:
// WhatsNewModal wraps it standalone for the first-launch-after-update
// path; Preferences ▸ About embeds WhatsNewContent directly for the
// on-demand path. Tone target: an Arc/Notion release announcement —
// restrained, well-spaced, no dismissal guilt, no feature-tour chrome.

// Bullets are authored emoji-led with an optional headline — detail split
// at the first em-dash: the part before renders as the row's claim line
// (larger, lighter, with the emoji), the part after as the supporting sub
// — the claim/sub rhythm from the site's terms/hero pages. Tolerant of
// bullets missing either the emoji or the dash (rendered as a bare claim).
function splitLeadingEmoji(bullet: string): { emoji: string | null; text: string } {
  const m = /^(\p{Extended_Pictographic}(?:\uFE0F)?(?:\u200D\p{Extended_Pictographic}(?:\uFE0F)?)*)\s*/u.exec(
    bullet,
  );
  if (!m) return { emoji: null, text: bullet };
  return { emoji: m[1], text: bullet.slice(m[0].length) };
}

function splitBullet(bullet: string): { emoji: string | null; headline: string; body?: string } {
  const { emoji, text } = splitLeadingEmoji(bullet);
  const dash = text.indexOf(" — ");
  if (dash < 0) return { emoji, headline: text };
  return { emoji, headline: text.slice(0, dash), body: text.slice(dash + " — ".length) };
}

export function WhatsNewContent({ notes }: { notes: WhatsNewNotes }) {
  return (
    // min-h-0 so this can shrink inside a height-bounded parent; without it a
    // flex child refuses to go below its content and the list never scrolls.
    <div className="flex flex-col gap-5 min-h-0">
      {/* Outside the scroller on purpose: the heading stays put, and the
          scrollbar stops running the full height of the box and passing
          under the close button. */}
      <div className="shrink-0 text-lg font-light text-foreground">
        What's new in {notes.version}
      </div>
      {/* pr-3 keeps the scrollbar off the text. No max-height here — the
          parent supplies the bound, so this is inert wherever it is not
          height-constrained (Preferences renders the same component). */}
      <ul className="flex flex-col gap-4 overflow-y-auto min-h-0 pr-3">
        {notes.bullets.map((b, i) => {
          const { emoji, headline, body } = splitBullet(b);
          return (
            <li key={i} className="flex items-start gap-3">
              {emoji ? (
                <span className="text-xl leading-none shrink-0 mt-0.5">{emoji}</span>
              ) : null}
              <div className="flex flex-col gap-0.5">
                <span className="text-base font-light text-foreground leading-snug">
                  {headline}
                </span>
                {body ? (
                  <span className="text-sm text-muted-foreground/85 leading-relaxed">
                    {body}
                  </span>
                ) : null}
              </div>
            </li>
          );
        })}
      </ul>
      <a
        href={notes.changelog_url}
        target="_blank"
        rel="noopener noreferrer"
        className="shrink-0 text-xs text-primary hover:underline"
      >
        Full changelog
      </a>
    </div>
  );
}

export function WhatsNewModal({
  notes,
  onClose,
}: {
  notes: WhatsNewNotes;
  onClose: () => void;
}) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <div
      className="fixed inset-0 z-40 flex items-center justify-center bg-scrim/75"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-label={`What's new in ${notes.version}`}
        // Height is bounded as well as width. Only the width was, so in a
        // short window — a tiling WM giving the app a wide, shallow slot, or
        // anyone dragging the window flat — the modal grew past the viewport
        // and was clipped at BOTH ends by the centring, taking the heading
        // and the changelog link with it. Notes are authored per release and
        // can be any length, so no bullet count makes this safe.
        className="relative w-[440px] max-w-[90vw] max-h-[90vh] flex flex-col bg-card border border-border rounded-lg shadow-2xl px-6 py-6"
        onClick={(e) => e.stopPropagation()}
      >
        <button
          onClick={onClose}
          className="absolute top-3 right-3 p-1 text-muted-foreground/80 hover:text-foreground transition"
          aria-label="Close what's new"
        >
          <X size={16} />
        </button>
        <WhatsNewContent notes={notes} />
      </div>
    </div>
  );
}
