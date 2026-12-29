import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import * as personApi from "../api";
import { generateTemporaryPassword } from "../temporary-password";
import type { Person } from "../model";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";

const MIN_PASSWORD_LENGTH = 8;

export type PersonAction =
  | { kind: "role"; person: Person; role: string }
  | { kind: "deactivate"; person: Person }
  | { kind: "activate"; person: Person }
  | { kind: "password"; person: Person }
  | { kind: "tokens"; person: Person };

export type PersonOutcome =
  | { kind: "changed"; person: Person }
  | { kind: "password"; person: Person; password: string }
  | { kind: "tokens"; person: Person; revoked: number };

interface PersonActionPanelProps {
  action: PersonAction;
  onDone: (outcome: PersonOutcome) => void;
  onCancel: () => void;
}

const DEACTIVATE_TEXT =
  "Their sessions and tokens stop working now. If you activate them again they will have to sign in, but their tokens will work again: revoke them if they are leaving.";

function tokenCount(count: number) {
  return count === 1 ? "1 token" : `${count} tokens`;
}

export function PersonActionPanel({ action, onDone, onCancel }: PersonActionPanelProps) {
  const [password, setPassword] = useState(() => generateTemporaryPassword());
  const [error, setError] = useState("");
  const name = action.person.displayName;
  const countsTokens = action.kind === "tokens" || action.kind === "deactivate";
  const working = useQuery({
    queryKey: ["person-tokens", action.person.id],
    queryFn: () => personApi.countWorkingTokens(action.person.id),
    enabled: countsTokens,
    gcTime: 0,
    retry: false,
  });
  const count = working.data;
  const nothingToRevoke = action.kind === "tokens" && count === 0;
  const cannotCount = action.kind === "tokens" && working.isError;
  const counting = action.kind === "tokens" && working.isPending;
  const nothingToConfirm = nothingToRevoke || cannotCount || counting;

  const mutation = useMutation({
    mutationFn: async (): Promise<PersonOutcome> => {
      switch (action.kind) {
        case "role":
          return {
            kind: "changed",
            person: await personApi.changeRole(action.person.id, action.role),
          };
        case "deactivate":
          return {
            kind: "changed",
            person: await personApi.setActive(action.person.id, false),
          };
        case "activate":
          return {
            kind: "changed",
            person: await personApi.setActive(action.person.id, true),
          };
        case "password":
          await personApi.giveTemporaryPassword(action.person.id, password);
          return { kind: "password", person: action.person, password };
        case "tokens":
          return {
            kind: "tokens",
            person: action.person,
            revoked: await personApi.revokeTokens(action.person.id),
          };
      }
    },
    onSuccess: onDone,
    onError: (err: Error) => setError(err.message),
  });

  const confirm = () => {
    setError("");
    if (action.kind === "password" && password.length < MIN_PASSWORD_LENGTH) {
      setError(`Password must be at least ${MIN_PASSWORD_LENGTH} characters`);
      return;
    }
    mutation.mutate();
  };

  return (
    <div className="flex flex-col gap-3 rounded-md border border-border bg-muted/40 p-4 text-sm">
      {action.kind === "role" && (
        <p>
          Change the role of {name} from {action.person.role} to {action.role}? It applies to the sessions they have
          open right away.
        </p>
      )}
      {action.kind === "deactivate" && (
        <>
          <p className="font-medium">Deactivate {name}?</p>
          <p>{DEACTIVATE_TEXT}</p>
          {count !== undefined && count > 0 && (
            <p>
              They have {tokenCount(count)} that still {count === 1 ? "works" : "work"}.
            </p>
          )}
          {action.kind === "deactivate" && working.isError && (
            <p role="status">Could not count the tokens of {name}, so they may have some that stop working too.</p>
          )}
        </>
      )}
      {action.kind === "activate" && (
        <>
          <p className="font-medium">Activate {name}?</p>
          <p>They will have to sign in again. The tokens they had will work again.</p>
        </>
      )}
      {action.kind === "password" && (
        <>
          <p>
            Give {name} a temporary password? Their sessions end now and they must change it when they sign in. Their tokens do not
            work until they have.
          </p>
          <div className="flex max-w-md flex-col gap-2">
            <Label htmlFor={`temporary-password-${action.person.id}`}>Temporary password</Label>
            <div className="flex gap-2">
              <Input
                id={`temporary-password-${action.person.id}`}
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                autoComplete="off"
                spellCheck={false}
              />
              <Button type="button" variant="outline" onClick={() => setPassword(generateTemporaryPassword())}>
                Generate another
              </Button>
            </div>
          </div>
        </>
      )}
      {counting && <p>Counting the tokens of {name}…</p>}
      {nothingToRevoke && <p>{name} has no token that still works.</p>}
      {action.kind === "tokens" && count !== undefined && count > 0 && (
        <p>
          Revoke {count === 1 ? "the token" : `the ${count} tokens`} of {name} that still {count === 1 ? "works" : "work"}? Their sessions are not
          affected.
        </p>
      )}
      {cannotCount && (
        <div role="alert" className="rounded-md bg-destructive/10 px-3 py-2 text-destructive">
          Could not count the tokens of {name}.
        </div>
      )}
      {error && (
        <div role="alert" className="rounded-md bg-destructive/10 px-3 py-2 text-destructive">
          {error}
        </div>
      )}
      <div className="flex gap-2">
        {!nothingToConfirm && (
          <Button
            size="sm"
            variant={action.kind === "activate" ? "default" : "destructive"}
            loading={mutation.isPending}
            onClick={confirm}
          >
            Confirm
          </Button>
        )}
        <Button size="sm" variant="ghost" onClick={onCancel} disabled={mutation.isPending}>
          {nothingToConfirm ? "Close" : "Cancel"}
        </Button>
      </div>
    </div>
  );
}
