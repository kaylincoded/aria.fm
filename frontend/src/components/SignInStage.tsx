import { useEffect } from "react";
import { Check, Copy, LogIn, LogOut, RefreshCw, User, X } from "lucide-react";
import { KeyCaps } from "./KeyCaps";
import { Monogram } from "./Monogram";
import { QrCode } from "./QrCode";
import type { SignInState } from "../types/ui";

// The signed-out stage (aria.fm-xzbk, phone door aria.fm-xzbk.2): the one
// screen every user sees first, drawn as a single composed surface instead
// of the signed-in chrome with the furniture missing. Two doors — the
// computer (one rose pill, a plain sentence that announces both Spotify
// consents) and the phone (a QR for the Spotify account already on it).
//
// Pure: everything here renders from one SignInState snapshot and reports
// intent through the callbacks. No backend call lives in this file, which is
// what lets `?stage=<fixture>` render every frame on a plain Vite dev server
// with no sidecar at all (see dev/stageFixtures.ts).
//
// The brand band is the fixed point: same 40px band, same 16px inset and
// 20px wordmark as the sidebar, so when sign-in lands the sidebar unfolds
// under a mark that has not moved.

export type StageInvite =
  | "rest"
  | "rest-half"
  | "wait1"
  | "wait2"
  | "linked"
  | "blocked-premium"
  | "blocked-registration";
export type StageDoor =
  | "hidden"
  | "empty"
  | "waiting"
  | "scanned"
  | "linked"
  | "unreachable";

// stageViewFor is the whole render table in one place, and total: every
// snapshot maps to exactly one invite and one door, so a frame the brief
// never mocked (half-signed, scanned, inline error) still has a defined
// rendering instead of falling through to the nearest lookalike.
export function stageViewFor(s: SignInState): {
  invite: StageInvite;
  door: StageDoor;
  doorDimmed: boolean;
} {
  let invite: StageInvite;
  switch (s.phase) {
    case "blocked":
      invite =
        s.account?.blocked === "not-registered"
          ? "blocked-registration"
          : "blocked-premium";
      break;
    case "step-1":
      invite = "wait1";
      break;
    case "step-2":
      invite = s.phone.status === "linked" ? "linked" : "wait2";
      break;
    default:
      // idle — and done, which the App never hands to the stage but which
      // must still map somewhere for the function to be total.
      invite = s.grants.web_api ? "rest-half" : "rest";
  }
  let door: StageDoor;
  switch (s.phase) {
    case "blocked":
    case "done":
      // Blocked: nothing left on the phone door — grant 1 is held but
      // unusable, and a live QR (or a stale "linked" card) under "Can't
      // continue" would invite a scan that can only fail (aria.fm-xzbk.2).
      // Done never reaches the stage; mapped hidden for totality.
      door = "hidden";
      break;
    default:
      switch (s.phone.status) {
        case "unavailable":
          door = "hidden";
          break;
        case "off":
          // No listener. While idle there is nothing to show; mid-flow the
          // card stays as a dashed tile so the layout doesn't jump when
          // grant 1 lands and the listener closes.
          door = s.phase === "idle" ? "hidden" : "empty";
          break;
        default:
          door = s.phone.status;
      }
  }
  const doorDimmed =
    (s.phase === "step-1" || s.phase === "step-2") && door !== "linked";
  return { invite, door, doorDimmed };
}

export interface SignInStageProps {
  state: SignInState;
  version: string;
  busy: boolean;
  onSignIn: () => void;
  onCancel: () => void;
  onCopyLink: (url: string) => void;
  onRotatePhone: () => void;
  onSignOut: () => void;
  onOpenPrivacy: () => void;
}

// Copy lives in one table so a frame can't drift from the brief by a word.
// Register: short declaratives, no exclamation marks, buttons say what
// happens next.
const COPY = {
  eyebrow: "Sign in",
  eyebrowBlocked: "Can't continue",
  headline: "Bring your Spotify here.",
  headlinePremium: "Spotify Premium is required.",
  headlineRegistration: "This account isn't set up for aria.fm yet",
  sub: "aria.fm plays through your Spotify Premium account and shows up with your other devices, like a speaker. Nothing to install on your phone.",
  subPremium:
    "aria.fm plays audio through Spotify's device protocol, which only Premium accounts can use.",
  subRegistration:
    "aria.fm is in Spotify's limited-access mode, so each account has to be added to its allowlist first. Ask the maintainer to add your Spotify account, then sign in again.",
  primary: "Continue with Spotify",
  fine: "Opens your browser. Spotify asks twice: once for your library, once for playback.",
  fineHalf: "One more: Spotify asks to allow playback.",
  step1: "Library",
  step2: "Playback",
  wait1: "Waiting for your browser…",
  wait1Sub: "Approve aria.fm on the Spotify page that just opened.",
  wait2: "One more: allow playback.",
  wait2Sub:
    "Spotify opened a second page. This one lets aria.fm act as a device.",
  linkedSub:
    "Finishing on this computer: approve the Spotify page that just opened.",
  cancel: "Cancel",
  copyLink: "Copy link",
  door: "Or scan with your phone.",
  doorSub:
    "Sign in with the Spotify app you already use. Phone and computer on the same Wi‑Fi.",
  doorUnreachSub:
    "Your phone finished with Spotify but couldn't reach this computer. Same Wi‑Fi?",
  linkedDoorSub: "Playback still needs one approval here on this computer.",
  statusWaiting: "Waiting for a scan",
  statusLinked: "Phone connected",
  statusUnreach: "Couldn't reach this computer",
  newCode: "New code",
  blockedAction: "Sign out and use another account",
  footPremium: "Spotify Premium required",
  footPrivacy: "Privacy",
} as const;

// Ghost button: the quiet secondary in the brief (30px pill, 12px, no
// border). Colour-only hover — no transform, this is a browse surface.
const GHOST =
  "inline-flex h-[30px] items-center gap-1.5 rounded-full px-3 text-xs text-muted-foreground/85 transition-colors hover:bg-muted/80 hover:text-foreground disabled:opacity-40 disabled:hover:bg-transparent disabled:hover:text-muted-foreground/85 disabled:cursor-not-allowed";

const STATUS =
  "flex items-center gap-2 pt-0.5 font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground/80";

export function SignInStage({
  state,
  version,
  busy,
  onSignIn,
  onCancel,
  onCopyLink,
  onRotatePhone,
  onSignOut,
  onOpenPrivacy,
}: SignInStageProps) {
  const { invite, door, doorDimmed } = stageViewFor(state);
  const idle = state.phase === "idle";

  // Enter continues, locally: App's global shortcuts are gated on signedIn,
  // and while signed out nothing else on screen wants the key. Skipped when
  // the target is a control (its own click handles it — a focused pill
  // would otherwise fire twice) or editable.
  useEffect(() => {
    if (!idle || busy) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Enter" || e.metaKey || e.ctrlKey || e.altKey) return;
      const t = e.target as HTMLElement | null;
      if (
        t &&
        (t.tagName === "BUTTON" ||
          t.tagName === "A" ||
          t.tagName === "INPUT" ||
          t.tagName === "TEXTAREA" ||
          t.isContentEditable)
      )
        return;
      e.preventDefault();
      onSignIn();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [idle, busy, onSignIn]);

  const blocked = invite === "blocked-premium" || invite === "blocked-registration";
  const doorShown = door !== "hidden";

  return (
    <div className="relative flex h-full min-h-0 flex-1 flex-col overflow-hidden bg-background text-foreground">
      {/* One light source, behind the phone card, then a wide vignette so
          the corners fall off. Deliberate and single. With the door hidden
          the glow recentres so it isn't lighting an empty slot. */}
      <div
        aria-hidden
        className={`pointer-events-none absolute inset-0 ${
          doorShown ? "glow-door" : "glow-center"
        }`}
      />

      {/* Brand band — Sidebar's exact geometry, darwin inset included. */}
      <div className="relative flex h-10 flex-shrink-0 items-center px-4 [[data-aria-shell=darwin]_&]:h-auto [[data-aria-shell=darwin]_&]:pt-10 [[data-aria-shell=darwin]_&]:pb-2">
        <h1 className="font-wordmark text-xl font-normal tracking-tight">
          aria<span className="text-primary">.fm</span>
        </h1>
      </div>

      <div className="relative grid min-h-0 flex-1 place-items-center overflow-y-auto px-16 py-6">
        <div
          className={`grid w-full items-center gap-12 md:gap-24 ${
            doorShown
              ? "max-w-[980px] grid-cols-1 md:grid-cols-[minmax(0,1fr)_320px]"
              : "max-w-[620px] grid-cols-1"
          }`}
        >
          {/* ---- Left door: the computer ---- */}
          <div>
            <div
              className={`font-mono text-[10px] uppercase tracking-[0.14em] ${
                blocked ? "text-warning" : "text-muted-foreground/80"
              }`}
            >
              {blocked ? COPY.eyebrowBlocked : COPY.eyebrow}
            </div>
            <h2 className="mb-3.5 mt-3 text-[44px] font-light leading-[1.08] tracking-[-0.02em] text-balance">
              {invite === "blocked-premium"
                ? COPY.headlinePremium
                : invite === "blocked-registration"
                  ? COPY.headlineRegistration
                  : COPY.headline}
            </h2>

            {invite === "rest" || invite === "rest-half" ? (
              <>
                <p className="mb-7 max-w-[42ch] text-[15px] leading-[1.55] text-muted-foreground">
                  {COPY.sub}
                </p>
                {/* w-fit: KeyCaps carries ml-auto for its sidebar rows, which
                    in a full-width flex row would shove the cap to the far
                    edge of the invite. */}
                <div className="flex w-fit items-center gap-3">
                  <button
                    onClick={onSignIn}
                    disabled={busy}
                    className="inline-flex h-10 items-center gap-2.5 rounded-full bg-primary pl-[18px] pr-5 text-sm font-medium tracking-[-0.01em] text-primary-foreground transition-[scale,background-color] duration-200 ease-[cubic-bezier(0.34,1.56,0.64,1)] hover:bg-primary-hover active:scale-[0.98] disabled:opacity-40 motion-reduce:transition-none"
                  >
                    <LogIn size={15} />
                    {COPY.primary}
                  </button>
                  <KeyCaps keys={["↵"]} chordless />
                </div>
                <p
                  className={`mt-3.5 min-h-[3.375rem] max-w-[40ch] text-xs leading-[1.5] ${
                    state.error ? "text-warning" : "text-muted-foreground/80"
                  }`}
                  role={state.error ? "alert" : undefined}
                >
                  {state.error
                    ? state.error.message
                    : invite === "rest-half"
                      ? COPY.fineHalf
                      : COPY.fine}
                </p>
              </>
            ) : blocked ? (
              <>
                <p className="mb-7 max-w-[42ch] text-[15px] leading-[1.55] text-muted-foreground">
                  {invite === "blocked-premium"
                    ? state.account?.display_name
                      ? `${COPY.subPremium} You're signed in as ${state.account.display_name} (Free).`
                      : COPY.subPremium
                    : COPY.subRegistration}
                </p>
                <div className="-ml-3 flex items-center gap-1.5">
                  <button onClick={onSignOut} disabled={busy} className={GHOST}>
                    <LogOut size={12} />
                    {COPY.blockedAction}
                  </button>
                </div>
              </>
            ) : (
              <>
                <Stepper current={invite === "wait1" ? 1 : 2} />
                <div className="flex items-center gap-3" role="status">
                  <span
                    aria-hidden
                    className="size-4 flex-shrink-0 animate-spin rounded-full border-[1.5px] border-muted-foreground/25 border-t-foreground motion-reduce:animate-none"
                  />
                  <span className="text-[15px] text-foreground">
                    {invite === "wait1" ? COPY.wait1 : COPY.wait2}
                  </span>
                </div>
                <p className="mt-3.5 max-w-[40ch] text-xs leading-[1.5] text-muted-foreground/80">
                  {invite === "wait1"
                    ? COPY.wait1Sub
                    : invite === "linked"
                      ? COPY.linkedSub
                      : COPY.wait2Sub}
                </p>
                <div className="-ml-3 mt-4 flex items-center gap-1.5">
                  <button onClick={onCancel} className={GHOST}>
                    <X size={12} />
                    {COPY.cancel}
                  </button>
                  <button
                    onClick={() => onCopyLink(state.attempt?.url ?? "")}
                    disabled={!state.attempt?.url}
                    className={GHOST}
                  >
                    <Copy size={12} />
                    {COPY.copyLink}
                  </button>
                </div>
              </>
            )}
          </div>

          {/* ---- Right door: the phone ---- */}
          {doorShown && (
            <PhoneDoor
              door={door}
              dimmed={doorDimmed}
              linkUrl={state.phone.link_url ?? ""}
              displayName={state.account?.display_name ?? ""}
              onRotatePhone={onRotatePhone}
            />
          )}
        </div>
      </div>

      {/* Footer: Premium as a standing fact, not the tail of a hint, on the
          same band that holds the build number. */}
      <div className="relative flex h-10 flex-shrink-0 items-center justify-between px-4 text-xs text-muted-foreground/80">
        <span>
          {COPY.footPremium}
          <span className="mx-2">·</span>
          <button
            onClick={onOpenPrivacy}
            className="transition-colors hover:text-foreground"
          >
            {COPY.footPrivacy}
          </button>
        </span>
        <span className="font-mono text-[10px] tracking-[0.12em] text-muted-foreground/80">
          v{version.replace(/^v/i, "")}
        </span>
      </div>
    </div>
  );
}

// Numbered because the two consents are a real sequence; 1 turns into a
// check once the library grant is in, so step 2 reads as "one more", not
// "another".
function Stepper({ current }: { current: 1 | 2 }) {
  const n =
    "grid size-[18px] place-items-center rounded-full border text-[9px]";
  return (
    <div className="mb-[18px] flex items-center gap-2.5 font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground/60">
      <span
        className={`flex items-center gap-2 ${
          current === 1 ? "text-foreground" : "text-muted-foreground"
        }`}
      >
        <span
          className={`${n} ${
            current === 1
              ? "border-primary bg-primary text-white"
              : "border-muted-foreground/50 text-foreground"
          }`}
        >
          {current === 1 ? "1" : <Check size={9} strokeWidth={3} />}
        </span>
        {COPY.step1}
      </span>
      <span className="h-px w-7 bg-border" />
      <span
        className={`flex items-center gap-2 ${
          current === 2 ? "text-foreground" : ""
        }`}
      >
        <span
          className={`${n} ${
            current === 2
              ? "border-primary bg-primary text-white"
              : "border-border text-muted-foreground/80"
          }`}
        >
          2
        </span>
        {COPY.step2}
      </span>
    </div>
  );
}

function PhoneDoor({
  door,
  dimmed,
  linkUrl,
  displayName,
  onRotatePhone,
}: {
  door: Exclude<StageDoor, "hidden">;
  dimmed: boolean;
  linkUrl: string;
  displayName: string;
  onRotatePhone: () => void;
}) {
  const tile =
    "relative grid aspect-square w-full place-items-center rounded-md";
  return (
    <div
      className={`flex w-full max-w-[320px] flex-col gap-3.5 rounded-lg border border-border bg-card p-5 ${
        dimmed ? "opacity-35" : ""
      }`}
      // inert (not just aria-hidden) while dimmed: a dimmed door is a dead
      // card mid-flow, and a focusable "New code" inside it would be tappable
      // by keyboard on something the user can't afford to lose (aria.fm-xzbk.2).
      inert={dimmed || undefined}
    >
      {door === "linked" ? (
        <>
          <div className={`${tile} border border-dashed border-border`}>
            {/* Gradient stand-in, not the account image: the phone flow
                installs grant 1 a moment before /v1/me answers, and a
                placeholder that later swaps for a photo reads as a glitch. */}
            <div className="grid size-14 place-items-center rounded-full bg-[linear-gradient(135deg,hsl(350_40%_30%),hsl(0_0%_20%))] text-[22px] font-light text-foreground">
              {displayName ? (
                displayName.trim().charAt(0).toUpperCase()
              ) : (
                <User size={22} strokeWidth={1.5} />
              )}
            </div>
          </div>
          <div>
            <h3 className="mb-1 text-[15px] font-normal leading-[1.3] tracking-[-0.01em] text-foreground">
              {displayName
                ? `Signed in as ${displayName} on your phone.`
                : "Signed in on your phone."}
            </h3>
            <p className="text-xs leading-[1.5] text-muted-foreground/85">
              {COPY.linkedDoorSub}
            </p>
          </div>
          <div className={STATUS} role="status">
            <span className="size-1.5 rounded-full bg-primary" />
            {COPY.statusLinked}
          </div>
        </>
      ) : door === "empty" ? (
        <>
          <div className={`${tile} border border-dashed border-border`} />
          <div>
            <h3 className="mb-1 text-[15px] font-normal leading-[1.3] tracking-[-0.01em] text-foreground">
              {COPY.door}
            </h3>
            <p className="text-xs leading-[1.5] text-muted-foreground/85">
              {COPY.doorSub}
            </p>
          </div>
          {/* The live door's status slot, invisible, so the card keeps its
              height: grant 1 landing (empty → linked) must not shrink the
              layout under the headline (aria.fm-xzbk.2). */}
          <div className={`${STATUS} invisible`} aria-hidden>
            <span className="size-1.5 rounded-full" />
          </div>
        </>
      ) : (
        <>
          <div className={`${tile} bg-foreground p-3.5`}>
            {linkUrl && <QrCode value={linkUrl} className="block h-full w-full" />}
            {/* Monogram knockout: a sibling over the code, tolerated by
                error-correction H. Signs the code as ours before the phone
                reads it. */}
            <div className="absolute left-1/2 top-1/2 grid size-[54px] -translate-x-1/2 -translate-y-1/2 place-items-center rounded-[10px] bg-foreground">
              <Monogram size={40} className="text-card" />
            </div>
          </div>
          <div>
            <h3 className="mb-1 text-[15px] font-normal leading-[1.3] tracking-[-0.01em] text-foreground">
              {COPY.door}
            </h3>
            <p className="text-xs leading-[1.5] text-muted-foreground/85">
              {door === "unreachable" ? COPY.doorUnreachSub : COPY.doorSub}
            </p>
          </div>
          {door === "unreachable" ? (
            <div
              className={`${STATUS} justify-between gap-3 leading-[1.4] flex-wrap`}
              role="status"
            >
              <span className="flex items-center gap-2 whitespace-nowrap">
                <span className="size-1.5 flex-shrink-0 rounded-full bg-warning" />
                {COPY.statusUnreach}
              </span>
              {!dimmed && (
                <button
                  onClick={onRotatePhone}
                  className={`${GHOST} -mr-2 h-[22px] flex-shrink-0 whitespace-nowrap px-2 text-[10px] normal-case tracking-normal`}
                >
                  <RefreshCw size={11} />
                  {COPY.newCode}
                </button>
              )}
            </div>
          ) : (
            <div className={STATUS} role="status">
              {/* waiting breathes; scanned goes solid — the phone has
                  the code, the desktop is waiting on the bounce. */}
              <span
                className={`size-1.5 rounded-full bg-muted-foreground/60 ${
                  door === "waiting"
                    ? "animate-pulse motion-reduce:animate-none"
                    : ""
                }`}
              />
              {COPY.statusWaiting}
            </div>
          )}
        </>
      )}
    </div>
  );
}
