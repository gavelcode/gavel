import { useState } from "react";
import { Button } from "@/shared/ui/button";
import { Card, CardContent } from "@/shared/ui/card";
import { Copy, Check } from "lucide-react";

interface TemporaryPasswordRevealProps {
  name: string;
  password: string;
  inactive?: boolean;
  onDismiss: () => void;
}

export function TemporaryPasswordReveal({ name, password, inactive, onDismiss }: TemporaryPasswordRevealProps) {
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    await navigator.clipboard.writeText(password);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <Card className="border-success/30 bg-success/10">
      <CardContent className="pt-6">
        <p className="mb-2 text-sm font-medium text-success">
          Temporary password for {name}. Give it to them now — it won't be shown again.
        </p>
        <div className="flex items-center gap-2">
          <code className="flex-1 rounded bg-background px-3 py-2 text-sm break-all border border-border">{password}</code>
          <Button variant="outline" size="icon" aria-label="Copy the password" onClick={() => void copy()}>
            {copied ? <Check className="h-4 w-4 text-success" /> : <Copy className="h-4 w-4" />}
          </Button>
        </div>
        {inactive && (
          <p className="mt-2 text-sm text-muted-foreground">
            {name} is deactivated: they cannot sign in until you activate them.
          </p>
        )}
        <Button variant="ghost" size="sm" className="mt-3" onClick={onDismiss}>
          Dismiss
        </Button>
      </CardContent>
    </Card>
  );
}
