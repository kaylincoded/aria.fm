// Renders a markdown report into a standalone, aria.fm-themed HTML page.
// Usage: bun scripts/render-report.mjs <input.md> <output.html>
import { readFileSync, writeFileSync } from "node:fs";

const [, , inPath, outPath] = process.argv;
const md = readFileSync(inPath, "utf8");
const title = (md.match(/^#\s+(.+)$/m)?.[1] ?? "Report").replace(/\s*—.*$/, "");

const html = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>${title}</title>
<link rel="stylesheet" href="https://cdn.jsdelivr.net/gh/highlightjs/cdn-release@11.9.0/build/styles/github-dark.min.css">
<style>
  :root {
    --bg: hsl(0 0% 0%); --card: hsl(0 0% 6%); --card-2: hsl(0 0% 8%);
    --fg: hsl(0 0% 98%); --muted: hsl(0 0% 62%); --border: hsl(0 0% 14%);
    --primary: hsl(350 80% 60%); --primary-soft: hsl(350 80% 60% / 0.14);
    --ok: hsl(150 55% 55%); --warn: hsl(38 92% 58%); --bad: hsl(0 75% 60%);
    --radius: 14px;
    --sans: -apple-system, BlinkMacSystemFont, "SF Pro Display", "SF Pro Text", "Inter", system-ui, sans-serif;
    --mono: "SF Mono", "JetBrains Mono", ui-monospace, "Cascadia Code", monospace;
  }
  * { box-sizing: border-box; }
  html { scroll-behavior: smooth; scroll-padding-top: 2rem; }
  body {
    margin: 0; background: var(--bg); color: var(--fg);
    font-family: var(--sans); letter-spacing: -0.011em; line-height: 1.65;
    -webkit-font-smoothing: antialiased;
    background-image:
      radial-gradient(1100px 520px at 78% -8%, hsl(350 80% 60% / 0.13), transparent 60%),
      radial-gradient(820px 480px at -6% 4%, hsl(265 80% 60% / 0.08), transparent 55%);
    background-attachment: fixed;
  }
  .shell { max-width: 1180px; margin: 0 auto; padding: 0 clamp(1rem, 4vw, 3rem) 8rem; }

  /* ---- hero ---- */
  header.hero { padding: clamp(3rem, 9vw, 6.5rem) 0 2.5rem; }
  .eyebrow {
    display: inline-flex; align-items: center; gap: .55rem; font-family: var(--mono);
    font-size: .72rem; letter-spacing: .14em; text-transform: uppercase; color: var(--primary);
    border: 1px solid var(--primary-soft); background: var(--primary-soft);
    padding: .4rem .8rem; border-radius: 999px; margin-bottom: 1.4rem;
  }
  .eyebrow::before { content:""; width:7px; height:7px; border-radius:50%; background:var(--primary); box-shadow:0 0 12px 2px var(--primary); }
  h1.title {
    font-size: clamp(2.1rem, 5.6vw, 3.7rem); line-height: 1.04; margin: 0 0 1rem; font-weight: 800;
    letter-spacing: -0.03em;
    background: linear-gradient(180deg, #fff 30%, hsl(0 0% 66%)); -webkit-background-clip: text; background-clip: text; color: transparent;
  }
  .lede { color: var(--muted); font-size: 1.06rem; max-width: 60ch; }

  /* ---- layout ---- */
  .layout { display: grid; grid-template-columns: 1fr; gap: 2.5rem; }
  @media (min-width: 1000px) { .layout { grid-template-columns: 230px 1fr; align-items: start; } }
  nav.toc { position: sticky; top: 1.6rem; font-size: .86rem; display: none; }
  @media (min-width: 1000px) { nav.toc { display: block; } }
  nav.toc .toc-head { font-family: var(--mono); font-size:.68rem; letter-spacing:.16em; text-transform:uppercase; color:var(--muted); margin: 0 0 .9rem .2rem; }
  nav.toc a { display:block; color: var(--muted); text-decoration:none; padding:.32rem .7rem; border-left:2px solid transparent; border-radius: 0 6px 6px 0; transition: all .15s; }
  nav.toc a:hover { color: var(--fg); background: var(--card); }
  nav.toc a.h3 { padding-left: 1.5rem; font-size:.8rem; }
  nav.toc a.active { color: var(--primary); border-left-color: var(--primary); background: var(--primary-soft); }

  /* ---- prose ---- */
  article { min-width: 0; }
  article > :first-child { margin-top: 0; }
  h2 { font-size: 1.65rem; font-weight: 750; letter-spacing:-0.02em; margin: 3.4rem 0 1.1rem; padding-top: 1.4rem; border-top: 1px solid var(--border); }
  h2:first-of-type { border-top: none; padding-top: 0; }
  h3 { font-size: 1.18rem; font-weight: 700; margin: 2.2rem 0 .8rem; color: hsl(0 0% 90%); }
  h2 .anchor, h3 .anchor { opacity:0; color: var(--primary); text-decoration:none; margin-left:.4rem; font-weight:400; }
  h2:hover .anchor, h3:hover .anchor { opacity:.8; }
  p, li { color: hsl(0 0% 86%); }
  a { color: var(--primary); text-underline-offset: 3px; text-decoration-color: var(--primary-soft); }
  a:hover { text-decoration-color: var(--primary); }
  strong { color: #fff; font-weight: 680; }
  hr { border: none; border-top: 1px solid var(--border); margin: 2.5rem 0; }
  blockquote {
    margin: 1.5rem 0; padding: 1rem 1.3rem; border-left: 3px solid var(--primary);
    background: linear-gradient(90deg, var(--primary-soft), transparent 70%);
    border-radius: 0 var(--radius) var(--radius) 0;
  }
  blockquote p { color: hsl(0 0% 92%); margin: .35rem 0; }
  ul, ol { padding-left: 1.3rem; }
  li { margin: .35rem 0; }
  li::marker { color: var(--primary); }

  /* ---- code ---- */
  code { font-family: var(--mono); font-size: .88em; }
  :not(pre) > code {
    background: var(--card-2); border: 1px solid var(--border); color: hsl(350 60% 82%);
    padding: .12em .42em; border-radius: 6px; white-space: nowrap;
  }
  pre {
    background: #0b0b0d !important; border: 1px solid var(--border); border-radius: var(--radius);
    padding: 1.1rem 1.25rem; overflow-x: auto; margin: 1.3rem 0; position: relative;
    box-shadow: 0 1px 0 hsl(0 0% 100% / .03) inset;
  }
  pre code { font-size: .85rem; line-height: 1.6; background: none !important; }
  pre::before {
    content: ""; position:absolute; top:0; left:0; right:0; height:2px;
    background: linear-gradient(90deg, var(--primary), transparent 60%);
    border-radius: var(--radius) var(--radius) 0 0;
  }

  /* ---- tables ---- */
  .tablewrap { overflow-x: auto; margin: 1.4rem 0; border: 1px solid var(--border); border-radius: var(--radius); }
  table { border-collapse: collapse; width: 100%; font-size: .92rem; }
  th, td { text-align: left; padding: .7rem .95rem; border-bottom: 1px solid var(--border); vertical-align: top; }
  thead th { background: var(--card); font-family: var(--mono); font-size:.74rem; letter-spacing:.06em; text-transform:uppercase; color: var(--muted); font-weight: 600; }
  tbody tr:last-child td { border-bottom: none; }
  tbody tr:hover { background: hsl(0 0% 100% / .02); }

  /* ---- priority badges ---- */
  .badge { display:inline-block; font-family: var(--mono); font-weight:700; font-size:.74rem;
    padding:.16rem .5rem; border-radius:999px; letter-spacing:.04em; }
  .badge.p0 { color: var(--bad);  background: hsl(0 75% 60% / .15);  border:1px solid hsl(0 75% 60% / .35); }
  .badge.p1 { color: var(--warn); background: hsl(38 92% 58% / .14);  border:1px solid hsl(38 92% 58% / .35); }
  .badge.p2 { color: hsl(210 90% 68%); background: hsl(210 90% 68% / .14); border:1px solid hsl(210 90% 68% / .35); }
  .badge.p3 { color: var(--muted); background: hsl(0 0% 100% / .06); border:1px solid var(--border); }

  footer { margin-top: 4rem; padding-top: 1.5rem; border-top: 1px solid var(--border); color: var(--muted); font-size: .82rem; font-family: var(--mono); }
  ::selection { background: var(--primary-soft); }
  /* slim scrollbars */
  ::-webkit-scrollbar { height: 10px; width: 10px; }
  ::-webkit-scrollbar-thumb { background: var(--border); border-radius: 999px; }
  ::-webkit-scrollbar-thumb:hover { background: hsl(0 0% 22%); }
</style>
</head>
<body>
  <div class="shell">
    <header class="hero">
      <span class="eyebrow">aria.fm · research</span>
      <h1 class="title">WebKit · Wayland · Hyprland</h1>
      <p class="lede">Performance findings &amp; concrete optimizations for the aria.fm Wails&nbsp;v3 app — codebase audit fused with verified multi-source research.</p>
    </header>
    <div class="layout">
      <nav class="toc"><p class="toc-head">Contents</p><div id="toc"></div></nav>
      <article id="content"></article>
    </div>
    <footer id="footer"></footer>
  </div>

  <script id="md" type="text/markdown">${md.replace(/<\/script>/gi, "<\\/script>")}</script>
  <script src="https://cdn.jsdelivr.net/npm/marked@12.0.2/marked.min.js"></script>
  <script src="https://cdn.jsdelivr.net/gh/highlightjs/cdn-release@11.9.0/build/highlight.min.js"></script>
  <script>
    const raw = document.getElementById("md").textContent;
    const article = document.getElementById("content");

    if (window.marked) {
      marked.setOptions({ gfm: true, breaks: false });
      article.innerHTML = marked.parse(raw);
    } else {
      const pre = document.createElement("pre"); pre.textContent = raw; article.appendChild(pre);
    }

    // Wrap tables for horizontal scroll on narrow screens.
    article.querySelectorAll("table").forEach((t) => {
      const w = document.createElement("div"); w.className = "tablewrap";
      t.parentNode.insertBefore(w, t); w.appendChild(t);
    });

    // Priority badges: <strong>P0..P3</strong> -> colored pill.
    article.querySelectorAll("strong").forEach((el) => {
      const m = el.textContent.trim().match(/^(P[0-3])$/);
      if (m) { el.classList.add("badge", m[1].toLowerCase()); }
    });

    // Heading anchors + slug ids.
    const slug = (s) => s.toLowerCase().replace(/[^\\w]+/g, "-").replace(/^-+|-+$/g, "");
    const headings = [...article.querySelectorAll("h2, h3")];
    headings.forEach((h) => {
      if (!h.id) h.id = slug(h.textContent);
      const a = document.createElement("a");
      a.href = "#" + h.id; a.className = "anchor"; a.textContent = "#";
      h.appendChild(a);
    });

    // Build TOC.
    const toc = document.getElementById("toc");
    headings.forEach((h) => {
      const a = document.createElement("a");
      a.href = "#" + h.id;
      a.textContent = h.textContent.replace(/#$/, "").trim();
      a.className = h.tagName === "H3" ? "h3" : "h2";
      toc.appendChild(a);
    });

    // Scroll-spy.
    const links = [...toc.querySelectorAll("a")];
    const byId = new Map(links.map((l) => [l.getAttribute("href").slice(1), l]));
    const obs = new IntersectionObserver((entries) => {
      entries.forEach((e) => {
        if (e.isIntersecting) {
          links.forEach((l) => l.classList.remove("active"));
          byId.get(e.target.id)?.classList.add("active");
        }
      });
    }, { rootMargin: "0px 0px -75% 0px", threshold: 0 });
    headings.forEach((h) => obs.observe(h));

    // Syntax highlight.
    if (window.hljs) article.querySelectorAll("pre code").forEach((b) => hljs.highlightElement(b));

    document.getElementById("footer").textContent =
      "Generated from " + ${JSON.stringify(inPath.split("/").pop())} + " · aria.fm · " +
      new Date().toLocaleDateString("en-US", { year: "numeric", month: "long", day: "numeric" });
  </script>
</body>
</html>`;

writeFileSync(outPath, html);
console.log("wrote " + outPath + " (" + (html.length / 1024).toFixed(1) + " KB)");
