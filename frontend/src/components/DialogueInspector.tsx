import type { ReactNode } from "react";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Activity,
  ChevronDown,
  ChevronRight,
  Cpu,
  MicVocal,
  Play,
  RefreshCw,
  Siren,
  SlidersHorizontal,
  Zap,
} from "lucide-react";
import * as backend from "../lib/backend";
import { Events } from "../lib/events";
import type {
  ConflictResolution,
  DialogueEvent,
  DialogueTrace,
  DialogueTuning,
  HostEvaluation,
  LineResult,
  RuleMatch,
  TraceSummary,
} from "../types/ui";

interface Props {
  visible: boolean;
}

const HOST_COLORS: Record<string, string> = {
  chaz: "text-orange-400 border-orange-500/40 bg-orange-500/10",
  kaylin: "text-sky-400 border-sky-500/40 bg-sky-500/10",
  bella: "text-emerald-400 border-emerald-500/40 bg-emerald-500/10",
};

const HOST_BADGE: Record<string, string> = {
  chaz: "bg-orange-500/20 text-orange-300",
  kaylin: "bg-sky-500/20 text-sky-300",
  bella: "bg-emerald-500/20 text-emerald-300",
};

const TONE_COLORS: Record<string, string> = {
  hype: "text-pink-400",
  sarcastic: "text-yellow-400",
  casual: "text-blue-400",
  calm: "text-teal-400",
  informative: "text-violet-400",
  diplomatic: "text-green-400",
  silent: "text-muted-foreground/50",
  neutral: "text-muted-foreground",
};

export function DialogueInspector({ visible }: Props) {
  const [traces, setTraces] = useState<TraceSummary[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [selectedTrace, setSelectedTrace] = useState<DialogueTrace | null>(
    null,
  );
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [live, setLive] = useState(false);
  const [tuningOpen, setTuningOpen] = useState(false);
  const ref = useRef<string | null>(null);

  const fetchTraces = useCallback(async () => {
    try {
      const list = await backend.GetDialogueTraces();
      // Store order is oldest-first; live events prepend, so the
      // timeline is newest-on-top throughout.
      setTraces([...list].reverse());
      setError(null);
    } catch {
      setError(null);
      setTraces(generateDemoSummaries());
    } finally {
      setLoading(false);
    }
  }, []);

  const fetchDetail = useCallback(async (id: string) => {
    try {
      const detail = await backend.GetDialogueTrace(id);
      setSelectedTrace(detail);
    } catch {
      const demo = generateDemoTrace(id);
      setSelectedTrace(demo);
    }
  }, []);

  useEffect(() => {
    if (visible) {
      fetchTraces();
      const unsub = Events.On("dialogue:trace", (ev) => {
        const data = ev.data as TraceSummary;
        setTraces((prev: TraceSummary[]) => [data, ...prev].slice(0, 500));
        setLive(true);
      });
      return () => {
        unsub();
        setSelectedTrace(null);
        setSelectedId(null);
      };
    }
  }, [visible, fetchTraces]);

  useEffect(() => {
    if (!visible) return;
    const timer = setInterval(fetchTraces, 5000);
    return () => clearInterval(timer);
  }, [visible, fetchTraces]);

  const handleSelect = (id: string) => {
    if (ref.current === id) return;
    ref.current = id;
    setSelectedId(id);
    fetchDetail(id);
  };

  return (
    <div className="h-full flex flex-col">
      <div className="px-8 pt-6 pb-3 flex items-center justify-between border-b border-border/50">
        <div className="flex items-center gap-3">
          <Activity size={20} className="text-primary" />
          <div>
            <h1 className="text-xl font-light tracking-tight">
              Execution Inspector
            </h1>
            <p className="text-[10px] uppercase tracking-widest text-muted-foreground/60 mt-0.5">
              Dialogue Engine Trace Viewer
            </p>
          </div>
        </div>
        <div className="flex items-center gap-3">
          {live && (
            <span className="flex items-center gap-1.5 text-[11px] text-emerald-400">
              <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 animate-pulse" />
              live
            </span>
          )}
          <button
            onClick={() => setTuningOpen((o) => !o)}
            className={`p-1.5 transition ${
              tuningOpen
                ? "text-primary"
                : "text-muted-foreground/60 hover:text-foreground"
            }`}
            title="Tuning"
          >
            <SlidersHorizontal size={14} />
          </button>
          <button
            onClick={fetchTraces}
            disabled={loading}
            className="p-1.5 text-muted-foreground/60 hover:text-foreground transition disabled:opacity-40"
            title="Refresh"
          >
            <RefreshCw size={14} className={loading ? "animate-spin" : ""} />
          </button>
        </div>
      </div>

      {tuningOpen && (
        <TuningPanel
          onReplay={(list) => {
            setTraces(list);
            setSelectedTrace(null);
            setSelectedId(null);
            ref.current = null;
          }}
        />
      )}

      {loading ? (
        <div className="flex-1 flex items-center justify-center text-sm text-muted-foreground/60">
          Loading traces…
        </div>
      ) : error ? (
        <div className="flex-1 flex items-center justify-center text-sm text-red-400/80 px-8">
          {error}
        </div>
      ) : traces.length === 0 ? (
        <div className="flex-1 flex items-center justify-center text-sm text-muted-foreground/60 px-8">
          No dialogue traces yet. Play some music to see the engine at work.
        </div>
      ) : (
        <div className="flex-1 flex min-h-0">
          <Timeline
            traces={traces}
            selectedId={selectedId}
            onSelect={handleSelect}
          />
          <DetailPanel trace={selectedTrace} />
        </div>
      )}
    </div>
  );
}

const TUNING_WEIGHTS: { key: keyof DialogueTuning; label: string }[] = [
  { key: "energy_weight", label: "energy" },
  { key: "chaos_weight", label: "chaos" },
  { key: "ego_weight", label: "ego" },
  { key: "bitter_weight", label: "bitter" },
  { key: "calm_weight", label: "calm" },
];

const DEFAULT_TUNING: DialogueTuning = {
  energy_weight: 1,
  chaos_weight: 1,
  ego_weight: 1,
  bitter_weight: 1,
  calm_weight: 1,
};

// Rule-weight sliders for the engine. Slider drags update locally;
// the value commits (engine + settings.json) on release, and "replay"
// re-runs the canonical demo events so the effect of a change is
// directly comparable — the engine is deterministic, so identical
// tuning always reproduces identical traces.
function TuningPanel({
  onReplay,
}: {
  onReplay: (traces: TraceSummary[]) => void;
}) {
  const [tuning, setTuning] = useState<DialogueTuning | null>(null);
  const [replaying, setReplaying] = useState(false);

  useEffect(() => {
    backend
      .GetDialogueTuning()
      .then(setTuning)
      .catch(() => setTuning(DEFAULT_TUNING));
  }, []);

  const commit = useCallback(async (next: DialogueTuning) => {
    try {
      setTuning(await backend.SetDialogueTuning(next));
    } catch {
      // keep local state; next commit retries
    }
  }, []);

  const replay = useCallback(async () => {
    setReplaying(true);
    try {
      const list = await backend.RunDialogueDemo();
      onReplay([...list].reverse());
    } catch {
      // backend unavailable; nothing to replay
    } finally {
      setReplaying(false);
    }
  }, [onReplay]);

  if (!tuning) return null;

  return (
    <div className="px-8 py-3 border-b border-border/50 flex items-end gap-6">
      <div className="grid grid-cols-5 gap-4 flex-1">
        {TUNING_WEIGHTS.map(({ key, label }) => (
          <label key={key} className="flex flex-col gap-1">
            <span className="flex items-baseline justify-between text-[10px] font-mono uppercase tracking-wider text-muted-foreground/60">
              {label}
              <span className="text-foreground/80">
                ×{tuning[key].toFixed(2)}
              </span>
            </span>
            <input
              type="range"
              min={0}
              max={2}
              step={0.05}
              value={tuning[key]}
              onChange={(e) =>
                setTuning({ ...tuning, [key]: Number(e.target.value) })
              }
              onPointerUp={() => commit(tuning)}
              onKeyUp={() => commit(tuning)}
              className="accent-primary h-1.5"
            />
          </label>
        ))}
      </div>
      <div className="flex items-center gap-2">
        <button
          onClick={() => commit(DEFAULT_TUNING)}
          className="text-[11px] font-mono text-muted-foreground/60 hover:text-foreground transition px-2 py-1"
        >
          reset
        </button>
        <button
          onClick={replay}
          disabled={replaying}
          className="flex items-center gap-1.5 text-[11px] font-mono text-primary border border-primary/40 rounded px-2.5 py-1 hover:bg-primary/10 transition disabled:opacity-40"
        >
          <Play size={11} />
          replay demo
        </button>
      </div>
    </div>
  );
}

function Timeline({
  traces,
  selectedId,
  onSelect,
}: {
  traces: TraceSummary[];
  selectedId: string | null;
  onSelect: (id: string) => void;
}) {
  return (
    <div className="w-72 flex-shrink-0 border-r border-border/40 overflow-y-auto">
      <div className="px-3 py-2 text-[10px] uppercase tracking-widest text-muted-foreground/50 font-mono border-b border-border/20">
        Event Log ({traces.length})
      </div>
      <div className="flex flex-col">
        {traces.map((t) => (
          <TraceItem
            key={t.id}
            summary={t}
            selected={t.id === selectedId}
            onClick={() => onSelect(t.id)}
          />
        ))}
      </div>
    </div>
  );
}

function TraceItem({
  summary,
  selected,
  onClick,
}: {
  summary: TraceSummary;
  selected: boolean;
  onClick: () => void;
}) {
  const time = new Date(summary.timestamp);
  const hosts = summary.host_count > 0
    ? `${summary.host_count} host${summary.host_count > 1 ? "s" : ""}`
    : "";
  return (
    <button
      onClick={onClick}
      className={`text-left px-3 py-2.5 border-b border-border/10 transition ${
        selected
          ? "bg-secondary/80 border-l-2 border-l-primary"
          : "hover:bg-secondary/40 border-l-2 border-l-transparent"
      }`}
    >
      <div className="flex items-center gap-2 mb-1">
        <EventBadge type={summary.event_type} />
        <span className="text-[10px] font-mono text-muted-foreground/50 ml-auto">
          {time.toLocaleTimeString([], { minute: "2-digit", second: "2-digit" })}
        </span>
      </div>
      {summary.winner && (
        <span
          className={`inline-block text-[10px] font-mono px-1 py-0.5 rounded-${
            HOST_BADGE[summary.winner] ?? "bg-secondary/50 text-muted-foreground/70"
          }`}
        >
          {summary.winner}
        </span>
      )}
      {hosts && (
        <span className="text-[10px] text-muted-foreground/50 ml-2">
          {hosts}
        </span>
      )}
      {summary.line_preview && (
        <p className="text-[11px] text-muted-foreground/80 mt-1 truncate">
          {summary.line_preview}
        </p>
      )}
      <span className="text-[9px] text-muted-foreground/40 font-mono mt-1 block">
        {summary.duration_ms}ms
      </span>
    </button>
  );
}

function EventBadge({ type }: { type: string }) {
  const colors: Record<string, string> = {
    song_end: "bg-indigo-500/20 text-indigo-300",
    song_start: "bg-teal-500/20 text-teal-300",
    mic_break: "bg-amber-500/20 text-amber-300",
    listener_trigger: "bg-rose-500/20 text-rose-300",
  };
  return (
    <span
      className={`text-[9px] font-mono uppercase tracking-wider px-1.5 py-0.5 rounded ${
        colors[type] ?? "bg-secondary/60 text-muted-foreground/70"
      }`}
    >
      {type}
    </span>
  );
}

function DetailPanel({ trace }: { trace: DialogueTrace | null }) {
  if (!trace) {
    return (
      <div className="flex-1 flex items-center justify-center text-sm text-muted-foreground/40">
        Select a trace to inspect
      </div>
    );
  }
  return (
    <div className="flex-1 overflow-y-auto">
      <div className="max-w-3xl mx-auto px-6 py-5 flex flex-col gap-5">
        <EventSection event={trace.event} durationMs={trace.duration_ms} />
        <HostEvaluationsSection
          evaluations={trace.host_evaluations}
          winner={trace.conflict_resolution?.winner}
        />
        {trace.conflict_resolution && (
          <ConflictSection resolution={trace.conflict_resolution} />
        )}
        {trace.line && <OutputSection line={trace.line} />}
      </div>
    </div>
  );
}

function EventSection({
  event,
  durationMs,
}: {
  event: DialogueEvent;
  durationMs: number;
}) {
  return (
    <Section icon={<Zap size={14} />} title="Event" color="text-indigo-400">
      <div className="grid grid-cols-2 gap-x-6 gap-y-2 text-sm">
        <KV label="Type" value={event.type} />
        <KV label="Duration" value={`${durationMs}ms`} />
        {event.song && (
          <>
            <KV label="Song Energy" value={event.song.energy.toFixed(2)} />
            <KV label="Song Genre" value={event.song.genre} />
          </>
        )}
        <KV
          label="Timestamp"
          value={new Date(event.timestamp).toLocaleTimeString()}
        />
      </div>
    </Section>
  );
}

function HostEvaluationsSection({
  evaluations,
  winner,
}: {
  evaluations: HostEvaluation[];
  winner?: string;
}) {
  return (
    <Section
      icon={<MicVocal size={14} />}
      title="Host Evaluations"
      color="text-amber-400"
    >
      <div className="flex flex-col gap-3">
        {evaluations.map((ev) => (
          <HostCard
            key={ev.host_id}
            evaluation={ev}
            isWinner={ev.host_id === winner}
          />
        ))}
      </div>
    </Section>
  );
}

function HostCard({
  evaluation,
  isWinner,
}: {
  evaluation: HostEvaluation;
  isWinner: boolean;
}) {
  const colorClass = HOST_COLORS[evaluation.host_id] ?? "text-muted-foreground";
  const matchedRules = evaluation.matched_rules.filter((r) => r.matched);
  return (
    <div
      className={`rounded-lg border p-3 ${
        isWinner
          ? "border-primary/40 bg-primary/5"
          : "border-border/50 bg-input/20"
      }`}
    >
      <div className="flex items-center gap-2 mb-2">
        <span
          className={`text-xs font-mono font-semibold px-1.5 py-0.5 rounded ${
            HOST_BADGE[evaluation.host_id] ?? "bg-secondary/50 text-muted-foreground"
          }`}
        >
          {evaluation.host_id}
        </span>
        {isWinner && (
          <span className="text-[10px] text-primary font-mono">WINNER</span>
        )}
        <span className="text-xs font-mono text-muted-foreground/60 ml-auto">
          priority:{" "}
          <span className={`font-semibold ${colorClass}`}>
            {evaluation.priority.toFixed(2)}
          </span>
        </span>
      </div>
      {matchedRules.length > 0 && (
        <div className="flex flex-col gap-1 mb-2">
          {matchedRules.map((r) => (
            <RuleMatchRow key={r.rule_name} rule={r} />
          ))}
        </div>
      )}
      {evaluation.line_text && (
        <div className="mt-2 text-sm text-foreground/90 italic border-l-2 border-border/40 pl-3">
          “{evaluation.line_text}”
        </div>
      )}
      <div className="flex items-center gap-2 mt-2 text-[10px] text-muted-foreground/50 font-mono">
        {evaluation.tone && (
          <span className={TONE_COLORS[evaluation.tone] ?? ""}>
            tone: {evaluation.tone}
          </span>
        )}
        {evaluation.interrupt && (
          <span className="flex items-center gap-1 text-rose-400/70">
            <Siren size={10} /> interrupt
          </span>
        )}
        <span className="ml-auto">rule: {evaluation.selected_rule}</span>
      </div>
    </div>
  );
}

function RuleMatchRow({ rule }: { rule: RuleMatch }) {
  return (
    <div
      className={`flex items-center gap-2 text-[11px] font-mono px-2 py-1 rounded ${
        rule.matched
          ? "bg-emerald-500/10 text-emerald-300/80"
          : "bg-muted/30 text-muted-foreground/50 line-through"
      }`}
    >
      <Cpu size={10} className="flex-shrink-0" />
      <span>{rule.rule_name}</span>
      <span className="ml-auto text-[10px] opacity-60">
        {rule.priority.toFixed(2)}
      </span>
      {rule.reason && (
        <span className="text-[9px] opacity-50 truncate max-w-[200px]">
          {rule.reason}
        </span>
      )}
    </div>
  );
}

function ConflictSection({
  resolution,
}: {
  resolution: ConflictResolution;
}) {
  const sorted = [...resolution.candidates].sort(
    (a, b) => b.priority - a.priority,
  );
  return (
    <Section
      icon={<Siren size={14} />}
      title="Conflict Resolution"
      color="text-rose-400"
    >
      <div className="flex flex-col gap-2">
        <div className="flex items-center gap-2 mb-1">
          <span className="text-xs text-muted-foreground/70">Winner:</span>
          <span
            className={`text-sm font-mono font-semibold px-1.5 py-0.5 rounded ${
              HOST_BADGE[resolution.winner] ?? "bg-secondary/50 text-foreground"
            }`}
          >
            {resolution.winner}
          </span>
          {resolution.tie_break && (
            <span className="text-[10px] text-muted-foreground/50 font-mono ml-auto">
              tie-break: {resolution.tie_break}
            </span>
          )}
        </div>
        <div className="flex flex-col gap-1">
          {sorted.map((c) => (
            <div
              key={c.host_id}
              className={`flex items-center gap-2 text-xs font-mono px-2 py-1 rounded ${
                c.host_id === resolution.winner
                  ? "bg-primary/10"
                  : "text-muted-foreground/60"
              }`}
            >
              <span
                className={`w-1.5 h-1.5 rounded-full ${
                  c.host_id === resolution.winner
                    ? "bg-primary"
                    : "bg-muted-foreground/30"
                }`}
              />
              <span>{c.host_id}</span>
              <span className="ml-auto">{c.priority.toFixed(2)}</span>
            </div>
          ))}
        </div>
      </div>
    </Section>
  );
}

function OutputSection({ line }: { line: LineResult }) {
  return (
    <Section
      icon={<MicVocal size={14} />}
      title="Output"
      color="text-emerald-400"
    >
      <div className="flex flex-col gap-2">
        <div className="text-sm text-foreground/90 bg-muted/30 rounded-lg px-3 py-2 border border-border/30">
          “{line.text}”
        </div>
        <div className="grid grid-cols-3 gap-4 text-xs font-mono text-muted-foreground/60">
          <KV label="Tone" value={line.tone} />
          <KV
            label="Interrupt"
            value={line.interrupt ? "yes" : "no"}
          />
          <KV label="Priority" value={line.priority.toFixed(2)} />
          {line.delay_ms !== undefined && (
            <KV label="Delay" value={`${line.delay_ms}ms`} />
          )}
        </div>
      </div>
    </Section>
  );
}

function Section({
  icon,
  title,
  color,
  children,
}: {
  icon: ReactNode;
  title: string;
  color: string;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(true);
  return (
    <div className="rounded-lg border border-border/40 bg-card/40">
      <button
        onClick={() => setOpen(!open)}
        className={`flex items-center gap-2 w-full px-3 py-2 text-xs font-semibold uppercase tracking-wider ${color} border-b border-border/20`}
      >
        {open ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
        {icon}
        {title}
      </button>
      {open && <div className="p-3">{children}</div>}
    </div>
  );
}

function KV({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <span className="block text-[10px] uppercase tracking-wider text-muted-foreground/50">
        {label}
      </span>
      <span className="text-sm font-mono text-foreground/80">{value}</span>
    </div>
  );
}

function generateDemoSummaries(): TraceSummary[] {
  const now = Date.now();
  return [
    {
      id: "demo-1",
      timestamp: new Date(now - 5000).toISOString(),
      event_type: "song_end",
      host_count: 3,
      winner: "kaylin",
      line_preview: "yeah right, like you even have a head for things to get stuck in",
      duration_ms: 22,
    },
    {
      id: "demo-2",
      timestamp: new Date(now - 90000).toISOString(),
      event_type: "song_end",
      host_count: 2,
      winner: "bella",
      line_preview: "the production on this track is really something",
      duration_ms: 15,
    },
    {
      id: "demo-3",
      timestamp: new Date(now - 180000).toISOString(),
      event_type: "song_end",
      host_count: 2,
      winner: "kaylin",
      line_preview: "nah that's wrong, this track is way better than 'pretty solid'",
      duration_ms: 8,
    },
    {
      id: "demo-4",
      timestamp: new Date(now - 300000).toISOString(),
      event_type: "song_end",
      host_count: 2,
      winner: "chaz",
      line_preview: "yo holy shit that track is absolutely melting my brain",
      duration_ms: 12,
    },
    {
      id: "demo-5",
      timestamp: new Date(now - 600000).toISOString(),
      event_type: "mic_break",
      host_count: 1,
      winner: "bella",
      line_preview: "a quiet moment now — nice atmosphere",
      duration_ms: 6,
    },
  ];
}

function generateDemoTrace(id: string): DialogueTrace {
  const now = new Date().toISOString();
  switch (id) {
    case "demo-1":
      return {
        id: "demo-1",
        timestamp: now,
        duration_ms: 22,
        event: { type: "song_end", song: { energy: 0.71, genre: "pop" }, timestamp: now },
        host_evaluations: [
          {
            host_id: "chaz", priority: 0.71,
            matched_rules: [{ rule_name: "react_medium_energy", matched: true, priority: 0.71, reason: "song.energy between 0.5 and 0.8" }],
            selected_rule: "react_medium_energy",
            line_text: "catchy pop track, this one's gonna be stuck in my head",
            tone: "casual", interrupt: false,
          },
          {
            host_id: "kaylin", priority: 0.73,
            matched_rules: [
              { rule_name: "disagree_take", matched: true, priority: 0.73, reason: "last_speaker == chaz && chaotic mood" },
            ],
            selected_rule: "disagree_take",
            line_text: "yeah right, like you even have a head for things to get stuck in",
            tone: "sarcastic", interrupt: true,
          },
          {
            host_id: "bella", priority: 0.65,
            matched_rules: [{ rule_name: "mediate", matched: true, priority: 0.65, reason: "conflict detected between hosts" }],
            selected_rule: "mediate",
            line_text: "come on you two, let's just enjoy the music",
            tone: "diplomatic", interrupt: true,
          },
        ],
        conflict_resolution: {
          winner: "kaylin", tie_break: "priority (override)",
          candidates: [
            { host_id: "chaz", priority: 0.71 },
            { host_id: "kaylin", priority: 0.73 },
            { host_id: "bella", priority: 0.65 },
          ],
        },
        line: { text: "yeah right, like you even have a head for things to get stuck in", tone: "sarcastic", interrupt: true, priority: 0.73 },
      };
    case "demo-2":
      return {
        id: "demo-2", timestamp: now, duration_ms: 15,
        event: { type: "song_end", song: { energy: 0.78, genre: "rock" }, timestamp: now },
        host_evaluations: [
          {
            host_id: "chaz", priority: 0.78,
            matched_rules: [{ rule_name: "react_medium_energy", matched: true, priority: 0.78, reason: "song.energy between 0.5 and 0.8" }],
            selected_rule: "react_medium_energy",
            line_text: "solid rock track, love the energy on this one",
            tone: "casual", interrupt: false,
          },
          {
            host_id: "bella", priority: 0.88,
            matched_rules: [{ rule_name: "genre_expertise", matched: true, priority: 0.88, reason: "rock genre matches expertise" }],
            selected_rule: "genre_expertise",
            line_text: "the production on this track is really something — the guitar work is tight",
            tone: "informative", interrupt: false,
          },
        ],
        conflict_resolution: {
          winner: "bella",
          candidates: [
            { host_id: "chaz", priority: 0.78 },
            { host_id: "bella", priority: 0.88 },
          ],
        },
        line: { text: "the production on this track is really something — the guitar work is tight", tone: "informative", interrupt: false, priority: 0.88, delay_ms: 1200 },
      };
    case "demo-3":
      return {
        id: "demo-3", timestamp: now, duration_ms: 8,
        event: { type: "song_end", song: { energy: 0.65, genre: "indie" }, timestamp: now },
        host_evaluations: [
          {
            host_id: "chaz", priority: 0.65,
            matched_rules: [{ rule_name: "react_medium_energy", matched: true, priority: 0.65, reason: "song.energy between 0.5 and 0.8" }],
            selected_rule: "react_medium_energy",
            line_text: "pretty solid vibe on this one",
            tone: "casual", interrupt: false,
          },
          {
            host_id: "kaylin", priority: 0.85,
            matched_rules: [
              { rule_name: "disagree_take", matched: true, priority: 0.70, reason: "last_speaker == chaz" },
              { rule_name: "interrupt", matched: true, priority: 0.15, reason: "interrupt_bias check passed" },
            ],
            selected_rule: "disagree_take",
            line_text: "nah that's wrong, this track is way better than 'pretty solid' — it's a gem",
            tone: "sarcastic", interrupt: true,
          },
        ],
        conflict_resolution: {
          winner: "kaylin",
          candidates: [
            { host_id: "chaz", priority: 0.65 },
            { host_id: "kaylin", priority: 0.85 },
          ],
        },
        line: { text: "nah that's wrong, this track is way better than 'pretty solid' — it's a gem", tone: "sarcastic", interrupt: true, priority: 0.85 },
      };
    default:
      return {
        id, timestamp: now, duration_ms: 12,
        event: { type: "song_end", song: { energy: 0.92, genre: "electronic" }, timestamp: now },
        host_evaluations: [
          {
            host_id: "chaz", priority: 0.92,
            matched_rules: [
              { rule_name: "react_high_energy", matched: true, priority: 0.92, reason: "song.energy > 0.8" },
              { rule_name: "mention_artist", matched: true, priority: 0.50, reason: "song genre matches preference" },
            ],
            selected_rule: "react_high_energy",
            line_text: "yo holy shit that track is absolutely melting my brain",
            tone: "hype", interrupt: false,
          },
          {
            host_id: "kaylin", priority: 0.55,
            matched_rules: [{ rule_name: "react_transition", matched: true, priority: 0.55, reason: "standard track transition" }],
            selected_rule: "react_transition",
            line_text: "solid track from an interesting corner of electronic music",
            tone: "neutral", interrupt: false,
          },
        ],
        conflict_resolution: {
          winner: "chaz",
          candidates: [
            { host_id: "chaz", priority: 0.92 },
            { host_id: "kaylin", priority: 0.55 },
          ],
        },
        line: { text: "yo holy shit that track is absolutely melting my brain", tone: "hype", interrupt: false, priority: 0.92, delay_ms: 800 },
      };
  }
}
