// Toggle is a styled on/off switch — the native checkbox renders as an
// unstyled square in WebKitGTK, so anywhere a boolean preference shows
// up we use this pill instead.
export function Toggle({
  checked,
  onChange,
  label,
  disabled,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  label?: string;
  // Held while the change the last click asked for is still being applied.
  // Some preferences restart the librespot session, which takes a few
  // seconds, and a second click inside that window queues another restart
  // on top of the one in flight (aria.fm-5s81).
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      aria-busy={disabled || undefined}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`relative inline-flex h-5 w-9 flex-shrink-0 items-center rounded-full transition-colors ${
        checked ? "bg-primary" : "bg-secondary border border-border"
      } ${disabled ? "cursor-not-allowed opacity-50" : ""}`}
    >
      <span
        className={`inline-block h-3.5 w-3.5 rounded-full bg-white shadow transition-transform ${
          checked ? "translate-x-[18px]" : "translate-x-[3px]"
        }`}
      />
    </button>
  );
}
