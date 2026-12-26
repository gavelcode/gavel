import { useState } from "react";
import { Button } from "@/shared/ui/button";

interface ConfirmRemovalProps {
  question: string;
  consequence: string;
  confirmLabel: string;
  onConfirm: () => Promise<void>;
  onCancel: () => void;
}

export function ConfirmRemoval({ question, consequence, confirmLabel, onConfirm, onCancel }: ConfirmRemovalProps) {
  const [error, setError] = useState("");
  const [working, setWorking] = useState(false);

  const confirm = async () => {
    setError("");
    setWorking(true);
    try {
      await onConfirm();
    } catch (err) {
      setError(err instanceof Error ? err.message : "It could not be done.");
      setWorking(false);
    }
  };

  return (
    <div className="flex flex-col gap-3 rounded-md border border-border bg-muted/40 p-4 text-sm">
      <p className="font-medium">{question}</p>
      <p>{consequence}</p>
      {error && (
        <div role="alert" className="rounded-md bg-destructive/10 px-3 py-2 text-destructive">
          {error}
        </div>
      )}
      <div className="flex gap-2">
        <Button size="sm" variant="destructive" loading={working} onClick={() => void confirm()}>
          {confirmLabel}
        </Button>
        <Button size="sm" variant="outline" disabled={working} onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </div>
  );
}
