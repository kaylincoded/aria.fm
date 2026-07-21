// Programming: the shows rack + booth (aria.fm-f76g, byodj-nok/966).
// On-demand-first per the shows vision: make shows, tune in when the mood
// hits. The weekly schedule stays unbuilt (advanced, end-state).
import { useCallback, useEffect, useRef, useState } from "react";
import * as backend from "../lib/backend";
import { formatError } from "../lib/format";
import type { DJHost, DJShow } from "../types/ui";
import { useToast } from "./Toast";

const HOSTS: { id: string; name: string; init: string }[] = [
  { id: "heart", name: "Heart", init: "H" },
  { id: "bella", name: "Bella", init: "B" },
  { id: "glados", name: "GLaDOS", init: "G" },
];
const HOST_VOICE: Record<string, string> = {
  heart: "af_heart", bella: "af_bella", glados: "glados",
};
const DRIFTS: { key: string; label: string }[] = [
  { key: "depth", label: "Deeper cuts" },
  { key: "tag", label: "Across genres" },
  { key: "era", label: "Other decades" },
  { key: "geo", label: "Around the world" },
  { key: "strange", label: "Stranger picks" },
];
const STOPS = ["Home", "Around the block", "Out there", "Deep space"];

const hostName = (id: string) => HOSTS.find((h) => h.id === id)?.name ?? id;
const castLine = (show: DJShow) => show.cast.map((c) => hostName(c.host)).join(" + ");

export function DJProgramming() {
  const toast = useToast();
  const [shows, setShows] = useState<DJShow[]>([]);
  const [hosts, setHosts] = useState<DJHost[]>([]);
  const [traitsVocab, setTraitsVocab] = useState<string[]>([]);
  const [active, setActive] = useState<string | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  const saveTimer = useRef<number | null>(null);

  const refresh = useCallback(async () => {
    try {
      const data = await backend.DJListShows();
      setShows(data.shows);
      setActive(data.active);
      const hostData = await backend.DJListHosts();
      setHosts(hostData.hosts);
      setTraitsVocab(hostData.traits_vocab);
      setSelected((cur) => cur ?? data.active ?? data.shows[0]?.id ?? null);
    } catch (e) {
      toast.push(formatError(e, "Couldn't load stations"));
    }
  }, [toast]);
  useEffect(() => { refresh(); }, [refresh]);

  const show = shows.find((s) => s.id === selected) ?? null;

  // Optimistic local edit + debounced persist — every keystroke shouldn't
  // spawn a byodj process.
  const patch = (next: Partial<DJShow>) => {
    if (!show) return;
    const updated = { ...show, ...next };
    setShows(shows.map((s) => (s.id === show.id ? updated : s)));
    if (saveTimer.current) window.clearTimeout(saveTimer.current);
    saveTimer.current = window.setTimeout(async () => {
      try {
        await backend.DJSaveShow(JSON.stringify(updated));
      } catch (e) {
        toast.push(formatError(e, "Couldn't save the station"));
        refresh();
      }
    }, 500);
  };

  // Tuning in means music comes out — the radio-set mental model. The
  // station's DJ takes the mic AND aria starts endless radio seeded from
  // one of the station's anchors. Until byodj drives the queue itself
  // (byodj-9jo), Spotify radio is the station's programming engine.
  const tuneIn = async (id: string) => {
    try {
      await backend.DJStartShow(id);
      setActive(id);
      setSelected(id);
    } catch (e) {
      toast.push(formatError(e, "Couldn't tune in"));
      return;
    }
    const station = shows.find((s) => s.id === id);
    const anchors = station?.anchors ?? [];
    if (anchors.length === 0) {
      toast.push("On the air. Give the station a home base and tuning in will start music too.");
      return;
    }
    try {
      const seedName = anchors[Math.floor(Math.random() * anchors.length)];
      const results = await backend.Search(seedName, ["artist"], 1, 0);
      const uri = results.artists?.items?.[0]?.uri;
      if (uri) {
        await backend.StartRadio(uri);
      } else {
        toast.push(`On the air — couldn't find "${seedName}" to seed music from.`);
      }
    } catch (e) {
      toast.push(formatError(e, "On the air, but the music didn't start"));
    }
  };
  const offAir = async () => {
    try {
      await backend.DJStopShow();
      setActive(null);
    } catch (e) {
      toast.push(formatError(e, "Couldn't go off air"));
    }
  };

  const newShow = async () => {
    const id = `show-${Date.now().toString(36)}`;
    const fresh: DJShow = {
      id, name: "Untitled Station",
      cast: [{ host: "heart", share: 100 }],
      anchors: [], radius: 40,
      drift: { depth: 30, tag: 30, era: 30, geo: 30, strange: 30 },
      cadence: 4, lore: [],
    };
    try {
      await backend.DJSaveShow(JSON.stringify(fresh));
      setShows([...shows, fresh]);
      setSelected(id);
    } catch (e) {
      toast.push(formatError(e, "Couldn't create the station"));
    }
  };

  const deleteShow = async () => {
    if (!show) return;
    try {
      await backend.DJDeleteShow(show.id);
      setShows(shows.filter((s) => s.id !== show.id));
      if (active === show.id) setActive(null);
      setSelected(null);
    } catch (e) {
      toast.push(formatError(e, "Couldn't delete the station"));
    }
  };

  return (
    <div className="flex items-start gap-6">
      {/* rack */}
      <div className="flex min-w-0 flex-1 flex-col gap-2">
        <span className="text-[10px] uppercase tracking-widest text-muted-foreground/50 font-mono">
          your stations
        </span>
        <div className="grid grid-cols-[repeat(auto-fill,minmax(185px,1fr))] gap-3">
          {shows.map((s) => (
            <div
              key={s.id}
              role="button"
              tabIndex={0}
              onClick={() => setSelected(s.id)}
              onKeyDown={(e) => e.key === "Enter" && setSelected(s.id)}
              className={`rounded-lg border p-4 flex flex-col gap-1.5 cursor-pointer ${
                active === s.id
                  ? "border-primary bg-primary/10"
                  : s.id === selected
                    ? "border-foreground/30 bg-secondary/40"
                    : "border-border bg-secondary/20"
              }`}
            >
              <span className="text-sm font-medium leading-tight">{s.name}</span>
              <span className="text-[11px] text-muted-foreground">with {castLine(s)}</span>
              {active === s.id ? (
                <button
                  onClick={(e) => { e.stopPropagation(); offAir(); }}
                  className="mt-1 w-fit rounded-full border border-primary px-2.5 py-0.5 text-[11px] text-primary"
                >
                  ■ off air
                </button>
              ) : (
                <button
                  onClick={(e) => { e.stopPropagation(); tuneIn(s.id); }}
                  className="mt-1 w-fit rounded-full border border-border px-2.5 py-0.5 text-[11px] text-muted-foreground hover:text-foreground"
                >
                  ▶ tune in
                </button>
              )}
            </div>
          ))}
          <button
            onClick={() => newShow()}
            className="min-h-[104px] rounded-lg border border-dashed border-border text-[13px] text-muted-foreground hover:text-foreground"
          >
            + new station
          </button>
        </div>
      </div>

      {show && (
        <aside className="w-[352px] flex-shrink-0">
          <ShowBooth
            show={show}
            patch={patch}
            onDelete={deleteShow}
            onAir={active === show.id}
            hosts={hosts}
            traitsVocab={traitsVocab}
            onHostsChanged={setHosts}
          />
        </aside>
      )}
    </div>
  );
}

function ShowBooth({
  show, patch, onDelete, onAir, hosts, traitsVocab, onHostsChanged,
}: {
  show: DJShow;
  patch: (next: Partial<DJShow>) => void;
  onDelete: () => void;
  onAir: boolean;
  hosts: DJHost[];
  traitsVocab: string[];
  onHostsChanged: (hosts: DJHost[]) => void;
}) {
  const cycleTrait = async (hostId: string, trait: string) => {
    const host = hosts.find((h) => h.id === hostId);
    if (!host) return;
    // off -> plus -> minus -> off
    let plus = host.plus.filter((t) => t !== trait);
    let minus = host.minus.filter((t) => t !== trait);
    if (!host.plus.includes(trait) && !host.minus.includes(trait)) {
      plus = [...plus, trait];
    } else if (host.plus.includes(trait)) {
      minus = [...minus, trait];
    }
    const next = { ...host, plus, minus };
    onHostsChanged(hosts.map((h) => (h.id === hostId ? next : h)));
    try {
      await backend.DJSetHostTraits(
        JSON.stringify({ id: hostId, plus, minus }),
      );
    } catch (e) {
      toast.push(formatError(e, "Couldn't save personality"));
    }
  };
  const toast = useToast();
  const [anchorDraft, setAnchorDraft] = useState("");
  const [loreDraft, setLoreDraft] = useState("");
  const [previewing, setPreviewing] = useState<string | null>(null);
  const barRef = useRef<HTMLDivElement | null>(null);

  const preview = async (hostId: string) => {
    if (previewing) return;
    setPreviewing(hostId);
    try {
      await backend.DJPreviewVoice(HOST_VOICE[hostId]);
    } catch (e) {
      toast.push(formatError(e, "Couldn't play preview"));
    } finally {
      setPreviewing(null);
    }
  };

  const toggleHost = (hostId: string) => {
    const member = show.cast.find((c) => c.host === hostId);
    if (member) {
      if (show.cast.length === 1) return;
      const rest = show.cast.filter((c) => c.host !== hostId);
      const total = rest.reduce((s, c) => s + c.share, 0);
      patch({
        cast: rest.map((c, i) => ({
          ...c,
          share: Math.round((c.share / total) * 100) +
            (i === 0 ? 100 - rest.reduce((s, x) => s + Math.round((x.share / total) * 100), 0) : 0),
        })),
      });
    } else {
      const newShare = Math.floor(100 / (show.cast.length + 1));
      const scaled = show.cast.map((c) => ({
        ...c, share: Math.round((c.share * (100 - newShare)) / 100),
      }));
      const cast = [...scaled, { host: hostId, share: newShare }];
      const drift = 100 - cast.reduce((s, c) => s + c.share, 0);
      cast[0].share += drift;
      patch({ cast });
    }
  };

  const dragGrip = (index: number, downEvent: React.PointerEvent) => {
    downEvent.preventDefault();
    const bar = barRef.current;
    if (!bar) return;
    const rect = bar.getBoundingClientRect();
    const pairTotal = show.cast[index].share + show.cast[index + 1].share;
    const before = show.cast.slice(0, index).reduce((s, c) => s + c.share, 0);
    const move = (ev: PointerEvent) => {
      const pct = ((ev.clientX - rect.left) / rect.width) * 100;
      const left = Math.max(10, Math.min(pairTotal - 10, Math.round(pct - before)));
      const cast = show.cast.map((c, i) =>
        i === index ? { ...c, share: left }
        : i === index + 1 ? { ...c, share: pairTotal - left }
        : c);
      patch({ cast });
    };
    const up = () => {
      document.removeEventListener("pointermove", move);
      document.removeEventListener("pointerup", up);
    };
    document.addEventListener("pointermove", move);
    document.addEventListener("pointerup", up);
  };

  const dragFader = (key: string, downEvent: React.PointerEvent) => {
    downEvent.preventDefault();
    const rail = downEvent.currentTarget as HTMLElement;
    const rect = rail.getBoundingClientRect();
    const set = (clientY: number) => {
      const v = Math.max(0, Math.min(100, Math.round(100 * (1 - (clientY - rect.top) / rect.height))));
      patch({ drift: { ...show.drift, [key]: v } });
    };
    set(downEvent.clientY);
    const move = (ev: PointerEvent) => set(ev.clientY);
    const up = () => {
      document.removeEventListener("pointermove", move);
      document.removeEventListener("pointerup", up);
    };
    document.addEventListener("pointermove", move);
    document.addEventListener("pointerup", up);
  };

  const label = (text: string, why?: string) => (
    <div className="flex items-baseline justify-between">
      <span className="text-[10px] uppercase tracking-widest text-muted-foreground/50 font-mono">{text}</span>
      {why ? <span className="text-[11px] text-muted-foreground/60">{why}</span> : null}
    </div>
  );

  return (
    <div className="flex flex-col gap-4 rounded-lg border border-border bg-secondary/20 p-4">
      <div className="flex items-center gap-2">
        <input
          value={show.name}
          onChange={(e) => patch({ name: e.target.value })}
          aria-label="Show name"
          className="w-full bg-transparent text-base font-medium outline-none"
        />
        {onAir ? (
          <span className="flex items-center gap-1.5 text-[10px] uppercase tracking-widest text-primary font-mono whitespace-nowrap">
            <span className="h-1.5 w-1.5 rounded-full bg-primary" /> on air
          </span>
        ) : null}
      </div>

      {/* cast */}
      <div className="flex flex-col gap-2">
        {label("cast", "tap hosts on or off the station")}
        <div className="flex gap-2">
          {HOSTS.map((h) => {
            const member = show.cast.find((c) => c.host === h.id);
            return (
              <button
                key={h.id}
                onClick={() => toggleHost(h.id)}
                className={`flex flex-1 flex-col items-center gap-1 rounded-lg border p-2 ${
                  member ? "border-primary bg-primary/5" : "border-border bg-secondary/30"
                }`}
              >
                <span className="grid h-7 w-7 place-items-center rounded-full bg-accent text-xs font-medium">
                  {h.init}
                </span>
                <span className="text-xs font-medium">{h.name}</span>
                <span
                  role="button"
                  tabIndex={0}
                  onClick={(e) => { e.stopPropagation(); preview(h.id); }}
                  onKeyDown={(e) => { if (e.key === "Enter") { e.stopPropagation(); preview(h.id); } }}
                  className={`text-[9px] uppercase tracking-widest font-mono ${
                    previewing === h.id ? "text-primary" : "text-muted-foreground/60 hover:text-foreground"
                  }`}
                >
                  {previewing === h.id ? "playing" : "listen"}
                </span>
              </button>
            );
          })}
        </div>
        {show.cast.length > 1 ? (
          <div className="flex flex-col gap-1.5">
            <div ref={barRef} className="relative flex h-7 overflow-hidden rounded-md border border-border">
              {show.cast.map((c, i) => (
                <div
                  key={c.host}
                  style={{ flexBasis: `${c.share}%` }}
                  className={`flex min-w-0 items-center justify-center gap-1.5 overflow-hidden whitespace-nowrap text-[11px] ${
                    i % 2 ? "bg-accent" : "bg-secondary"
                  }`}
                >
                  {c.share >= 26 ? (
                    <><b className="font-medium">{hostName(c.host)}</b>
                      <span className="text-muted-foreground">{c.share}%</span></>
                  ) : c.share >= 13 ? (
                    <><b className="font-medium">{hostName(c.host)[0]}</b>
                      <span className="text-muted-foreground">{c.share}%</span></>
                  ) : null}
                </div>
              ))}
              {show.cast.slice(0, -1).map((c, i) => {
                const left = show.cast.slice(0, i + 1).reduce((s, x) => s + x.share, 0);
                return (
                  <div
                    key={`grip-${c.host}`}
                    onPointerDown={(e) => dragGrip(i, e)}
                    style={{ left: `${left}%` }}
                    className="absolute top-0 bottom-0 w-3 -translate-x-1/2 cursor-ew-resize touch-none"
                    role="slider"
                    aria-label={`Air time split after ${hostName(c.host)}`}
                    aria-valuenow={c.share}
                  >
                    <span className="absolute left-1/2 top-1/2 h-4 w-[3px] -translate-x-1/2 -translate-y-1/2 rounded bg-muted-foreground/50" />
                  </div>
                );
              })}
            </div>
            <span className="font-mono text-[10px] tabular-nums tracking-wider text-muted-foreground">
              {show.cast.map((c) => `${hostName(c.host)} ${c.share}%`).join("  ·  ")}
            </span>
          </div>
        ) : null}
      </div>

      {/* personality — traits pick which authored lines a host says */}
      {show.cast.length > 0 && traitsVocab.length > 0 ? (
        <div className="flex flex-col gap-2">
          {label("personality", "tap: like it, again: ban it")}
          {show.cast.map((c) => {
            const host = hosts.find((h) => h.id === c.host);
            if (!host) return null;
            return (
              <div key={c.host} className="flex items-center gap-2">
                <span className="w-14 flex-shrink-0 text-[11px] text-muted-foreground">
                  {host.name}
                </span>
                <div className="flex flex-wrap gap-1.5">
                  {traitsVocab.map((trait) => {
                    const isPlus = host.plus.includes(trait);
                    const isMinus = host.minus.includes(trait);
                    return (
                      <button
                        key={trait}
                        onClick={() => cycleTrait(c.host, trait)}
                        aria-label={`${host.name}: ${trait} ${isPlus ? "liked" : isMinus ? "banned" : "off"}`}
                        className={`rounded-full border px-2 py-0.5 text-[11px] ${
                          isPlus
                            ? "border-primary text-primary"
                            : isMinus
                              ? "border-border text-muted-foreground/50 line-through"
                              : "border-border text-muted-foreground hover:text-foreground"
                        }`}
                      >
                        {isPlus ? `+ ${trait}` : isMinus ? `− ${trait}` : trait}
                      </button>
                    );
                  })}
                </div>
              </div>
            );
          })}
        </div>
      ) : null}

      {/* home base */}
      <div className="flex flex-col gap-2">
        {label("home base", "what the station always comes back to")}
        <div className="flex flex-wrap items-center gap-1.5">
          {show.anchors.map((a, i) => (
            <span key={a} className="flex items-center gap-1 rounded-full border border-border bg-secondary/40 py-0.5 pl-2.5 pr-1 text-xs">
              {a}
              <button
                aria-label={`Remove ${a}`}
                onClick={() => patch({ anchors: show.anchors.filter((_, j) => j !== i) })}
                className="px-1 text-muted-foreground/60 hover:text-foreground"
              >
                ×
              </button>
            </span>
          ))}
          <input
            value={anchorDraft}
            onChange={(e) => setAnchorDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && anchorDraft.trim()) {
                patch({ anchors: [...show.anchors, anchorDraft.trim()] });
                setAnchorDraft("");
              }
            }}
            placeholder="add an artist…"
            className="w-28 rounded-full border border-dashed border-border bg-transparent px-2.5 py-0.5 text-xs outline-none placeholder:text-muted-foreground/50"
          />
        </div>
      </div>

      {/* how far out */}
      <div className="flex flex-col gap-1">
        {label("how far out")}
        <input
          type="range" min={0} max={100} value={show.radius}
          onChange={(e) => patch({ radius: +e.target.value })}
          aria-label="How far out the station wanders"
          className="accent-primary"
        />
        <div className="flex justify-between">
          {STOPS.map((s, i) => (
            <span
              key={s}
              className={`text-[10.5px] ${
                Math.min(3, Math.floor((show.radius / 101) * 4)) === i
                  ? "text-foreground" : "text-muted-foreground/50"
              }`}
            >
              {s}
            </span>
          ))}
        </div>
      </div>

      {/* which way out */}
      <div className="flex flex-col gap-2">
        {label("which way out", "slide the faders")}
        <div className="grid grid-cols-5 gap-2 rounded-lg border border-border bg-secondary/30 p-3">
          {DRIFTS.map((d) => (
            <div key={d.key} className="flex flex-col items-center gap-1.5">
              <div
                onPointerDown={(e) => dragFader(d.key, e)}
                role="slider"
                aria-label={d.label}
                aria-valuenow={show.drift[d.key] ?? 30}
                tabIndex={0}
                onKeyDown={(e) => {
                  const step = e.key === "ArrowUp" ? 5 : e.key === "ArrowDown" ? -5 : 0;
                  if (!step) return;
                  e.preventDefault();
                  const v = Math.max(0, Math.min(100, (show.drift[d.key] ?? 30) + step));
                  patch({ drift: { ...show.drift, [d.key]: v } });
                }}
                className="relative h-20 w-6 cursor-ns-resize touch-none rounded-md border border-border bg-background/60"
              >
                <div
                  className="absolute inset-x-0 bottom-0 rounded-b-md bg-primary/15"
                  style={{ height: `${show.drift[d.key] ?? 30}%` }}
                />
                <div
                  className="absolute -inset-x-1 h-2.5 -translate-y-1/2 rounded border border-border bg-accent"
                  style={{ top: `${100 - (show.drift[d.key] ?? 30)}%` }}
                />
              </div>
              <span className="min-h-[26px] text-center text-[10px] leading-tight text-muted-foreground">
                {d.label}
              </span>
            </div>
          ))}
        </div>
      </div>

      {/* mic breaks */}
      <div className="flex items-center justify-between gap-4">
        {label("mic breaks", "songs between breaks")}
        <div className="flex rounded-lg border border-border bg-background/60 p-0.5" role="radiogroup" aria-label="Mic break cadence">
          {[3, 4, 5, 6].map((n) => (
            <button
              key={n}
              role="radio"
              aria-checked={show.cadence === n}
              onClick={() => patch({ cadence: n })}
              className={`rounded-md px-2.5 py-1 text-xs ${
                show.cadence === n ? "bg-secondary text-foreground" : "text-muted-foreground hover:text-foreground"
              }`}
            >
              {n}
            </button>
          ))}
        </div>
      </div>

      {/* station notebook */}
      <div className="flex flex-col gap-2">
        {label("station notebook", "lore the hosts may mention, verbatim")}
        {show.lore.map((line, i) => (
          <div key={i} className="flex items-start gap-2 border-l-2 border-border pl-3">
            <span className="flex-1 text-[13px] italic text-muted-foreground">“{line}”</span>
            <button
              aria-label="Remove lore line"
              onClick={() => patch({ lore: show.lore.filter((_, j) => j !== i) })}
              className="text-muted-foreground/50 hover:text-foreground"
            >
              ×
            </button>
          </div>
        ))}
        <input
          value={loreDraft}
          onChange={(e) => setLoreDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && loreDraft.trim()) {
              patch({ lore: [...show.lore, loreDraft.trim()] });
              setLoreDraft("");
            }
          }}
          placeholder="write a line of your station's world…"
          className="rounded-md border border-dashed border-border bg-background/40 px-3 py-1.5 text-[13px] italic outline-none placeholder:text-muted-foreground/50"
        />
      </div>

      <button
        onClick={() => onDelete()}
        className="w-fit text-[11px] text-muted-foreground/50 hover:text-destructive"
      >
        delete this station
      </button>
    </div>
  );
}
