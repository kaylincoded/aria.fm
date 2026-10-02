// Shown instead of everything else when this window has no valid credential
// for aria.fm's background service (aria.fm-hl3n.6). Without it every call is
// refused, so the sign-in stage would be a lie: its button can't work.
//
// In the app this should never appear: the shell hands the credential over.
// It's for a browser opened against a hand-started server without the link
// it printed, or a page the shell declined to hand the credential to.
//
// Same brand band and light as SignInStage, so it reads as aria.fm saying
// something, not as a crash. No button: nothing in this window can fix it.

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
