import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import type { ImgHTMLAttributes, SyntheticEvent } from "react";

// Backoff for a failed load (aria.fm-qbbg). Most failures are transient: /img
// is served by the sidecar, whose restart takes ~800ms, and src never changes
// afterwards. These three attempts span that window.
const RETRY_MS = [400, 1200, 3000];

// retrySrc makes a distinct URL per attempt so neither the WebView's HTTP
// cache nor the proxy's own layer can hand back the failure. The proxy reads
// only "u", so an extra parameter is inert to it.
function retrySrc(src: string, attempt: number): string {
  if (attempt === 0 || src.startsWith("data:")) return src;
  return `${src}${src.includes("?") ? "&" : "?"}_r=${attempt}`;
}

// An <img> that fades in when its bytes arrive, but paints at once if it was
// already decoded at mount (aria.fm-2ew3).
//
// Every cover-art <img> is this component because it owns failure
// (aria.fm-qbbg): a load error swaps in the neutral art block and retries
// behind it, so the broken-image glyph and alt text never reach the window.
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

  // A new src gets the full retry budget and a clean error state.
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
    // The call sites' no-art block, in the image's own box so nothing reflows.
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

// useImgRetry is FadeImg's backoff without its box, for decorative images that
// own their opacity (the hero photo and the frost) and so already hide a
// failure; this makes it recoverable (aria.fm-qbbg).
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
