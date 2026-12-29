import type { ReactNode } from "react";

interface ScrollTableProps {
  label: string;
  children: ReactNode;
}

export function ScrollTable({ label, children }: ScrollTableProps) {
  return (
    <div role="region" aria-label={label} tabIndex={0} className="overflow-x-auto">
      <table className="w-full text-sm">{children}</table>
    </div>
  );
}
