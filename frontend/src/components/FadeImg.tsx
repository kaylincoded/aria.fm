import { useLayoutEffect, useRef, useState } from "react";
import type { ImgHTMLAttributes, SyntheticEvent } from "react";

// An <img> that fades in when its bytes arrive — and doesn't when they're
// already here (aria.fm-2ew3). Cover art pops in one tile at a time on a
// first visit as the proxy streams each file; on a revisit the proxy's disk
// cache makes them instant, and fading an image that's already decoded would
// just delay it. So: complete-at-mount paints at once, anything else rises
// over the same 300ms the page's sections do.
export function FadeImg({
  className = "",
  onLoad,
  ...rest
}: ImgHTMLAttributes<HTMLImageElement>) {
  const ref = useRef<HTMLImageElement>(null);
  // shown flips when the image can paint; instant skips the transition
  // for images that were decoded before the first frame.
  const [shown, setShown] = useState(false);
  const [instant, setInstant] = useState(false);
  useLayoutEffect(() => {
    const el = ref.current;
    if (el?.complete && el.naturalWidth > 0) {
      setInstant(true);
      setShown(true);
    }
  }, []);
  const handleLoad = (e: SyntheticEvent<HTMLImageElement>) => {
    setShown(true);
    onLoad?.(e);
  };
  return (
    <img
      ref={ref}
      {...rest}
      onLoad={handleLoad}
      className={`${className} ${
        instant
          ? ""
          : "transition-opacity duration-300 ease-out motion-reduce:transition-none"
      } ${shown ? "opacity-100" : "opacity-0"}`}
    />
  );
}
