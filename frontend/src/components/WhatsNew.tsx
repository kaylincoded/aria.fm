import { useEffect } from "react";
import { X } from "lucide-react";
import type { WhatsNewNotes } from "../types/ui";

// What's New (aria.fm-7lx1). One content component, two entry points:
// WhatsNewModal wraps it standalone for the first-launch-after-update
// path; Preferences ▸ About embeds WhatsNewContent directly for the
// on-demand path. Tone target: an Arc/Notion release announcement —
// restrained, well-spaced, no dismissal guilt, no feature-tour chrome.

export function WhatsNewContent({ notes }: { notes: WhatsNewNotes }) {
  return (
    <div className="flex flex-col gap-5">
      <div className="text-lg font-light text-foreground">
        What's new in {notes.version}
      </div>
      {/* Bullets arrive emoji-led from the authored front-matter, so no
          list markers — each line is self-contained. */}
      <ul className="flex flex-col gap-3">
        {notes.bullets.map((b, i) => (
          <li key={i} className="text-sm text-foreground/85 leading-relaxed">
            {b}
          </li>
        ))}
      </ul>
      <a
        href={notes.changelog_url}
        target="_blank"
        rel="noreferrer"
        className="text-xs text-primary hover:underline"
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
      className="fixed inset-0 z-40 flex items-center justify-center bg-black/75"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-label={`What's new in ${notes.version}`}
        className="relative w-[440px] max-w-[90vw] bg-card border border-border rounded-lg shadow-2xl px-6 py-6"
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
