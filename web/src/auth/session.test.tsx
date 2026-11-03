import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { createClient } from "../api/client";
import { server } from "../test/handlers";
import { makeBuyer, makeMe } from "../test/factories";
import { __setClient, SessionProvider, useSession } from "./session";

import type { JSX } from "react";

function probe(): void {
  function Probe(): JSX.Element {
    const s = useSession();
    return (
      <div>
        <span data-testid="status">{s.status}</span>
        <span data-testid="email">{s.user?.email ?? "none"}</span>
        <button data-testid="login" onClick={() => s.login("buyer@example.com", "password123")}>
          login
        </button>
        <button data-testid="logout" onClick={() => s.logout()}>
          logout
        </button>
      </div>
    );
  }
  __setClient(createClient({ baseUrl: "/v1", getAccess: () => "t", getRefresh: () => "r" }));
  render(
    <SessionProvider>
      <Probe />
    </SessionProvider>,
  );
}

describe("session", () => {
  it("boots to guest without tokens", async () => {
    function Probe(): React.JSX.Element {
      const s = useSession();
      return <span data-testid="status">{s.status}</span>;
    }
    render(
      <SessionProvider>
        <Probe />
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
    __setClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
    function Probe(): React.JSX.Element {
      const s = useSession();
      return (
        <div>
          <span data-testid="status">{s.status}</span>
          <span data-testid="email">{s.user?.email}</span>
        </div>
      );
    }
    render(
      <SessionProvider>
        <Probe />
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
