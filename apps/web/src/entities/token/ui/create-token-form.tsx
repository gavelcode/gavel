import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import type { CreateTokenResult } from "../model";
import * as tokenApi from "../api";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { mayDo } from "@/entities/user/model";
import { useAuth } from "@/entities/user/use-auth";
import { Card, CardHeader, CardTitle, CardContent } from "@/shared/ui/card";

const SCOPES = [
  {
    name: "ingest",
    gives: ["submit_results", "read_for_judging"],
    purpose: "Submit analysis runs from CI, and read the project and baseline they need.",
  },
  {
    name: "read",
    gives: ["view_results", "read_for_judging"],
    purpose: "Read everything the API offers: projects, runs, findings, trends.",
  },
  {
    name: "project_sync",
    gives: ["sync_projects"],
    purpose: "Create a project and set its first quality gate: the first run against a server.",
  },
  {
    name: "admin",
    gives: ["view_results", "read_for_judging", "administer_projects", "manage_people", "manage_own_credentials"],
    purpose: "Manage tokens, users and settings. Includes read, nothing else.",
  },
] as const;

interface CreateTokenFormProps {
  onCreated: (result: CreateTokenResult) => void;
  onCancel: () => void;
}

export function CreateTokenForm({ onCreated, onCancel }: CreateTokenFormProps) {
  const { user } = useAuth();
  const offered = SCOPES.filter(({ gives }) => gives.every((permission) => mayDo(user, permission)));
  const [name, setName] = useState("");
  const [scopes, setScopes] = useState<Set<string>>(new Set());
  const [expiresInDays, setExpiresInDays] = useState("");
  const [error, setError] = useState("");

  const mutation = useMutation({
    mutationFn: () =>
      tokenApi.createToken(
        name,
        Array.from(scopes),
        expiresInDays ? parseInt(expiresInDays, 10) : undefined,
      ),
    onSuccess: onCreated,
    onError: (err: Error) => setError(err.message),
  });

  const toggleScope = (scope: string) => {
    setScopes((prev) => {
      const next = new Set(prev);
      if (next.has(scope)) next.delete(scope);
      else next.add(scope);
      return next;
    });
  };

  return (
    <Card elevated>
      <CardHeader>
        <CardTitle>Create API token</CardTitle>
      </CardHeader>
      <CardContent>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setError("");
            if (scopes.size === 0) {
              setError("Select at least one scope");
              return;
            }
            mutation.mutate();
          }}
          className="max-w-sm space-y-4"
        >
          {error && (
            <div className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">
              {error}
            </div>
          )}
          <div className="space-y-2">
            <Label htmlFor="token-name">Name</Label>
            <Input
              id="token-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g. CI pipeline"
              required
            />
          </div>
          <div className="space-y-2">
            <Label>Scopes</Label>
            <div className="space-y-2">
              {offered.map(({ name: scope, purpose }) => (
                <div key={scope}>
                  <label className="flex items-center gap-1.5 text-sm">
                    <input
                      type="checkbox"
                      checked={scopes.has(scope)}
                      onChange={() => toggleScope(scope)}
                      aria-describedby={`token-scope-${scope}`}
                      className="rounded"
                    />
                    {scope}
                  </label>
                  <p
                    id={`token-scope-${scope}`}
                    className="ml-6 text-xs text-muted-foreground"
                  >
                    {purpose}
                  </p>
                </div>
              ))}
            </div>
          </div>
          <div className="space-y-2">
            <Label htmlFor="token-expires">Expires in (days, optional)</Label>
            <Input
              id="token-expires"
              type="number"
              min="1"
              max="365"
              value={expiresInDays}
              onChange={(e) => setExpiresInDays(e.target.value)}
              placeholder="Never"
            />
          </div>
          <div className="flex gap-2">
            <Button type="submit" loading={mutation.isPending}>
              Create
            </Button>
            <Button type="button" variant="ghost" onClick={onCancel}>
              Cancel
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}
