// Shared interaction-motion vocabulary (aria.fm-ahn).
//
// The one sanctioned hover animation in the app: a springy grow on
// *controls you operate* — transport buttons, hearts, slider thumbs.
// Browse surfaces (cards, rows, grids) stay still by design.
//
// The overshoot bezier (a gentle back-out) is what makes the grow/shrink
// feel sprung rather than eased — it lands a hair past target and
// settles. Press gives a small dip from the hovered size (115 -> 105);
// anything deeper reads as the control flinching.
//
// NOTE: Tailwind v4 scale-* sets the native CSS `scale` property (not
// `transform`), so `scale` must be in the transition list — listing
// `transform` instead makes the grow/shrink snap with no animation.
export const CONTROL_SPRING =
  "transition-[scale,color,background-color,opacity] duration-200 " +
  "ease-[cubic-bezier(0.34,1.56,0.64,1)] hover:scale-115 active:scale-105 " +
  "motion-reduce:transition-none motion-reduce:hover:scale-100 motion-reduce:active:scale-100";
