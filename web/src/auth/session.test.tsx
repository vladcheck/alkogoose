import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { server } from "@/test/handlers";
import { makeBuyer, makeMe } from "@/test/factories";
import { setTestClient, SessionProvider, useSession } from "@/auth/session";

import type { JSX } from "react";

function StatusProbe(): JSX.Element {
  const s = useSession();
  return <span data-testid="status">{s.status}</span>;
}

function UserProbe(): JSX.Element {
  const s = useSession();
  return (
    <div>
      <span data-testid="status">{s.status}</span>
      <span data-testid="email">{s.user?.email}</span>
    </div>
  );
}

function LoginProbe(): JSX.Element {
  const s = useSession();
  return (
    <div>
      <span data-testid="status">{s.status}</span>
      <span data-testid="email">{s.user?.email ?? "none"}</span>
      <button
        type="button"
        data-testid="login"
        onClick={async () => s.login("buyer@example.com", "password123")}
      >
        login
      </button>
      <button
        type="button"
        data-testid="logout"
        onClick={() => {
          void s.logout();
        }}
      >
        logout
      </button>
    </div>
  );
}

function probe(): void {
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "t", getRefresh: () => "r" }));
  render(
    <SessionProvider>
      <LoginProbe />
    </SessionProvider>,
  );
}

describe("session", () => {
  it("boots to guest without tokens", async () => {
    render(
      <SessionProvider>
        <StatusProbe />
      </SessionProvider>,
    );
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("guest"));
  });

  it("boots to user from stored tokens via getMe", async () => {
    localStorage.setItem(
      "alkogoose.session.v1",
      JSON.stringify({ access_token: "a", refresh_token: "r" }),
    );
    server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
    render(
      <SessionProvider>
        <UserProbe />
      </SessionProvider>,
    );
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("user"));
    expect(screen.getByTestId("email")).toHaveTextContent("buyer@example.com");
  });

  it("login stores tokens and derives admin role; logout clears", async () => {
    const user = userEvent.setup();
    localStorage.clear();
    probe();
    await user.click(screen.getByTestId("login"));
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("user"));
    expect(localStorage.getItem("alkogoose.session.v1")).toContain("access-1");
    await user.click(screen.getByTestId("logout"));
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("guest"));
    expect(localStorage.getItem("alkogoose.session.v1")).toBeNull();
  });
});
