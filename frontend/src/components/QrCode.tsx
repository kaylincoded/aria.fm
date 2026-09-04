import { useMemo } from "react";
import qrcode from "qrcode-generator";

// QR as an SVG of <rect>s (aria.fm-xzbk.2). A canvas was rejected because
// the tile is scaled by layout and a raster goes soft at every size that is
// not its native one; a hand-rolled encoder was rejected as the kind of
// thing that is subtly wrong in a way nobody notices until a phone can't
// read it. qrcode-generator is MIT, zero-dep and ships its own .d.ts.
//
// Error-correction H (30%) is what lets the monogram knockout sit over the
// middle of the code: the knockout is a SIBLING element drawn by the caller
// over this SVG, not baked into the modules, so the encoded data stays
// intact and the mark can be restyled without re-encoding.
//
// Dark modules on the caller's white tile, never inverted: older camera
// apps scan light-on-dark codes unreliably.
export function QrCode({
  value,
  className,
}: {
  value: string;
  className?: string;
}) {
  const { n, rects } = useMemo(() => {
    // Type 0 lets the library pick the smallest version that fits.
    const qr = qrcode(0, "H");
    qr.addData(value);
    qr.make();
    const count = qr.getModuleCount();
    const out: string[] = [];
    for (let r = 0; r < count; r++) {
      for (let c = 0; c < count; c++) {
        if (qr.isDark(r, c)) out.push(`M${c} ${r}h1v1h-1z`);
      }
    }
    return { n: count, rects: out.join("") };
  }, [value]);
  return (
    <svg
      viewBox={`0 0 ${n} ${n}`}
      shapeRendering="crispEdges"
      className={className}
      role="img"
      aria-label="QR code to sign in from your phone"
    >
      <path d={rects} fill="hsl(0 0% 6%)" />
    </svg>
  );
}
