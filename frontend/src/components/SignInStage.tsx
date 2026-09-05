import { LogIn } from "lucide-react";
import { Monogram } from "./Monogram";

// The signed-out stage (aria.fm-h9f9): the first screen anyone sees, drawn as
// one composed surface instead of the signed-in chrome with the furniture
// switched off. The screen it replaces rendered EmptyState — the same
// component that says "no search results" — inside a live shell whose sidebar
// could not be used, which reads as a broken app rather than an invitation.
// Before sign-in there is no chrome, because there is no app yet.
//
// The brand band is the fixed point: the same 40px band, 16px inset and 20px
// wordmark the Sidebar uses, so when sign-in lands the sidebar unfolds beneath
// a mark that has not moved.
//
// Pure: renders from props and reports intent through onSignIn. No backend
// call lives here.

export interface SignInStageProps {
  version: string;
  busy: boolean;
  onSignIn: () => void;
}

// Copy sits in one table so a future state can't drift from this one by a
// word.
//
// The sub does exactly one job: set the Premium expectation before someone
// spends a captcha and an emailed code discovering the block. It deliberately
// says nothing about Connect or devices — that's how aria works, not what the
// person at this screen has to decide, and describing it raises the questions
// it looks like it's answering.
//
// The fine print names both consents, in order, and says what the second one
// is called. That is not the same as explaining the plumbing: the second
// screen is branded "Spotify for Desktop", a name the person has no reason to
// expect, so being told only that it "allows playback" leaves them approving
// something that looks unrelated — every reason to abort a sign-in that is
// working correctly. Naming it is what stops that, and saying the flow ends
// back in aria.fm is what stops them going looking for the Spotify app.
const COPY = {
  headline: "Bring your Spotify here.",
  sub: "You'll need a Spotify Premium account.",
  primary: "Continue with Spotify",
  fine: "Opens in your browser.",
};

export function SignInStage({ version, busy, onSignIn }: SignInStageProps) {
  return (
    <div className="relative flex h-full min-h-0 flex-1 flex-col overflow-hidden bg-background text-foreground">
      <div aria-hidden className="signin-light" />

      {/* Sidebar's exact band geometry, darwin inset included — minus its
          bottom border, which here would draw a rule across the whole
          window. */}
      <div className="relative flex h-10 flex-shrink-0 items-center px-4 [[data-aria-shell=darwin]_&]:h-auto [[data-aria-shell=darwin]_&]:pt-10 [[data-aria-shell=darwin]_&]:pb-2">
        <h1 className="font-wordmark text-xl font-normal tracking-tight">
          aria<span className="text-primary">.fm</span>
        </h1>
      </div>

      <main className="relative flex min-h-0 flex-1 items-center px-[clamp(32px,10%,132px)]">
        {/* The mark is ground, not a second object: at half this size it
            competed with the headline for the same horizontal band. Both
            offsets are shares of its OWN box, because transform percentages
            resolve against the element rather than the container —
            X: dotShift moves ink but not the SVG box (95 * 0.264630 = 25.14
               of a 256 viewBox = 9.82% of the rendered width), so without it
               the mark sits left of what its right edge implies.
            Y: sized from width but pinned by `top` (a share of height), it
               stopped bleeding as the window narrowed and became a floating
               object again. Anchored to the bottom, the crop holds at every
               aspect ratio. */}
        <Monogram
          dotShift={95}
          className="signin-mark pointer-events-none absolute bottom-0 right-[1%] h-auto w-[min(56%,690px)] translate-x-[9.82%] translate-y-[31%]"
        />

        <div className="relative max-w-[46ch]">
          <h2 className="mb-[18px] text-[clamp(30px,3.9vw,50px)] font-light leading-[1.04] tracking-[-0.028em] text-balance">
            {COPY.headline}
          </h2>
          <p className="mb-[30px] max-w-[44ch] text-[15px] leading-[1.55] text-muted-foreground">
            {COPY.sub}
          </p>
          <button
            onClick={onSignIn}
            disabled={busy}
            className="inline-flex h-10 items-center gap-2.5 rounded-full bg-primary pl-[18px] pr-5 text-sm font-medium tracking-[-0.01em] text-primary-foreground transition-colors duration-200 hover:bg-primary-hover disabled:opacity-40 motion-reduce:transition-none"
          >
            <LogIn size={15} />
            {COPY.primary}
          </button>
          <p className="mt-4 max-w-[42ch] text-xs leading-[1.5] text-muted-foreground/70">
            {COPY.fine}
          </p>
        </div>
      </main>

      <footer className="relative flex flex-shrink-0 items-center px-[clamp(32px,10%,132px)] pb-[22px] text-[11.5px] text-muted-foreground/55">
        {version}
      </footer>
    </div>
  );
}
