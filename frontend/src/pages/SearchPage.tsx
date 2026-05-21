import { Search } from "lucide-react";

// Stub for M1.D.5 (aria.fm-y9t.5). Filled with input + kind tabs + result
// lists/grids.
export function SearchPage() {
  return (
    <div className="h-full flex flex-col items-center justify-center text-neutral-600 gap-3">
      <Search size={32} />
      <p className="text-sm">Search page</p>
      <p className="text-xs text-neutral-700">M1.D.5 will land here.</p>
    </div>
  );
}
