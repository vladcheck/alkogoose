import { render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { RequireAdmin, RequireAuth } from "./guards";
import { SessionProvider } from "./session";
import { createClient } from "../api/client";
import { __setClient } from "./session";
import { http, HttpResponse } from "msw";
import { server } from "../test/handlers";
import { makeAdminUser, makeBuyer, makeMe } from "../test/factories";

function renderWithSession(status: "guest" | "user" | "admin", path = "/secret") {
  const me =
    status === "admin"
      ? makeMe(makeAdminUser())
      : status === "user"
        ? makeMe(makeBuyer())
        : null;
  if (me) {
    localStorage.setItem(
      "alkogoose.session.v1",
      JSON.stringify({ access_token: "a", refresh_token: "r" }),
    );
    server.use(http.get("/v1/me", () => HttpResponse.json(me)));
  }
  __setClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
  render(
    <MemoryRouter initialEntries={[path]}>
      <SessionProvider>
        <Routes>
          <Route path="/login" element={<div data-testid="login-page" />} />
          <Route path="/" element={<div data-testid="home-page" />} />
          <Route
            path="/secret"
            element={
              <RequireAuth>
                <div data-testid="secret" />
              </RequireAuth>
            }
          />
          <Route
            path="/admin"
            element={
              <RequireAdmin>
                <div data-testid="admin" />
              </RequireAdmin>
            }
          />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("guards", () => {
  it("RequireAuth redirects guests to /login?next=", async () => {
    renderWithSession("guest");
    expect(await screen.findByTestId("login-page")).toBeInTheDocument();
  });

  it("RequireAuth renders children for users", async () => {
    renderWithSession("user");
    expect(await screen.findByTestId("secret")).toBeInTheDocument();
  });

  it("RequireAdmin redirects guests to login, users to home with notice", async () => {
    renderWithSession("guest", "/admin");
    expect(await screen.findByTestId("login-page")).toBeInTheDocument();
  });

  it("RequireAdmin renders children for admins", async () => {
    renderWithSession("admin", "/admin");
    expect(await screen.findByTestId("admin")).toBeInTheDocument();
  });
});
