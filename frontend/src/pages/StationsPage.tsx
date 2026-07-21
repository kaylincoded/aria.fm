// Stations: the programming page (aria.fm-f76g, byodj-966). A primary view
// — stations are made and tuned here, not in a preferences modal. In-app
// vocabulary is "station"; the engine's document is still a Show. (Distinct
// from StationPage.tsx, which is Spotify-radio's detail page.)
import { useCallback, useEffect, useState } from "react";
import { Radio } from "lucide-react";
import * as backend from "../lib/backend";
import { DJProgramming } from "../components/DJProgramming";
import { EmptyState } from "../components/EmptyState";
import { formatError } from "../lib/format";
import { useToast } from "../components/Toast";
import type { DJStatus } from "../types/ui";

export function StationsPage({ visible }: { visible: boolean }) {
  const toast = useToast();
  const [status, setStatus] = useState<DJStatus | null>(null);
  const [enabled, setEnabled] = useState<boolean | null>(null);
  const [starting, setStarting] = useState(false);

  const refresh = useCallback(() => {
    backend.DJGetStatus().then(setStatus).catch(() => setStatus(null));
    backend.GetSettings()
      .then((s) => setEnabled(s.dj?.enabled ?? false))
      .catch(() => setEnabled(null));
  }, []);
  useEffect(() => {
    if (visible) refresh();
  }, [visible, refresh]);

  const enable = async () => {
    setStarting(true);
    try {
      await backend.SetDJEnabled(true);
      setEnabled(true);
    } catch (e) {
      toast.push(formatError(e, "Couldn't start the DJ"));
    } finally {
      setStarting(false);
      refresh();
    }
  };

  return (
    <div className="px-8 py-6 flex flex-col gap-5">
      <div>
        <h1 className="text-3xl font-light tracking-tight">Stations</h1>
        <p className="mt-1 max-w-[62ch] text-sm text-muted-foreground">
          Radio you program yourself. Give a station hosts, a home base, and a
          direction to wander — then tune in whenever the mood hits.
        </p>
      </div>

      {status && !status.installed ? (
        <EmptyState
          icon={<Radio size={32} strokeWidth={1.25} />}
          title="byodj isn't installed"
          hint={`Stations are run by the DJ companion. Install it, then come back. Looked for: ${status.command}`}
        />
      ) : enabled === false ? (
        <div className="flex flex-col items-start gap-3 rounded-lg border border-border bg-secondary/20 p-5">
          <span className="text-sm text-foreground/90">The DJ is off.</span>
          <span className="max-w-[56ch] text-xs text-muted-foreground/70">
            Stations need her at the mic. Everything runs on this machine —
            nothing leaves it.
          </span>
          <button
            onClick={() => enable()}
            disabled={starting}
            className="rounded-full border border-primary px-4 py-1.5 text-sm text-primary hover:bg-primary/10 disabled:opacity-40"
          >
            {starting ? "warming up…" : "turn on the DJ"}
          </button>
        </div>
      ) : (
        <DJProgramming />
      )}
    </div>
  );
}
