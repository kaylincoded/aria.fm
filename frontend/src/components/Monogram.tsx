// The aria.fm monogram: the app icon's "a." (electron/build/aria-monogram.svg),
// inlined so it takes theme colors and needs no fetch. The letterform follows
// currentColor, the dot is the brand rose. Re-export from the source SVG
// rather than hand-tuning the geometry (aria.fm-b0a4).
// dotShift tracks the dot in by that many glyph units for large renderings
// (aria.fm-h9f9): optical spacing doesn't scale, and the gap that reads as a
// period at 20px reads as two objects at 600px.
export function Monogram({
  size = 20,
  className,
  dotShift = 0,
}: {
  size?: number;
  className?: string;
  dotShift?: number;
}) {
  return (
    <svg
      viewBox="0 0 256 256"
      width={size}
      height={size}
      className={className}
      aria-hidden
    >
      <g transform="translate(23.667 190.982) scale(0.264630)">
        <path fill="currentColor" d="M283 -480Q381 -480 440 -399Q440 -398 441 -396Q441 -396 441 -396Q441 -415 441 -474Q442 -474 443 -476Q459 -476 510 -476Q510 -475 512 -474Q512 -356 512 -1Q511 -1 510 0Q493 0 443 0Q442 0 441 -1Q441 -21 441 -79Q441 -79 441 -79Q387 4 278 4Q278 4 278 4Q278 4 277 4Q180 4 107 -73Q46 -147 46 -235Q46 -237 46 -240Q46 -335 113 -408Q184 -480 283 -480ZM116 -240Q116 -239 116 -237Q116 -153 183 -99Q225 -66 276 -66Q385 -66 427 -172Q437 -204 437 -235Q437 -238 437 -245Q437 -289 410 -336Q363 -409 284 -409Q179 -409 131 -309Q116 -273 116 -240Z" />
        <path fill="var(--mono-dot, var(--color-primary))" transform={dotShift ? `translate(${-dotShift} 0)` : undefined} d="M691.52 -100Q691.52 -100 692.52 -100Q714.52 -100 730.52 -83Q742.52 -68 742.52 -52Q742.52 -51 742.52 -49Q742.52 -28 723.52 -12Q709.52 0 691.52 0Q672.52 0 657.52 -14Q642.52 -30 642.52 -48Q642.52 -49 642.52 -52Q642.52 -71 658.52 -87Q673.52 -100 691.52 -100Z" />
      </g>
    </svg>
  );
}
