import { screen } from "@testing-library/react";
import { Routes, Route } from "react-router-dom";
import userEvent from "@testing-library/user-event";
import { renderApp } from "@/test/render";
import { AppLayout } from "./sidebar";

function renderLayout() {
  return renderApp(
    <Routes>
      <Route element={<AppLayout />}>
        <Route path="/" element={<div>Home</div>} />
        <Route path="/profile" element={<div>Profile page</div>} />
      </Route>
    </Routes>,
  );
}

describe("the way in to the profile", () => {
  it("is a link on the person at the foot of the sidebar", async () => {
    renderLayout();
    const link = screen.getByRole("link", { name: /Admin.*profile|profile.*Admin|Your profile/i });
    expect(link).toHaveAttribute("href", "/profile");
    await userEvent.setup().click(link);
    expect(await screen.findByText("Profile page")).toBeInTheDocument();
  });
});
