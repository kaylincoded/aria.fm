import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import * as backend from "./lib/backend";

export default function App() {
  const [version, setVersion] = useState<string>("…");
  const [heartbeat, setHeartbeat] = useState<number | null>(null);

  useEffect(() => {
    backend.GetVersion().then(setVersion).catch(() => setVersion("unknown"));
    const off = Events.On("aria:heartbeat", (ev) => {
      const ts = ev.data as number;
      setHeartbeat(ts);
    });
    return () => {
      off();
    };
  }, []);

  return (
    <main className="min-h-screen flex flex-col items-center justify-center bg-neutral-950 text-neutral-100 font-sans">
      <h1 className="text-4xl font-light tracking-tight">aria.fm</h1>
      <p className="mt-2 text-sm text-neutral-500">v{version}</p>
      <p className="mt-8 text-xs text-neutral-600 font-mono">
        heartbeat:{" "}
        {heartbeat === null ? "—" : new Date(heartbeat * 1000).toLocaleTimeString()}
      </p>
    </main>
  );
}
