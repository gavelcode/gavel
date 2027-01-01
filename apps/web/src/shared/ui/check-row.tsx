import { Check, X } from "lucide-react";
import { cn } from "@/shared/lib/utils";

interface CheckRowProps {
  label: string;
  status: "pass" | "fail" | "warn";
  value: string;
  statusLabel?: string;
  figures?: string[];
}

export function CheckRow({
  label,
  status,
  value,
  statusLabel,
  figures = [],
}: CheckRowProps) {
  return (
    <div className="border-b border-border">
      <div className="flex items-center gap-3 py-2.5">
        <div
          className={cn(
            "grid h-[18px] w-[18px] place-items-center rounded-full",
            status === "pass" && "bg-success/20 text-success",
            status === "fail" && "bg-danger/20 text-danger",
            status === "warn" && "bg-warning/20 text-warning",
          )}
        >
          {status === "pass" ? (
            <Check className="h-2.5 w-2.5" />
          ) : (
            <X className="h-2.5 w-2.5" />
          )}
        </div>
        <span className="flex-1 text-xs">{label}</span>
        {statusLabel && (
          <span
            className={cn(
              "text-xs font-medium",
              status === "pass" && "text-success",
              status === "fail" && "text-danger",
              status === "warn" && "text-warning",
            )}
          >
            {statusLabel}
          </span>
        )}
        <span className="font-mono text-xs text-muted-foreground">{value}</span>
      </div>
      {figures.length > 0 && (
        <ul className="-mt-1.5 pb-2.5 pl-[30px] font-mono text-xs text-muted-foreground">
          {figures.map((figure) => (
            <li key={figure}>{figure}</li>
          ))}
        </ul>
      )}
    </div>
  );
}
