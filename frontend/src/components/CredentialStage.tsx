// Shown instead of everything else when this window has no valid credential
// for aria.fm's background service (aria.fm-hl3n.6): every call would be
// refused, so the sign-in button couldn't work. The shell normally hands the
// credential over; this is for a browser on a hand-started server opened
// without its printed link, or a page the shell refused it to. No button:
// nothing in this window can fix it.

const COPY = {
  headline: "This window isn't connected to aria.fm.",
  sub: "Open aria.fm from the app. If you started its server yourself, use the link it printed.",
};

export function CredentialStage() {
  return (
    <div className="relative flex h-full min-h-0 flex-1 flex-col overflow-hidden bg-background text-foreground">
      <div aria-hidden className="signin-light" />
      <div className="relative flex h-10 flex-shrink-0 items-center px-4 [[data-aria-shell=darwin]_&]:h-auto [[data-aria-shell=darwin]_&]:pt-10 [[data-aria-shell=darwin]_&]:pb-2">
        <h1 className="font-wordmark text-xl font-normal tracking-tight">
          aria<span className="text-primary">.fm</span>
        </h1>
      </div>
      <main className="relative flex flex-1 flex-col justify-center px-12">
        <div className="max-w-xl">
          <h2 className="text-3xl font-normal tracking-tight">{COPY.headline}</h2>
          <p className="mt-4 text-muted-foreground">{COPY.sub}</p>
        </div>
      </main>
    </div>
  );
}
