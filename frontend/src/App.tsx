import {
  useCallback,
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { Events } from "./lib/events";
import { linkStatus, onLinkStatus } from "./lib/wsEvents";
import * as backend from "./lib/backend";
import { formatError } from "./lib/format";
import * as radioState from "./lib/radioState";
import { setHintMode } from "./lib/hintPrefs";
import { toggleSavedTrack } from "./lib/librarySet";
import {
  clearAccountProfile,
  ensureAccountProfile,
} from "./lib/userContext";
import { NavProvider, useNav } from "./lib/nav";
import { BackBar } from "./components/BackBar";
import {
  PageStack,
  PAGE_TRANSITION,
  usePrefersReducedMotion,
  useMediaQuery,
} from "./components/PageStack";
import { ConnectionBanner } from "./components/ConnectionBanner";
import { CommandPalette } from "./components/CommandPalette";
import { NowPlayingBar } from "./components/NowPlayingBar";
import type { TransportMode } from "./components/NowPlayingBar";
import { PreferencesModal } from "./components/PreferencesModal";
import { QueuePanel } from "./components/QueuePanel";
import { WhatsNewModal } from "./components/WhatsNew";
import { Sidebar } from "./components/Sidebar";
import { SignInStage } from "./components/SignInStage";
import { STAGE_FIXTURES } from "./dev/stageFixtures";
import { useToast } from "./components/Toast";
import type { ToastHandle } from "./components/Toast";
import { AlbumPage } from "./pages/AlbumPage";
import { ArtistPage } from "./pages/ArtistPage";
import { LibraryPage } from "./pages/LibraryPage";
import { LyricsPage } from "./pages/LyricsPage";
import { PlaylistPage } from "./pages/PlaylistPage";
import { StationPage } from "./pages/StationPage";
import { SearchPage } from "./pages/SearchPage";
import type { PlaybackState, PlayRequest, RepeatState } from "./types/spotify";
import type {
  CacheStats,
  Route,
  SessionStatePayload,
  SignInPhase,
  SignInState,
  WhatsNewNotes,
} from "./types/ui";
import { routeKey } from "./types/ui";
import { HeroBackdropProvider } from "./components/HeroBackdrop";
import { SignOutConfirm } from "./components/SignOutConfirm";

// Dev fixture for the sign-in stage (aria.fm-xzbk): `?stage=<name>` on a
// plain Vite dev server renders that snapshot with every backend effect
// skipped, so each frame can be screenshotted with no sidecar. Behind
// import.meta.env.DEV so the fixture table is dropped from production
// builds; `undefined` everywhere else means "render from the backend".
const stageFixture: SignInState | undefined = import.meta.env.DEV
  ? STAGE_FIXTURES[new URLSearchParams(location.search).get("stage") ?? ""]
  : undefined;

// The unfold runs for as long as the sidebar's slide-in (globals.css
// .sidebar-unfold); the flag that adds the class is cleared on this timer,
// not on animationend, which does not fire under reduced motion.
const UNFOLD_MS = 320;

const noop = () => {};

export default function App() {
  // mainRef is created at the top-level shell so NavProvider can wire its
  // scroll-restore listeners to the same <main> that AppContent renders
  // into. AppContent owns every other piece of state.
  const mainRef = useRef<HTMLElement>(null);
  return (
    <NavProvider scrollRoot={mainRef}>
      <HeroBackdropProvider>
        <AppContent mainRef={mainRef} />
      </HeroBackdropProvider>
    </NavProvider>
  );
}

function AppContent({
  mainRef,
}: {
  mainRef: React.RefObject<HTMLElement | null>;
}) {
  const nav = useNav();
  // Under a dev fixture there is no backend to ask, so the footer shows the
  // Go side's own dev default instead of the "?" a failed GetVersion leaves.
  const [version, setVersion] = useState<string>(
    stageFixture ? "0.0.0-dev" : "…",
  );
  // Seed from the last run's answer so a signed-in user gets LibraryPage
  // on the very first commit instead of a stage flash + an extra commit
  // behind the GetSignInState round trip. The first auth:state snapshot
  // reconciles the real answer. A stale true just means LibraryPage's first
  // fetch fails into its inline retry UI.
  const [wasSignedInSeed] = useState(
    () => localStorage.getItem("aria.wasSignedIn") === "1",
  );
  // The whole truth about sign-in, as the backend last published it
  // (aria.fm-xzbk). Nothing about sign-in is stored separately any more —
  // no signedIn boolean flipped by hand after a call returns, no remembered
  // step — because every one of those was a second copy that could
  // disagree with the backend after a dropped frame or a reconnect.
  const [signin, setSignin] = useState<SignInState | null>(null);
  // Newest-wins by (epoch, seq). publishSignIn emits outside its lock, so
  // two goroutines can hand us snapshots out of order, and the recovery
  // GetSignInState can answer after a newer event has already landed; the
  // stale one is dropped here. epoch is the process start: a restarted
  // sidecar begins seq at 0 again and would otherwise be rejected forever.
  const applySignin = useCallback((next: SignInState) => {
    setSignin((cur) =>
      cur && next.epoch === cur.epoch && next.seq <= cur.seq ? cur : next,
    );
  }, []);
  // Derived, never stored: `done` means both grants held and the account
  // can use aria. `blocked` (a Free account after grant 1) is therefore
  // signed OUT here, which is what folds the stage back in for it. With a
  // dev fixture the stage always shows.
  const signedIn = stageFixture
    ? false
    : signin
      ? signin.phase === "done"
      : wasSignedInSeed;
  const signedInRef = useRef(signedIn);
  signedInRef.current = signedIn;
  useEffect(() => {
    if (stageFixture) return;
    localStorage.setItem("aria.wasSignedIn", signedIn ? "1" : "0");
  }, [signedIn]);
  const showStage = !signedIn;
  const [session, setSession] = useState<SessionStatePayload | null>(null);
  const [playback, setPlayback] = useState<PlaybackState | null>(null);
  const [busy, setBusy] = useState(false);
  const [queueOpen, setQueueOpen] = useState(false);
  // Sidebar width is a three-state preference, not a boolean (aria.fm-b0a4):
  //
  //   auto     — rail below md, expanded above it. The default, and what
  //              every window that has never been toggled uses.
  //   rail     — collapsed at every width, because the user said so.
  //   expanded — labelled at every width, same.
  //
  // A boolean could not express "the viewport decides until you decide",
  // which is why collapsing was silently unavailable below md: the width was
  // hard-locked by breakpoint, so the control would have been dead. Once the
  // user touches it the choice is explicit and follows them across widths.
  //
  // localStorage, not backend settings: a per-screen layout preference that
  // has to be right on the first paint — a round-trip would flash the wrong
  // width — and `aria.wasSignedIn` already lives here.
  const [sidebarMode, setSidebarMode] = useState<"auto" | "rail" | "expanded">(
    () => {
      const stored = localStorage.getItem("aria.sidebarMode");
      if (stored === "rail" || stored === "expanded" || stored === "auto") {
        return stored;
      }
      // Migrate the earlier boolean key; its "collapsed" was explicit, its
      // "expanded" was only ever the default.
      return localStorage.getItem("aria.sidebarRail") === "1" ? "rail" : "auto";
    },
  );
  useEffect(() => {
    localStorage.setItem("aria.sidebarMode", sidebarMode);
  }, [sidebarMode]);

  // Which presentation that resolves to right now. Derived rather than
  // stored, so a resize moves an `auto` sidebar without touching the
  // preference.
  const wideViewport = useMediaQuery("(min-width: 48rem)");
  const sidebarCollapsed =
    sidebarMode === "rail" || (sidebarMode === "auto" && !wideViewport);

  // Off-canvas nav, below xs only (aria.fm-b0a4). The overlay is xs:hidden,
  // so widening the window already hides it — but the state would survive and
  // the drawer would spring back on the next narrowing, which reads as a
  // ghost. Drop the state at the same breakpoint the CSS uses.
  const [navOpen, setNavOpen] = useState(false);
  useEffect(() => {
    if (!navOpen) return;
    const mq = window.matchMedia("(min-width: 32.5rem)");
    const sync = () => {
      if (mq.matches) setNavOpen(false);
    };
    sync();
    mq.addEventListener("change", sync);
    return () => mq.removeEventListener("change", sync);
  }, [navOpen]);
  const [commandOpen, setCommandOpen] = useState(false);
  const [lyricsOpen, setLyricsOpen] = useState(false);
  const [preferencesOpen, setPreferencesOpen] = useState(false);
  // What's New notes to auto-show this launch (null = stay silent).
  const [whatsNew, setWhatsNew] = useState<WhatsNewNotes | null>(null);
  const [cacheStats, setCacheStats] = useState<CacheStats | null>(null);
  const toast = useToast();
  const sessionRef = useRef<SessionStatePayload | null>(null);
  sessionRef.current = session;
  // Walltime of the most recent player:paused / player:playing event from
  // librespot's PlayerEventChannel. emitLoop's Web API state can lag local
  // librespot state by ~500ms after a transport click; while an FFI event
  // is recent, the playback:state handler keeps is_playing from local
  // state so the UI doesn't ricochet (aria.fm-4y6).
  const lastPlayerEventRef = useRef<number>(0);
  // ms — sized to cover one emitLoop tick (2s) plus Web API propagation.
  const PLAYER_EVENT_AUTH_WINDOW_MS = 5000;

  // Reachability of the backend process itself, read straight off the event
  // socket (aria.fm-ry1t). A different axis from `session`, which is the
  // librespot<->Spotify link as reported BY that process. "closed" means a
  // link existed and dropped — with the socket served by the backend, that
  // is the process dying (or being killed), and the renderer learns it from
  // the socket alone, without any word from the shell.
  const link = useSyncExternalStore(onLinkStatus, linkStatus);
  // Whether the outage actually took playback down — decides whether the
  // recovery wording mentions pressing play (aria.fm-ry1t).
  const outageStoppedPlaybackRef = useRef(false);
  const backendDown = link === "closed";
  // True while `playback` is a snapshot carried over from a backend process
  // that has since died: the track, position and context are what was
  // playing, but no player holds them any more. Play restarts the snapshot
  // through the new process (see handleTogglePlayback); everything else on
  // the transport is parked until real state arrives.
  const [carried, setCarried] = useState(false);
  const carriedRef = useRef(false);
  carriedRef.current = carried;
  const transport: TransportMode = backendDown
    ? "down"
    : carried
      ? "carried"
      : "live";
  const transportRef = useRef(transport);
  transportRef.current = transport;
  // The sticky "playback stopped" toast for the current outage, kept so it
  // can be reworded when the backend returns and retracted once playback is
  // going again (aria.fm-vaqs). null when nothing was playing at the time —
  // the banner alone covers a silent app.
  const outageToastRef = useRef<ToastHandle | null>(null);
  const clearOutageToast = useCallback(() => {
    outageToastRef.current?.dismiss();
    outageToastRef.current = null;
  }, []);

  useEffect(() => {
    // A fixture is a still: no RPCs, no event socket (which would otherwise
    // sit in its reconnect backoff against a server that isn't there).
    if (stageFixture) return;
    backend.GetVersion().then(setVersion).catch(() => setVersion("?"));
    backend.GetSessionState().then(setSession).catch(() => {});
    backend.GetCacheStats().then(setCacheStats).catch(() => {});
    // Seed the hotkey-hint mode so KeyCaps honor the preference from first
    // paint; Preferences applies later changes live via setHintMode.
    backend
      .GetSettings()
      .then((s) => setHintMode(s.ui?.hotkey_hints))
      .catch(() => {});
    // First launch after an update: surface the authored notes once per
    // version. The backend owns the gate (toggle, seen-version, fresh
    // install); null means stay silent.
    backend
      .PendingWhatsNew()
      .then((n) => {
        if (n) setWhatsNew(n);
      })
      .catch(() => {});

    const refreshCache = () => {
      backend.GetCacheStats().then(setCacheStats).catch(() => {});
    };

    const handlers: Array<() => void> = [
      Events.On("playback:state", (ev) => {
        const ps = ev.data as PlaybackState | null;
        // Any report from a live process supersedes a carried-over snapshot
        // (aria.fm-ry1t), and playing again is one of the two things that
        // retract the outage toast (aria.fm-vaqs).
        setCarried(false);
        if (ps?.is_playing) clearOutageToast();
        if (!ps) {
          setPlayback(null);
          return;
        }
        // If a librespot FFI player event arrived inside the auth window,
        // its is_playing is the local truth; the Web API value may still
        // be propagating. Preserve local is_playing AND, when locally
        // paused, freeze progress_ms too — Spotify keeps reporting an
        // advancing progress_ms for ~1-2s after a local pause, which the
        // lyrics view interprets as time moving forward and steps the
        // highlight off the actual paused line. Other fields (track,
        // device) come through unchanged.
        const recentFFI =
          Date.now() - lastPlayerEventRef.current < PLAYER_EVENT_AUTH_WINDOW_MS;
        setPlayback((prev) => {
          if (!recentFFI || !prev) return ps;
          return {
            ...ps,
            is_playing: prev.is_playing,
            progress_ms: prev.is_playing ? ps.progress_ms : prev.progress_ms,
          };
        });
      }),
      Events.On("player:paused", () => {
        lastPlayerEventRef.current = Date.now();
        setPlayback((p) => (p ? { ...p, is_playing: false } : p));
      }),
      Events.On("player:playing", () => {
        lastPlayerEventRef.current = Date.now();
        clearOutageToast();
        setPlayback((p) => (p ? { ...p, is_playing: true } : p));
      }),
      Events.On("session:state", (ev) => {
        setSession(ev.data as SessionStatePayload);
      }),
      Events.On("connect:connected", () => {
        // Refresh on session bring-up so the readout shows the warm-cache
        // size from the previous run.
        refreshCache();
      }),
      Events.On("connect:error", (ev) => {
        // ConnectionBanner already conveys every transient state in the
        // lifecycle (connecting / reconnecting / disconnected) — toasting
        // those would double-report what the banner shows. Only surface a
        // connect:error toast when the session is otherwise idle or
        // connected, i.e. a genuinely unexpected emission rather than a
        // first-attempt auth blip that the backoff loop is about to fix.
        const cur = sessionRef.current?.state;
        if (cur !== "idle" && cur !== "connected") return;
        toast.push(String(ev.data ?? "connect error"));
      }),
      Events.On("connect:revoked", (ev) => {
        // Refresh token is dead (revoked / password change). The backend
        // publishes the idle auth:state BEFORE this event, so the stage is
        // already back by the time this fires; the toast is the only thing
        // left to do here (aria.fm-xzbk).
        toast.push(
          String(ev.data ?? "Session expired — please sign in again."),
          "error",
        );
      }),
      Events.On("update:available", (ev) => {
        // Auto-check-on-launch found a newer release. Unobtrusive nudge;
        // the actual install lives in Preferences ▸ About.
        const info = ev.data as { version?: string } | undefined;
        const v = info?.version ? `${info.version} ` : "";
        toast.push(`Update ${v}available — Preferences ▸ About`, "info");
      }),
      Events.On("radio:started", (ev) => {
        radioState.setStarted(String(ev.data ?? ""));
      }),
      Events.On("radio:stopped", () => {
        radioState.setStopped();
      }),
    ];

    // Background refresh while playing so the readout reflects ongoing
    // cache growth without spamming the Wails bus on every emitLoop tick.
    const cacheTimer = window.setInterval(refreshCache, 30_000);

    return () => {
      handlers.forEach((off) => off());
      window.clearInterval(cacheTimer);
    };
  }, [toast, clearOutageToast]);

  // auth:state is subscribed BEFORE the first fetch so a snapshot emitted
  // between the two is never lost; the (epoch, seq) guard in applySignin
  // sorts out whichever answers first (aria.fm-xzbk).
  useEffect(() => {
    if (stageFixture) return;
    const off = Events.On("auth:state", (ev) =>
      applySignin(ev.data as SignInState),
    );
    backend.GetSignInState().then(applySignin).catch(() => {});
    return off;
  }, [applySignin]);

  // The phone door's LAN listener lives exactly as long as the stage is on
  // screen (aria.fm-xzbk.2). Owned here, not in the stage, so the stage
  // stays pure and the fixture branch can render it with no backend. Start
  // is idempotent and returns a snapshot; Stop on unmount is what keeps a
  // listener from outliving the screen that advertised it.
  //
  // showStage alone is not enough: it is derived from `signedIn`, which
  // stays false across a blocked → idle sign-out, so a listener that was
  // never started for the blocked phase stays absent after the account
  // leaves — the freshly idle stage would show no door at all. Gating on
  // the phase itself re-runs this on that crossing (aria.fm-xzbk.2). Done
  // is equally useless to run for, and blocked covered by the server's own
  // no-op — but naming them here keeps the intent in one place.
  const doorShouldRun =
    showStage && signin?.phase !== "blocked" && signin?.phase !== "done";
  useEffect(() => {
    if (!doorShouldRun || stageFixture) return;
    void backend.StartPhoneLink().then(applySignin).catch(() => {});
    return () => {
      void backend.StopPhoneLink().catch(() => {});
    };
  }, [doorShouldRun, applySignin]);

  // Unfold (aria.fm-xzbk): the one transition the stage owns. When the
  // phase crosses into `done` from anything else, the sidebar slides in
  // under the wordmark the stage left in place and the library rises behind
  // it; one toast names the account. A first snapshot that is already done
  // (a signed-in launch) is not a crossing and stays silent. The timer is a
  // ref, not an effect cleanup: a second snapshot inside the 320ms (the
  // phone listener closing, say) must not cancel it and strand the class.
  const prevPhaseRef = useRef<SignInPhase | null>(null);
  const unfoldTimerRef = useRef<number | undefined>(undefined);
  const [unfolding, setUnfolding] = useState(false);
  useEffect(() => {
    const phase = signin?.phase ?? null;
    const prev = prevPhaseRef.current;
    prevPhaseRef.current = phase;
    if (phase !== "done" || prev === null || prev === "done") return;
    setUnfolding(true);
    const name = (signin?.account?.display_name ?? "").trim();
    toast.push(name ? `Signed in as ${name}` : "Signed in", "info");
    window.clearTimeout(unfoldTimerRef.current);
    unfoldTimerRef.current = window.setTimeout(
      () => setUnfolding(false),
      UNFOLD_MS,
    );
  }, [signin, toast]);
  useEffect(() => () => window.clearTimeout(unfoldTimerRef.current), []);

  // Backend process lost / back (aria.fm-ry1t). Nothing here touches the
  // view: scroll position, the active tab, loaded library pages and filter
  // text all live in this document and are exactly what the old
  // navigate-to-an-interstitial recovery threw away.
  const prevLinkRef = useRef(link);
  useEffect(() => {
    const prev = prevLinkRef.current;
    prevLinkRef.current = link;
    if (link === prev) return;

    if (link === "closed") {
      // The process that owned playback is gone and the audio with it
      // (librespot and the sink lived there). Freeze the bar as paused —
      // that stops the progress ticker — rather than blanking it: the
      // snapshot is still what the user was listening to, and play can
      // restart it once a backend is back. The same shape as the backend's
      // own silent-stop handling (app.freezePlayback, aria.fm-2ve), done
      // here because there is no backend left to do it.
      const pb = playbackRef.current;
      const wasPlaying = !!pb?.item && pb.is_playing;
      if (pb?.item) {
        setPlayback({ ...pb, is_playing: false });
        setCarried(true);
      }
      // Music that stops with nobody at the keyboard needs an explanation
      // that is still there when they come back (aria.fm-vaqs). This toast
      // is the ONLY report of a dead backend — the banner used to say the
      // same thing at the same moment, and one event deserves one voice —
      // so it speaks whether or not anything was playing; only the wording
      // changes. Reword an existing one (a second death during the same
      // outage) instead of stacking another.
      outageStoppedPlaybackRef.current = wasPlaying;
      const msg = wasPlaying
        ? "Playback stopped: the aria.fm background service stopped. Waiting for it to come back…"
        : "The aria.fm background service stopped. Waiting for it to come back…";
      // "warn", not "error": the backend is coming back on its own, and the
      // toast's job is to explain the silence, not to alarm (aria.fm-ry1t).
      if (outageToastRef.current) outageToastRef.current.update(msg, "warn");
      else outageToastRef.current = toast.pushSticky(msg, "warn");
      return;
    }

    if (link === "open" && prev === "closed") {
      // A backend answers again — in practice a fresh process, which knows
      // none of what we cached. Re-ask for everything that was fetched
      // once on mount. Playback is deliberately NOT re-fetched: a fresh
      // process has none (GET /v1/me/player answers 204 once Spotify has
      // noticed the device go), and whatever it does come to hold arrives
      // as playback:state and replaces the carried snapshot then.
      backend.GetSessionState().then(setSession).catch(() => {});
      backend.GetCacheStats().then(setCacheStats).catch(() => {});
      // The new process knows nothing of the old one's sign-in attempt or
      // phone listener. Its snapshot wins on epoch; if the stage is up, the
      // QR has to be re-minted by it too — the stage effect above will not
      // re-run because showStage did not change (aria.fm-xzbk.2).
      if (!stageFixture) {
        backend.GetSignInState().then(applySignin).catch(() => {});
        if (!signedInRef.current)
          backend.StartPhoneLink().then(applySignin).catch(() => {});
      }
      backend
        .ActiveRadioSeed()
        .then((seed) => {
          if (seed) radioState.setStarted(seed);
          else radioState.setStopped();
        })
        .catch(() => {});
      // Auto-resume is deliberately not attempted (aria.fm-ry1t): the toast
      // says what happened and hands the next move to the user. "info", not
      // the outage's error red — recovery is good news, and a red banner
      // saying everything is fine reads as a contradiction.
      outageToastRef.current?.update(
        outageStoppedPlaybackRef.current
          ? "The aria.fm background service restarted. Playback stopped — press play to pick up where you left off."
          : "The aria.fm background service is back.",
        "info",
      );
    }
  }, [link, toast, applySignin]);

  // run() gates the UI with `busy` for slow flows (sign-in, sign-out).
  // runQuiet() reports errors via toast without disabling buttons — used
  // for transport actions where a brief Web API roundtrip would otherwise
  // flash every control on each click.
  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    try {
      await fn();
    } catch (e) {
      toast.push(formatError(e));
    } finally {
      setBusy(false);
    }
  };

  // Stable across renders (toast is a memoized context value, sessionRef is
  // a ref) so the transport/play handlers below — passed down to memoized
  // TrackRows — keep stable identities and don't re-render every row on
  // each playback tick.
  const runQuiet = useCallback(
    async (fn: () => Promise<void>) => {
      try {
        await fn();
      } catch (e) {
        const msg = e instanceof Error ? e.message : String(e);
        // Spotify returns 403 "Restriction violated" when transport commands
        // race with state (e.g., Pause while already paused, or rapid
        // toggle clicks). The next emitLoop tick reconciles the UI —
        // suppress the toast.
        if (msg.includes("403") && msg.includes("Restriction violated")) return;
        // Session unhealthy: the banner already tells the user the device
        // isn't reachable. Transport errors during that window are noise.
        const sess = sessionRef.current?.state;
        if (sess === "reconnecting" || sess === "disconnected") return;
        // Likewise while the backend process itself is gone (aria.fm-ry1t):
        // the banner says so, and nothing can succeed until it is back.
        if (transportRef.current === "down") return;
        toast.push(formatError(e));
      }
    },
    [toast],
  );

  // SignIn resolves once the attempt has started; everything after that —
  // the step, the URL for Copy link, an error, done — arrives as auth:state
  // and the stage renders it. `busy` therefore only spans the RPC itself,
  // not the minutes a browser consent can take (aria.fm-xzbk).
  const handleSignIn = () => run(() => backend.SignIn());
  const handleCancelSignIn = () => {
    void backend.CancelSignIn().catch(() => {});
  };
  const handleCopyLink = (url: string) => {
    navigator.clipboard
      .writeText(url)
      .then(() => toast.push("Link copied", "info"))
      .catch(() => toast.push("Couldn't copy the link", "warn"));
  };
  const handleRotatePhone = () => {
    void backend.RotatePhoneLink().then(applySignin).catch(() => {});
  };
  // The shell exposes no openExternal and a plain <a> would navigate the
  // app window away; the backend opens it and enforces the aria.fm
  // allowlist.
  const handleOpenPrivacy = () => {
    void backend.OpenURL("https://aria.fm/privacy").catch(() => {});
  };

  // Sign out is one click from the settings gear in the sidebar footer and
  // costs a full OAuth round trip to undo, so every entry point (sidebar,
  // palette, blocked-account prompt) opens this instead of signing out
  // (aria.fm-so1).
  const [confirmSignOut, setConfirmSignOut] = useState(false);

  // The signed-out state itself arrives as auth:state from SignOut's own
  // publish; nothing is flipped by hand here.
  const handleSignOut = () =>
    run(async () => {
      await backend.SignOut();
      clearAccountProfile();
      setPlayback(null);
    });

  // Fetch the account profile once per session as soon as we're signed in,
  // warming the avatar through the image proxy — Preferences ▸ Account then
  // paints instantly instead of lazy-loading on first open.
  useEffect(() => {
    if (signedIn) ensureAccountProfile();
  }, [signedIn]);

  // Restore the RADIO indicator on load: radio:started only fires when a
  // station is started, so a page reload mid-radio would otherwise drop it.
  useEffect(() => {
    if (!signedIn) return;
    backend
      .ActiveRadioSeed()
      .then((seed) => {
        if (seed) radioState.setStarted(seed);
        else radioState.setStopped();
      })
      .catch(() => {});
  }, [signedIn]);

  const handleRetryConnect = () =>
    run(async () => {
      await backend.RetryConnect();
    });

  // Transport actions optimistically mutate local playback state so the UI
  // flips instantly. The next playback:state emit (≤2s) reconciles, and
  // runQuiet surfaces any backend error. (Play/pause is below, after
  // markPending, which its carried-snapshot path needs.)
  const handlePrev = () => runQuiet(() => backend.Previous());
  const handleNext = () => runQuiet(() => backend.Next());
  const handleSeek = (ms: number) => runQuiet(() => backend.Seek(ms));
  const handleVolume = (percent: number) =>
    runQuiet(() => backend.SetVolume(percent));

  const handleSetShuffle = (on: boolean) => {
    setPlayback((p) => (p ? { ...p, shuffle_state: on } : p));
    runQuiet(() => backend.SetShuffle(on));
  };

  const handleSetRepeat = (state: RepeatState) => {
    setPlayback((p) => (p ? { ...p, repeat_state: state } : p));
    runQuiet(() => backend.SetRepeat(state));
  };

  // pendingPlayUri marks the URI the user just initiated playback on so
  // visible row / Play-button surfaces can render a spinner during the
  // gap between click and the first playback-transition event
  // (~150-400ms, longer on cold network). Cleared by the effect below;
  // a 3s safety timer evicts a stuck value if the play never lands.
  const [pendingPlayUri, setPendingPlayUri] = useState<string | null>(null);
  // Snapshot of playback.item.uri at the moment pendingPlayUri was set.
  // The clear effect compares against this so it can detect a real
  // transition — necessary because is_playing may already be true if
  // a different track was playing when the user clicked, which would
  // otherwise clear the spinner immediately.
  const pendingSnapshotRef = useRef<string | null>(null);
  useEffect(() => {
    if (!pendingPlayUri) return;
    const cur = playback?.item?.uri ?? null;
    // Clear when EITHER the expected track is now playing (direct
    // track click) OR the playing item changed since pending was set
    // (context plays — Spotify reports the album's first track URI on
    // transition, never the album URI itself).
    const transitioned = cur !== null && cur !== pendingSnapshotRef.current;
    const matched = cur === pendingPlayUri && playback?.is_playing;
    if (matched || transitioned) {
      setPendingPlayUri(null);
      return;
    }
    const t = window.setTimeout(() => setPendingPlayUri(null), 3000);
    return () => window.clearTimeout(t);
  }, [pendingPlayUri, playback?.item?.uri, playback?.is_playing]);

  // markPending captures the current playback item before flipping the
  // pending state so the clear effect has the right reference point.
  // Reading from playbackRef (kept in sync above) so we get the latest
  // value even when this helper is called inside a closure with stale
  // playback prop bindings.
  const markPending = useCallback((uri: string) => {
    pendingSnapshotRef.current = playbackRef.current?.item?.uri ?? null;
    setPendingPlayUri(uri);
  }, []);

  const handleTogglePlayback = useCallback(() => {
    // Read latest playback via ref so this stays stable across ticks.
    const pb = playbackRef.current;
    // Parked: no backend to send it to (aria.fm-ry1t). The bar's button is
    // disabled too; this catches the keyboard path.
    if (transportRef.current === "down") return;
    if (carriedRef.current && pb?.item) {
      // Restart the carried snapshot through the new backend: same track,
      // same position, inside its album/playlist where it had one. Resume
      // would be wrong here — the new process has nothing loaded to
      // un-pause. Resuming by hand is the other retraction of the outage
      // toast (aria.fm-vaqs).
      clearOutageToast();
      setCarried(false);
      setPlayback({ ...pb, is_playing: true });
      markPending(pb.item.uri);
      runQuiet(async () => {
        try {
          await backend.Play(restartRequest(pb));
        } catch (e) {
          // Nothing started: put the snapshot back so the bar doesn't tick
          // over silence, and leave play as the way to try again.
          setPlayback((p) => (p ? { ...p, is_playing: false } : p));
          setCarried(true);
          throw e;
        }
      });
      return;
    }
    const wasPlaying = pb?.is_playing ?? false;
    setPlayback((p) => (p ? { ...p, is_playing: !wasPlaying } : p));
    runQuiet(() => (wasPlaying ? backend.Pause() : backend.Resume()));
  }, [runQuiet, markPending, clearOutageToast]);

  // Each play helper sets pendingPlayUri to the surface the user just
  // clicked. For context plays without a track offset (e.g. album/
  // playlist Play button) we use the context URI as the key so that
  // header-level button can render its own spinner; track-row clicks
  // use the specific track URI.
  const handlePlayTrack = useCallback(
    (uri: string) => {
      markPending(uri);
      return runQuiet(() => backend.Play({ uris: [uri] }));
    },
    [markPending, runQuiet],
  );
  // Library plays use the Liked Songs context so Next/Previous auto-advance
  // through the user's library after the clicked track finishes. Search
  // results stay on the single-URI path — no context to advance through.
  const handlePlayFromLibrary = useCallback(
    (uri: string) => {
      markPending(uri);
      return runQuiet(() => backend.PlayFromLibrary(uri));
    },
    [markPending, runQuiet],
  );
  // Shuffle the whole Liked Songs collection. No single URI to mark
  // pending; the Library button owns its own spinner via the awaited
  // promise.
  const handleShuffleLibrary = useCallback(
    () => runQuiet(() => backend.ShuffleLibrary()),
    [runQuiet],
  );
  // Used by detail pages where row click should start at THIS track but
  // keep the album/playlist context so Next advances through it.
  const handlePlayInContext = useCallback(
    (contextUri: string, trackUri?: string) => {
      markPending(trackUri ?? contextUri);
      return runQuiet(() =>
        backend.Play({ context_uri: contextUri, offset_uri: trackUri }),
      );
    },
    [markPending, runQuiet],
  );
  // For finite track lists with no natural context URI — e.g. an artist's
  // top tracks, which span multiple albums. Spotify treats the URI list
  // as the playback context so Next advances through the rest. Without
  // this, clicking a single top-track sends only that one URI; the track
  // ends with no successor and Spotify enters a stuck state.
  const handlePlayTrackList = useCallback(
    (uris: string[], offsetUri?: string) => {
      markPending(offsetUri ?? uris[0]);
      return runQuiet(() => backend.Play({ uris, offset_uri: offsetUri }));
    },
    [markPending, runQuiet],
  );
  const handleAddToQueue = useCallback(
    (uri: string) => runQuiet(() => backend.AddToQueue(uri)),
    [runQuiet],
  );
  // "Shuffle matches" on the Library filter: play an already-shuffled URI
  // list as its own context (no offset — the first shuffled track opens).
  const handlePlayUris = useCallback(
    (uris: string[]) => {
      markPending(uris[0]);
      return runQuiet(() => backend.Play({ uris }));
    },
    [markPending, runQuiet],
  );
  // Library filter escape hatch: carry the query to the Search page. The
  // nonce lets the same text be handed over twice in a row.
  const [searchSeed, setSearchSeed] = useState<{ q: string; n: number } | null>(
    null,
  );
  const handleSearchCatalog = useCallback(
    (q: string) => {
      setSearchSeed((s) => ({ q, n: (s?.n ?? 0) + 1 }));
      nav.reset("search");
    },
    [nav],
  );

  // Keyboard shortcuts. Reads latest playback / nav state via ref so the
  // listener doesn't need to re-bind on every progress tick or nav push.
  // Skips when focus is in an editable element so search input typing
  // isn't hijacked.
  const playbackRef = useRef(playback);
  playbackRef.current = playback;
  const navRef = useRef(nav);
  navRef.current = nav;
  const overlayRef = useRef({ preferencesOpen, lyricsOpen, queueOpen, commandOpen, whatsNewOpen: false });
  overlayRef.current = { preferencesOpen, lyricsOpen, queueOpen, commandOpen, whatsNewOpen: whatsNew !== null };

  useEffect(() => {
    if (!signedIn) return;
    const onKey = (e: KeyboardEvent) => {
      // Ctrl/⌘+K toggles the global command palette. Handled before the
      // editable-element guard so it works while typing in the Search box too
      // (⌘ on macOS, Ctrl on Linux/Windows).
      if ((e.metaKey || e.ctrlKey) && (e.key === "k" || e.key === "K")) {
        e.preventDefault();
        if (!overlayRef.current.preferencesOpen && !overlayRef.current.whatsNewOpen)
          setCommandOpen((v) => !v);
        return;
      }
      // Ctrl/⌘+L → Library and Ctrl/⌘+. → Queue live up here with Ctrl+K so
      // they also fire while the palette is open — its command rows advertise
      // exactly these chords, and a hint that only works when the palette is
      // closed would be a lie.
      if ((e.metaKey || e.ctrlKey) && (e.key === "l" || e.key === "L")) {
        e.preventDefault();
        setCommandOpen(false);
        navRef.current.reset("library");
        return;
      }
      if ((e.metaKey || e.ctrlKey) && e.key === ".") {
        e.preventDefault();
        setCommandOpen(false);
        setQueueOpen((v) => !v);
        return;
      }
      // Ctrl/⌘+S toggles Liked Songs membership for the PLAYING track.
      // preventDefault matters: Chromium otherwise offers to save the page.
      if ((e.metaKey || e.ctrlKey) && (e.key === "s" || e.key === "S")) {
        e.preventDefault();
        const item = playbackRef.current?.item;
        if (item?.id) runQuiet(() => toggleSavedTrack(item.id).then(() => {}));
        return;
      }
      // While the palette is open it owns the keyboard (Esc/arrows/Enter).
      if (overlayRef.current.commandOpen) return;

      const t = e.target as HTMLElement | null;
      if (
        t &&
        (t.tagName === "INPUT" ||
          t.tagName === "TEXTAREA" ||
          t.isContentEditable)
      )
        return;
      // Cmd/Ctrl+, opens Preferences — Spotify/macOS standard.
      if ((e.metaKey || e.ctrlKey) && e.key === ",") {
        e.preventDefault();
        setPreferencesOpen((v) => !v);
        return;
      }
      // Alt+Left goes back in the nav stack (browser-style). Gated on
      // canBack and on any visible overlay so a back-nav can't happen
      // out of the user's view while lyrics / queue / prefs are open.
      {
        const ov = overlayRef.current;
        if (
          e.altKey &&
          e.key === "ArrowLeft" &&
          navRef.current.canBack &&
          !ov.preferencesOpen &&
          !ov.whatsNewOpen &&
          !ov.lyricsOpen &&
          !ov.queueOpen
        ) {
          e.preventDefault();
          navRef.current.back();
          return;
        }
      }
      if (e.metaKey || e.ctrlKey || e.altKey) return;

      // ESC pops the nav stack when no modal/overlay is consuming it.
      // PreferencesModal has its own close path; the lyrics overlay and
      // queue panel are toggles, not stack entries.
      const ov = overlayRef.current;
      if (
        e.key === "Escape" &&
        navRef.current.canBack &&
        !ov.preferencesOpen &&
        !ov.whatsNewOpen &&
        !ov.lyricsOpen &&
        !ov.queueOpen
      ) {
        e.preventDefault();
        navRef.current.back();
        return;
      }

      const pb = playbackRef.current;
      switch (e.key) {
        case " ": {
          e.preventDefault();
          // Ignore OS auto-repeat while space is held — one play/pause per
          // press. preventDefault still runs on repeats so a held space
          // doesn't scroll the page.
          if (e.repeat) break;
          handleTogglePlayback();
          break;
        }
        // Seek and skip act on the player holding this track; with the
        // transport parked (aria.fm-ry1t) there is none, and the bar's own
        // buttons are disabled for the same reason.
        case "ArrowLeft": {
          if (!pb?.item || transportRef.current !== "live") return;
          e.preventDefault();
          const next = Math.max(0, (pb.progress_ms ?? 0) - 5000);
          handleSeek(next);
          break;
        }
        case "ArrowRight": {
          if (!pb?.item || transportRef.current !== "live") return;
          e.preventDefault();
          const next = Math.min(
            pb.item.duration_ms,
            (pb.progress_ms ?? 0) + 5000,
          );
          handleSeek(next);
          break;
        }
        case "n":
        case "N":
          if (transportRef.current === "live") handleNext();
          break;
        case "p":
        case "P":
          if (transportRef.current === "live") handlePrev();
          break;
      }
    };
    // Mouse-side-button → nav.back is intentionally NOT wired in this
    // build. WebKitGTK + Wails3 alpha strips real button codes on
    // non-primary mouse presses, so right-click and side-button both
    // report button=0,buttons=0 on mousedown and there's no reliable
    // way to distinguish them. The previous heuristic caught right-
    // clicks too and navigated away whenever a context menu opened.
    // BackBar's UI button + keyboard back stay; physical side-button
    // can land again if a future WebKitGTK ships real button codes.
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [signedIn]);

  // renderDetail maps a detail route to its page. PageStack invokes this
  // for each card in the detail stack; card identity (and thus remount on
  // id change) comes from the route key in PageStack, so no key here.
  const renderDetail = (route: Route) => {
    const common = {
      currentTrackUri: playback?.item?.uri,
      isCurrentTrackPlaying: playback?.is_playing ?? false,
      pendingPlayUri,
      onTogglePlayback: handleTogglePlayback,
      onAddToQueue: handleAddToQueue,
    };
    switch (route.kind) {
      case "album":
        return (
          <AlbumPage
            id={route.id}
            heroKey={routeKey(route)}
            {...common}
            onPlayInContext={handlePlayInContext}
          />
        );
      case "artist":
        return (
          <ArtistPage
            id={route.id}
            heroKey={routeKey(route)}
            {...common}
            onPlayTrackList={handlePlayTrackList}
            onPlayInContext={handlePlayInContext}
          />
        );
      case "playlist":
        return (
          <PlaylistPage
            id={route.id}
            {...common}
            onPlayInContext={handlePlayInContext}
          />
        );
      case "station":
        return (
          <StationPage
            seed={route.seed}
            currentTrackUri={common.currentTrackUri}
            isCurrentTrackPlaying={common.isCurrentTrackPlaying}
            pendingPlayUri={common.pendingPlayUri}
            onTogglePlayback={common.onTogglePlayback}
            onAddToQueue={common.onAddToQueue}
          />
        );
      case "show":
      case "episode":
        return <DetailPlaceholder kind={route.kind} id={route.id} />;
      default:
        return null;
    }
  };

  const hasDetails = nav.detailRoutes.length > 0;

  // Stage intents. Under a dev fixture every one is inert: the fixture is a
  // still, and a click that fired an RPC at a server that isn't there would
  // toast an error over the frame being judged.
  const stageHandlers = stageFixture
    ? {
        onSignIn: noop,
        onCancel: noop,
        onCopyLink: noop,
        onRotatePhone: noop,
        onSignOut: noop,
        onOpenPrivacy: noop,
      }
    : {
        onSignIn: handleSignIn,
        onCancel: handleCancelSignIn,
        onCopyLink: handleCopyLink,
        onRotatePhone: handleRotatePhone,
        // Keep the confirm guard (aria.fm-so1): sign out costs a full OAuth
        // round trip to undo.
        onSignOut: () => setConfirmSignOut(true),
        onOpenPrivacy: handleOpenPrivacy,
      };

  // animating is true for the duration of a page-transition slide (nav owns
  // the timing). While set, translating cards drop their visible scrollbar so
  // the native thumb doesn't ride along with the translate. Width is held
  // constant separately by scrollbar-gutter:stable (see below), so this gate
  // is purely cosmetic now — it never causes a reflow.
  const reducedMotion = usePrefersReducedMotion();
  const animating = nav.transitioning;

  return (
    <div className="h-screen bg-background text-foreground font-sans flex flex-col overflow-hidden">
      {/* Signed out, the stage is the whole window (aria.fm-xzbk): no rail
          with nothing to navigate, no second sign-in in a footer. The
          modals below stay mounted in both states; Preferences and the
          palette are reachable from neither while signed out, and the
          sign-out confirm is how the blocked variant leaves. */}
      {showStage ? (
        <SignInStage
          state={
            stageFixture ??
            signin ?? {
              // Before the first snapshot lands: a silent rest frame with
              // no door, so the QR never draws for a listener that might
              // not exist. StartPhoneLink's answer replaces it in a frame.
              epoch: 0,
              seq: 0,
              phase: "idle",
              grants: { web_api: false, session: false },
              phone: { status: "off" },
            }
          }
          version={version}
          busy={busy}
          {...stageHandlers}
        />
      ) : (
      <>
      <div className="relative flex-1 flex min-h-0">
        <Sidebar
          className={unfolding ? "sidebar-unfold" : ""}
          collapsed={sidebarCollapsed}
          onToggleCollapsed={() =>
            setSidebarMode(sidebarCollapsed ? "expanded" : "rail")
          }
          version={version}
          primary={nav.primary}
          onNavigate={nav.reset}
          onOpenPalette={() => setCommandOpen(true)}
          onToggleQueue={() => setQueueOpen((v) => !v)}
          queueOpen={queueOpen}
          signedIn={signedIn}
          sessionState={session?.state ?? "idle"}
          cacheStats={cacheStats}
          busy={busy}
          onSignOut={() => setConfirmSignOut(true)}
          onOpenPreferences={() => setPreferencesOpen(true)}
        />

        {/* Below xs the docked sidebar is gone entirely (aria.fm-b0a4) — at
            that width 56px of rail is 12% of the window. Nav moves behind
            the BackBar's hamburger and opens as this overlay, which floats
            over the page instead of taking width from it. Every action
            closes it: a drawer you have to dismiss by hand is a drawer that
            eats the next tap. */}
        {navOpen && (
          <div
            className="absolute inset-0 z-50 flex xs:hidden"
            role="dialog"
            aria-modal="true"
            aria-label="Navigation"
          >
            <div
              className="absolute inset-0 bg-black/60"
              onClick={() => setNavOpen(false)}
            />
            <div className="relative h-full shadow-2xl">
              <Sidebar
                full
                onClose={() => setNavOpen(false)}
                version={version}
                primary={nav.primary}
                onNavigate={(p) => {
                  nav.reset(p);
                  setNavOpen(false);
                }}
                onOpenPalette={() => {
                  setCommandOpen(true);
                  setNavOpen(false);
                }}
                onToggleQueue={() => {
                  setQueueOpen((v) => !v);
                  setNavOpen(false);
                }}
                queueOpen={queueOpen}
                signedIn={signedIn}
                sessionState={session?.state ?? "idle"}
                cacheStats={cacheStats}
                busy={busy}
                onSignOut={() => setConfirmSignOut(true)}
                onOpenPreferences={() => {
                  setPreferencesOpen(true);
                  setNavOpen(false);
                }}
              />
            </div>
          </div>
        )}

        <div className="flex-1 min-w-0 flex flex-col">
          <ConnectionBanner
            session={session}
            onRetry={handleRetryConnect}
            busy={busy}
          />
          {!lyricsOpen && (
            <BackBar
              onOpenNav={() => setNavOpen(true)}
              onSearch={() => setCommandOpen(true)}
            />
          )}
          {/* Page content region. The base (Library/Search) stays mounted
              and scrolls in <main> so toggling between them — or popping
              back from a detail route — preserves scroll position, loaded
              data, and observers. Detail routes render as sliding cards over
              the base via PageStack; the base fades out + parallaxes left
              while a card covers it. The whole region hides for the lyrics
              overlay. */}
          <div
            // overflow-clip, not hidden: hidden makes this a scroll container
            // that scrollIntoView (from any page inside) can shift and the
            // wheel can't shift back — it held the whole stage, Library
            // included, cut off at the top until reload (aria.fm-fb7u).
            className="relative flex-1 min-h-0 overflow-clip"
            style={lyricsOpen ? { display: "none" } : undefined}
          >
            <main
              ref={mainRef}
              // sections-in for the unfold's 320ms: the library rises 6px
              // behind the sidebar sliding in (aria.fm-xzbk).
              className={`absolute inset-0 ${unfolding ? "sections-in" : ""}`}
              style={{
                // Cross-fade the base out while a detail card covers it (and
                // back in on pop-to-root). No transform — only the card moves.
                opacity: hasDetails ? 0 : 1,
                transition: reducedMotion ? "none" : PAGE_TRANSITION,
                // Drop the scrollbar while covered or mid-transition.
                overflowY: hasDetails || animating ? "hidden" : "auto",
                // Reserve the scrollbar gutter in every state. scrollbar-gutter
                // reserves the gutter whenever the element is a scroll container
                // (overflow auto/scroll/hidden alike — verified in this engine:
                // clientWidth is identical with the bar shown or hidden), so the
                // overflow auto<->hidden toggle above no longer changes content
                // width. Without it the page reflowed by the scrollbar's width
                // (~10px) at slide end — durations slid right, art looked zoomed.
                scrollbarGutter: "stable",
              }}
            >
              {/* A blocked account (Free / not on the allowlist,
                  aria.fm-i31 / aria.fm-089) never reaches this tree: it is
                  a sign-in phase now, and the stage shows it. */}
              <>
                  <div
                    style={{
                      display: nav.primary === "library" ? "block" : "none",
                    }}
                  >
                    <LibraryPage
                      scrollRoot={mainRef}
                      visible={nav.current.kind === "library"}
                      sessionState={session?.state ?? "idle"}
                      currentTrackUri={playback?.item?.uri}
                      isCurrentTrackPlaying={playback?.is_playing ?? false}
                      pendingPlayUri={pendingPlayUri}
                      onPlay={handlePlayFromLibrary}
                      onTogglePlayback={handleTogglePlayback}
                      onAddToQueue={handleAddToQueue}
                      onShuffle={handleShuffleLibrary}
                      onPlayUris={handlePlayUris}
                      onSearchCatalog={handleSearchCatalog}
                    />
                  </div>
                  <div
                    style={{
                      display: nav.primary === "search" ? "block" : "none",
                    }}
                  >
                    <SearchPage
                      visible={nav.current.kind === "search"}
                      seed={searchSeed}
                      currentTrackUri={playback?.item?.uri}
                      isCurrentTrackPlaying={playback?.is_playing ?? false}
                      pendingPlayUri={pendingPlayUri}
                      onPlayTrack={handlePlayTrack}
                      onTogglePlayback={handleTogglePlayback}
                      onAddToQueue={handleAddToQueue}
                    />
                  </div>
              </>
            </main>
            <PageStack
              routes={nav.detailRoutes}
              animating={animating}
              renderRoute={renderDetail}
            />
          </div>
          {lyricsOpen && (
            <div className="flex-1 min-h-0 flex flex-col">
              <LyricsPage
                track={playback?.item ?? undefined}
                progressMs={playback?.progress_ms ?? 0}
                isPlaying={playback?.is_playing ?? false}
              />
            </div>
          )}
        </div>

        <QueuePanel open={queueOpen} onClose={() => setQueueOpen(false)} />
      </div>

      <NowPlayingBar
        playback={playback}
        transport={transport}
        onTogglePlayback={handleTogglePlayback}
        onPrev={handlePrev}
        onNext={handleNext}
        onSeek={handleSeek}
        onVolume={handleVolume}
        onSetShuffle={handleSetShuffle}
        onSetRepeat={handleSetRepeat}
        onToggleQueue={() => setQueueOpen((v) => !v)}
        onToggleLyrics={() => setLyricsOpen((v) => !v)}
        lyricsOpen={lyricsOpen}
      />
      </>
      )}

      {confirmSignOut && (
        <SignOutConfirm
          busy={busy}
          onCancel={() => setConfirmSignOut(false)}
          onConfirm={() => {
            setConfirmSignOut(false);
            void handleSignOut();
          }}
        />
      )}

      <PreferencesModal
        open={preferencesOpen}
        onClose={() => {
          setPreferencesOpen(false);
          // Re-fetch the sidebar denominator after the modal closes —
          // covers both Apply and Clear Cache exits.
          backend.GetCacheStats().then(setCacheStats).catch(() => {});
        }}
      />

      {/* Gated on signedIn so a first launch shows one thing: the stage
          (aria.fm-xzbk). The notes wait, and fire once the library is up. */}
      {whatsNew && signedIn && (
        <WhatsNewModal
          notes={whatsNew}
          onClose={() => {
            setWhatsNew(null);
            // Every dismiss path (escape, click-outside, X) records the
            // version as seen so the modal fires once per version.
            backend.DismissWhatsNew().catch(() => {});
          }}
        />
      )}

      <CommandPalette
        open={commandOpen}
        onClose={() => setCommandOpen(false)}
        onPlayTrack={handlePlayTrack}
        onPlayLibraryTrack={handlePlayFromLibrary}
        onQueueTrack={handleAddToQueue}
        onNavigate={nav.navigate}
        onSeeAllResults={handleSearchCatalog}
        onGoPrimary={nav.reset}
        onShuffle={handleShuffleLibrary}
        onOpenQueue={() => setQueueOpen(true)}
        onOpenPreferences={() => setPreferencesOpen(true)}
        onSignOut={() => setConfirmSignOut(true)}
      />

    </div>
  );
}

// restartRequest is the frontend half of app.resumeOptions (aria.fm-2ve) for
// a snapshot the backend no longer has (aria.fm-ry1t): album, playlist and
// collection contexts restart at the track inside the context so Next keeps
// advancing through it; anything else (an artist, a bare URI list, no
// context) restarts the track on its own. Position is the last one the dead
// process reported, at most one emitLoop tick (2s) behind the audio.
function restartRequest(pb: PlaybackState): PlayRequest {
  const uri = pb.item?.uri ?? "";
  const position_ms = Math.max(0, pb.progress_ms ?? 0);
  const ctx = pb.context;
  if (
    ctx?.uri &&
    (ctx.type === "album" || ctx.type === "playlist" || ctx.type === "collection")
  ) {
    return { context_uri: ctx.uri, offset_uri: uri, position_ms };
  }
  return { uris: [uri], position_ms };
}

// Stub for detail routes (album, artist, playlist, show, episode) until
// M2.2+ ships the real pages. Renders the route's kind+id so manual
// testing of the nav stack (push, back, scroll restore) has something
// visible to confirm against.
function DetailPlaceholder({ kind, id }: { kind: string; id: string }) {
  return (
    <div className="px-6 py-6">
      <header className="mb-6">
        <p className="text-[10px] uppercase tracking-widest text-muted-foreground/60">
          {kind}
        </p>
        <h1 className="text-2xl font-light mt-1">Coming soon</h1>
        <p className="text-xs text-muted-foreground/80 mt-1 font-mono">
          id: {id}
        </p>
      </header>
      <p className="text-sm text-muted-foreground">
        This {kind} page lands in a follow-up. Press Esc or Alt+← to go back.
      </p>
    </div>
  );
}
