import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { renderApp } from "@/test/render";
import "@/test/msw-server";
import { CreateTokenForm } from "./create-token-form";
import { viewerPermissions, maintainerPermissions } from "@/test/permissions";
import type { User } from "@/entities/user/model";

function asRole(role: User["role"], permissions: string[]) {
  return { user: { id: 2, email: "p@local", displayName: "P", role, mustChangePassword: false, permissions } };
}

describe("CreateTokenForm", () => {
  it("should show error when submitting without selecting any scope", async () => {
    const user = userEvent.setup();
    const onCreated = vi.fn();
    const onCancel = vi.fn();
    renderApp(<CreateTokenForm onCreated={onCreated} onCancel={onCancel} />);

    await user.type(screen.getByLabelText("Name"), "test-token");
    await user.click(screen.getByRole("button", { name: "Create" }));

    expect(screen.getByText("Select at least one scope")).toBeInTheDocument();
    expect(onCreated).not.toHaveBeenCalled();
  });

  it("should update expiration days input when typing", async () => {
    const user = userEvent.setup();
    renderApp(<CreateTokenForm onCreated={vi.fn()} onCancel={vi.fn()} />);

    const expiresInput = screen.getByLabelText(/expires in/i);
    await user.type(expiresInput, "30");
    expect(expiresInput).toHaveValue(30);
  });

  it("should offer the four scopes, each with what it is for", () => {
    renderApp(<CreateTokenForm onCreated={vi.fn()} onCancel={vi.fn()} />);

    for (const scope of ["ingest", "read", "project_sync", "admin"]) {
      const checkbox = screen.getByLabelText(scope);
      expect(checkbox).toHaveAccessibleDescription(/\S+/);
    }
    expect(screen.getByLabelText("read")).toHaveAccessibleDescription(/read/i);
    expect(screen.getByLabelText("project_sync")).toHaveAccessibleDescription(
      /first run/i,
    );
    expect(screen.getByLabelText("admin")).toHaveAccessibleDescription(
      /includes read/i,
    );
  });

  it("should send the scopes that were checked", async () => {
    const user = userEvent.setup();
    const onCreated = vi.fn();
    renderApp(<CreateTokenForm onCreated={onCreated} onCancel={vi.fn()} />);

    await user.type(screen.getByLabelText("Name"), "ci");
    await user.click(screen.getByLabelText("project_sync"));
    await user.click(screen.getByLabelText("ingest"));
    await user.click(screen.getByRole("button", { name: "Create" }));

    await vi.waitFor(() => expect(onCreated).toHaveBeenCalled());
    expect(onCreated.mock.calls[0][0].scopes).toEqual(["project_sync", "ingest"]);
  });

  it("does not offer the scopes the role may not give", () => {
    renderApp(<CreateTokenForm onCreated={vi.fn()} onCancel={vi.fn()} />, {
      auth: asRole("viewer", viewerPermissions),
    });

    expect(screen.getByLabelText("read")).toBeInTheDocument();
    for (const scope of ["ingest", "project_sync", "admin"]) {
      expect(screen.queryByLabelText(scope)).not.toBeInTheDocument();
    }
  });

  it("offers ingest and read to a maintainer, not project_sync or admin", () => {
    renderApp(<CreateTokenForm onCreated={vi.fn()} onCancel={vi.fn()} />, {
      auth: asRole("maintainer", maintainerPermissions),
    });

    expect(screen.getByLabelText("ingest")).toBeInTheDocument();
    expect(screen.getByLabelText("read")).toBeInTheDocument();
    expect(screen.queryByLabelText("project_sync")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("admin")).not.toBeInTheDocument();
  });
});
