export function HowToRegister() {
  return (
    <>
      Run <code className="rounded bg-muted px-1.5 py-0.5 font-mono">gavel judge --server</code> in a repo with a{" "}
      <code className="rounded bg-muted px-1.5 py-0.5 font-mono">gavel.yaml</code>: it registers the gavelspace and its
      projects. The token needs the <code className="rounded bg-muted px-1.5 py-0.5 font-mono">project_sync</code> scope.
    </>
  );
}
