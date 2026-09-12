import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import type { ImgHTMLAttributes, SyntheticEvent } from "react";

// Backoff for a failed load (aria.fm-qbbg). Most failures here are transient
// rather than fatal: /img is served by the sidecar, and a restart under the
// shell's guard takes ~800ms, during which every image that fires gets a
// connection error and — because src never changes afterwards — stays broken
// for the life of the mount. These three attempts span that window.
const RETRY_MS = [400, 1200, 3000];

// retrySrc makes a distinct URL per attempt so neither the WebView's HTTP
// cache nor the proxy's own layer can hand back the failure. The proxy reads
// only "u", so an extra parameter is inert to it.
function retrySrc(src: string, attempt: number): string {
  if (attempt === 0 || src.startsWith("data:")) return src;
  return `${src}${src.includes("?") ? "&" : "?"}_r=${attempt}`;
}

// An <img> that fades in when its bytes arrive — and doesn't when they're
// already here (aria.fm-2ew3). Cover art pops in one tile at a time on a
// first visit as the proxy streams each file; on a revisit the proxy's disk
// cache makes them instant, and fading an image that's already decoded would
// just delay it. So: complete-at-mount paints at once, anything else rises
// over the same 300ms the page's sections do.
//
// It also owns failure, which is why every cover-art <img> in the app is this
// component (aria.fm-qbbg): a load error swaps in the neutral art block on
// the same frame and retries behind it. The WebView's broken-image glyph and
// the alt text beside it must never reach the window — a missing image has to
// be indistinguishable from one that hasn't arrived.
export function FadeImg({
  className = "",
  onLoad,
  onError,
  src,
  alt = "",
  ...rest
}: ImgHTMLAttributes<HTMLImageElement>) {
  const ref = useRef<HTMLImageElement>(null);
  // shown flips when the image can paint; instant skips the transition
  // for images that were decoded before the first frame.
  const [shown, setShown] = useState(false);
  const [instant, setInstant] = useState(false);
  // attempt indexes RETRY_MS; errored means the box is showing the neutral
  // block, either between attempts or for good.
  const [attempt, setAttempt] = useState(0);
  const [errored, setErrored] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  useLayoutEffect(() => {
    const el = ref.current;
    if (el?.complete && el.naturalWidth > 0) {
      setInstant(true);
      setShown(true);
    }
  }, []);

  // A new src is a fresh image: it gets the full retry budget, and it gets it
  // without inheriting the previous one's failure.
  useEffect(() => {
    clearTimeout(timer.current);
    setAttempt(0);
    setErrored(false);
  }, [src]);

  useEffect(() => () => clearTimeout(timer.current), []);

  const handleLoad = (e: SyntheticEvent<HTMLImageElement>) => {
    setShown(true);
    onLoad?.(e);
  };

  const handleError = (e: SyntheticEvent<HTMLImageElement>) => {
    onError?.(e);
    setShown(false);
    setErrored(true);
    const delay = RETRY_MS[attempt];
    if (delay === undefined) return; // budget spent: the block is final
    timer.current = setTimeout(() => {
      setAttempt((a) => a + 1);
      setErrored(false);
    }, delay);
  };

  if (errored || !src) {
    // The same neutral block the call sites render when there is no art at
    // all, wearing the image's own box so nothing reflows around it.
    return <div className={`${className} bg-secondary`} aria-hidden />;
  }

  return (
    <img
      ref={ref}
      {...rest}
      src={retrySrc(src, attempt)}
      alt={alt}
      onLoad={handleLoad}
      onError={handleError}
      className={`${className} ${
        instant
          ? ""
          : "transition-opacity duration-300 ease-out motion-reduce:transition-none"
      } ${shown ? "opacity-100" : "opacity-0"}`}
    />
  );
}

// useImgRetry is FadeImg's backoff without its box, for the two decorative
// images that own their own opacity (the hero photo and the frost): they
// hold at opacity 0 until a load succeeds, so a failure there is already
// invisible — what it isn't, without this, is recoverable (aria.fm-qbbg).
export function useImgRetry(src: string | undefined): {
  src: string | undefined;
  onError: () => void;
} {
  const [attempt, setAttempt] = useState(0);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  useEffect(() => {
    clearTimeout(timer.current);
    setAttempt(0);
  }, [src]);

  useEffect(() => () => clearTimeout(timer.current), []);

  const onError = useCallback(() => {
    const delay = RETRY_MS[attempt];
    if (delay === undefined) return;
    timer.current = setTimeout(() => setAttempt((a) => a + 1), delay);
  }, [attempt]);

  return { src: src === undefined ? undefined : retrySrc(src, attempt), onError };
}
