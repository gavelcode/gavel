import type { RunScope } from "../model";
import { NOT_KNOWN_SCOPE } from "../unseen";

interface RunScopeTextProps {
  scope: RunScope | null;
}

export function RunScopeText({ scope }: RunScopeTextProps) {
  if (scope === null) return <span>{NOT_KNOWN_SCOPE}</span>;
  return (
    <>
      <code className="break-all text-xs">{scope.pattern}</code>
      {scope.excludes.length > 0 && <span className="text-xs">excluding {scope.excludes.join(", ")}</span>}
    </>
  );
}
