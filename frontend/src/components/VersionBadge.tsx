/** `v3`: which bounce of the demo this is. */
export function VersionBadge({ number, className = "" }: { number: number; className?: string }) {
  return (
    <span
      className={`inline-flex h-5 shrink-0 items-center rounded-sm border border-line px-1.5 text-xs font-semibold tabular-nums text-muted ${className}`}
    >
      <span className="sr-only">version </span>
      <span aria-hidden="true">v</span>
      {number}
    </span>
  );
}
