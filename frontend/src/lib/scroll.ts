// Scoped row scrolling for detail pages (aria.fm-fb7u).
//
// Element.scrollIntoView walks EVERY scrollable ancestor, and an
// overflow:hidden box counts as one. The page region wrapper in App.tsx is
// overflow-hidden, so when anything inside a card overflowed it (the
// FrostPanel's fixed 100vh frost image did, until PageStack started clipping
// cards), scrollIntoView shifted the wrapper too — and nothing the user can
// do with the wheel scrolls it back. Landing on the playing track from the
// artist page left the whole stage cut off at the top.
//
// This scrolls only the card's own scroll container, which PageStack marks
// with data-page-scroll. Falls back to scrollIntoView outside the stack.
export function scrollRowToCenter(
  el: HTMLElement,
  behavior: ScrollBehavior = "auto",
) {
  const container = el.closest<HTMLElement>("[data-page-scroll]");
  if (!container) {
    el.scrollIntoView({ block: "center", behavior });
    return;
  }
  // Rects, not offsetTop: the row's offsetParent is whatever positioned
  // wrapper sits between it and the container. The card's in-flight
  // translate is horizontal only, so the vertical delta is unaffected.
  const cr = container.getBoundingClientRect();
  const er = el.getBoundingClientRect();
  const top =
    container.scrollTop + (er.top - cr.top) - (cr.height - er.height) / 2;
  container.scrollTo({ top: Math.max(0, top), behavior });
}
