import type { ReactNode } from "react";

interface Props {
  icon?: ReactNode;
  title: string;
  hint?: string;
  action?: ReactNode;
}

export function EmptyState({ icon, title, hint, action }: Props) {
  return (
    <div className="flex flex-col items-center justify-center gap-3 py-16 px-6 text-center">
      {icon && <div className="text-muted-foreground/40">{icon}</div>}
      <p className="text-sm text-foreground/80">{title}</p>
      {hint && (
        <p className="text-xs text-muted-foreground/60 max-w-sm leading-relaxed">
          {hint}
        </p>
      )}
      {action && <div className="mt-1">{action}</div>}
    </div>
  );
}
