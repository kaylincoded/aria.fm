// A single, app-wide IntersectionObserver for "do this once when the
// element (nearly) scrolls into view". TrackRow uses it to defer warming
// an artist/album's detail until its row approaches the viewport, instead
// of firing warm calls for every row on mount — on a 650-row library that
// turned into a burst of hundreds of prefetch calls the instant the list
// rendered, most for rows the user never scrolls to.
//
// One observer for the whole app (cheaper than an observer per row); each
// element fires its callback once, then is unobserved.

type Cb = () => void;

const callbacks = new Map<Element, Cb>();
let observer: IntersectionObserver | null = null;

function ensureObserver(): IntersectionObserver | null {
  if (observer) return observer;
  if (typeof IntersectionObserver === "undefined") return null;
  observer = new IntersectionObserver(
    (entries) => {
      for (const e of entries) {
        if (!e.isIntersecting) continue;
        const cb = callbacks.get(e.target);
        if (cb) {
          callbacks.delete(e.target);
          observer?.unobserve(e.target);
          cb();
        }
      }
    },
    // Warm a little before the row enters the viewport so a quick scroll
    // doesn't outrun the prefetch.
    { rootMargin: "200px 0px" },
  );
  return observer;
}

// observeInView fires cb once the first time el (nearly) enters the
// viewport, then stops observing it. Returns a cleanup that unobserves if
// cb hasn't fired yet. When IntersectionObserver is unavailable (e.g. a
// non-browser test env) cb fires immediately, degrading to eager warming.
export function observeInView(el: Element, cb: Cb): () => void {
  const obs = ensureObserver();
  if (!obs) {
    cb();
    return () => {};
  }
  callbacks.set(el, cb);
  obs.observe(el);
  return () => {
    if (callbacks.delete(el)) obs.unobserve(el);
  };
}
