import { LogIn } from "lucide-react";
import { Monogram } from "./Monogram";

// The signed-out stage (aria.fm-h9f9): one composed surface with no app
// chrome, since a disabled shell reads as a broken app.
//
// The brand band matches the Sidebar's geometry exactly, so when sign-in
// lands the sidebar unfolds beneath a mark that has not moved.
//
// Pure: renders from props and reports intent through onSignIn.

export interface SignInStageProps {
  version: string;
  busy: boolean;
  onSignIn: () => void;
}

// The sub sets the Premium expectation before someone spends a captcha and an
// emailed code discovering the block. It deliberately says nothing about
// Connect or devices.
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
        {/* The mark is ground, not a second object. Transform percentages
            resolve against its OWN box:
            X: dotShift moves ink but not the SVG box (95 * 0.264630 = 25.14
               of a 256 viewBox = 9.82% of the rendered width).
            Y: anchored to the bottom so the crop holds at every aspect
               ratio. */}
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
