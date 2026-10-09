// Scoped row scrolling for detail pages (aria.fm-fb7u).
//
// Element.scrollIntoView also scrolls overflow:hidden ancestors, such as the
// page region wrapper in App.tsx, which the wheel cannot scroll back. This
// scrolls only the card's own container (PageStack's data-page-scroll) and
// falls back to scrollIntoView outside the stack.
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
