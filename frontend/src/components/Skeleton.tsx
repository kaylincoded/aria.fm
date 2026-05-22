// Loading placeholders that mirror the shape of TrackRow and the
// search-grid cards so layout doesn't jump when real data lands.

export function SkeletonRow() {
  return (
    <div className="flex items-center gap-3 px-2 py-1.5 rounded animate-pulse">
      <div className="w-10 h-10 rounded-sm bg-secondary flex-shrink-0" />
      <div className="min-w-0 flex-1 flex flex-col gap-1.5">
        <div className="h-3 w-1/2 bg-secondary rounded" />
        <div className="h-2.5 w-1/3 bg-secondary/60 rounded" />
      </div>
      <div className="hidden md:block h-3 w-32 bg-secondary/40 rounded" />
      <div className="h-3 w-10 bg-secondary/40 rounded" />
    </div>
  );
}

export function SkeletonRows({ count = 8 }: { count?: number }) {
  return (
    <div className="flex flex-col gap-0.5">
      {Array.from({ length: count }, (_, i) => (
        <SkeletonRow key={i} />
      ))}
    </div>
  );
}

export function SkeletonCard({ rounded = false }: { rounded?: boolean }) {
  return (
    <div className="animate-pulse">
      <div
        className={`aspect-square bg-secondary shadow-lg ${
          rounded ? "rounded-full" : "rounded"
        }`}
      />
      <div className="h-3 w-3/4 bg-secondary mt-2 rounded" />
      <div className="h-2.5 w-1/2 bg-secondary/60 mt-1.5 rounded" />
    </div>
  );
}

export function SkeletonGrid({
  count = 10,
  rounded = false,
}: {
  count?: number;
  rounded?: boolean;
}) {
  return (
    <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-4">
      {Array.from({ length: count }, (_, i) => (
        <SkeletonCard key={i} rounded={rounded} />
      ))}
    </div>
  );
}
