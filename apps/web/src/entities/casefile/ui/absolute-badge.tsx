import { Badge } from "@/shared/ui/badge";

export function AbsoluteBadge({ absolute }: { absolute: boolean }) {
  if (!absolute) {
    return null;
  }
  return (
    <Badge tone="neutral" title="This run judged the whole project; it does not count as the state of the project">
      absolute
    </Badge>
  );
}
