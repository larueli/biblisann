import type * as React from "react";

/** What a screen shows when there is nothing yet: a short explanation and, if possible, a next step. */
export function EmptyState({
  icon,
  message,
  children,
}: {
  icon: React.ReactNode;
  message: string;
  children?: React.ReactNode;
}) {
  return (
    <div className="flex flex-col items-center gap-3 rounded-xl border border-dashed border-line bg-surface px-6 py-10 text-center">
      <span className="rounded-full bg-accent-soft p-3 text-accent">{icon}</span>
      <p className="text-subtle">{message}</p>
      {children}
    </div>
  );
}
