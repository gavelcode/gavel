import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { renderApp } from "@/test/render";
import { LoginPage } from "./login";
import { Routes, Route } from "react-router-dom";

function renderLogin(route = "/login") {
  const login = vi.fn(async () => {});
  renderApp(
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/" element={<div>Projects</div>} />
    </Routes>,
    { auth: { user: null, loading: false, login }, route },
  );
  return login;
}

async function signIn(organization: string) {
  const user = userEvent.setup();
  const field = screen.getByLabelText("Organization");
  await user.clear(field);
  if (organization !== "") await user.type(field, organization);
  await user.clear(screen.getByLabelText("Email"));
  await user.type(screen.getByLabelText("Email"), "owner@acme.example");
  await user.clear(screen.getByLabelText("Password"));
  await user.type(screen.getByLabelText("Password"), "Secret-1!");
  await user.click(screen.getByRole("button", { name: /sign in/i }));
  await screen.findByText("Projects");
}

describe("the organization field of the sign-in page", () => {
  beforeEach(() => localStorage.clear());

  it("is optional, comes before the email, and says in plain words to leave it empty", () => {
    renderLogin();
    const field = screen.getByLabelText("Organization");
    expect(field).not.toBeRequired();
    expect(field).toHaveAttribute("autocomplete", "organization");
    expect(field.compareDocumentPosition(screen.getByLabelText("Email")) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.getByText("Leave it empty if nobody gave you one.")).toBeInTheDocument();
    expect(screen.queryByText(/tenant|slug/i)).not.toBeInTheDocument();
  });

  it("sends the organization without spaces and in small letters", async () => {
    const login = renderLogin();
    await signIn("  Acme-Inc  ");
    expect(login).toHaveBeenCalledWith("owner@acme.example", "Secret-1!", "acme-inc");
  });

  it("sends none when it is empty", async () => {
    const login = renderLogin();
    await signIn("   ");
    expect(login).toHaveBeenCalledWith("owner@acme.example", "Secret-1!", "");
  });

  it("is filled in by a link and by the last organization that signed in, the link first", async () => {
    renderLogin("/login?organization=from-a-link");
    expect(screen.getByLabelText("Organization")).toHaveValue("from-a-link");
    await signIn("acme");
    expect(localStorage.getItem("gavel.organization")).toBe("acme");
  });

  it("keeps the last organization that signed in, and nothing else of the person", async () => {
    renderLogin();
    await signIn("acme");
    expect(Object.entries(localStorage)).toEqual([["gavel.organization", "acme"]]);
  });

  it("shows the organization that was kept, and forgets it when somebody signs in with none", async () => {
    localStorage.setItem("gavel.organization", "acme");
    renderLogin();
    expect(screen.getByLabelText("Organization")).toHaveValue("acme");
    await signIn("");
    expect(localStorage.getItem("gavel.organization")).toBeNull();
  });

  it("does not keep an organization whose sign-in was refused", async () => {
    const user = userEvent.setup();
    const login = vi.fn(async () => {
      throw new Error("invalid credentials");
    });
    renderApp(<LoginPage />, { auth: { user: null, loading: false, login }, route: "/login" });
    await user.type(screen.getByLabelText("Organization"), "nowhere");
    await user.clear(screen.getByLabelText("Email"));
    await user.type(screen.getByLabelText("Email"), "a@b.example");
    await user.clear(screen.getByLabelText("Password"));
    await user.type(screen.getByLabelText("Password"), "x");
    await user.click(screen.getByRole("button", { name: /sign in/i }));
    expect(await screen.findByText("invalid credentials")).toBeInTheDocument();
    expect(localStorage.getItem("gavel.organization")).toBeNull();
  });
});
