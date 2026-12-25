export function AbsoluteBadge({ absolute }: { absolute: boolean }) {
  if (!absolute) {
    return null;
  }
  return (
    <span
      title="This run judged the whole project; it does not count as the state of the project"
      className="inline-flex items-center rounded-full border border-border px-2 py-0.5 text-xs font-medium text-muted-foreground"
    >
      absolute
    </span>
  );
}
