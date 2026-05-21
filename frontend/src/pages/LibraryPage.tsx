import { Library } from "lucide-react";

// Stub for M1.D.4 (aria.fm-y9t.4). Filled with saved tracks + infinite scroll
// using TrackRow (M1.D.3).
export function LibraryPage() {
  return (
    <div className="h-full flex flex-col items-center justify-center text-neutral-600 gap-3">
      <Library size={32} />
      <p className="text-sm">Library page</p>
      <p className="text-xs text-neutral-700">M1.D.4 will land here.</p>
    </div>
  );
}
