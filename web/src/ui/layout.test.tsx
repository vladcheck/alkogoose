import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { http, HttpResponse } from "msw";
import { createClient } from "@/api/client";
import type { MeAggregate } from "@/api/types";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import { makeBuyer, makeCart, makeCartItem, makeMe } from "@/test/factories";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { AdminLayout, SiteLayout } from "@/ui/layout";

function renderSite(path = "/"): void {
  render(
    <MemoryRouter initialEntries={[path]}>
      <SessionProvider>
        <Routes>
          <Route element={<SiteLayout />}>
            <Route index element={<div data-testid="page" />} />
          </Route>
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

function mockMe(me: MeAggregate): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(me)));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
}

function renderGuestSite(): void {
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => null, getRefresh: () => null }));
  renderSite();
}

describe("SiteLayout", () => {
  it("renders logo, nav and footer", async () => {
    renderGuestSite();
    expect(await screen.findByTestId("site-layout")).toBeInTheDocument();
    expect(screen.getByTestId("logo")).toHaveTextContent("Алкогусь");
    expect(screen.getByTestId("logo")).toHaveAttribute("href", "/");
    expect(screen.getByTestId("nav-catalog")).toHaveTextContent("Каталог");
    expect(screen.getByTestId("nav-vibe")).toHaveTextContent("Вайб");
    expect(screen.getByTestId("nav-cart")).toBeInTheDocument();
    expect(screen.getByTestId("site-footer")).toBeInTheDocument();
    expect(await screen.findByTestId("page")).toBeInTheDocument();
  });

  it("nav-login shows Войти for guests", async () => {
    renderGuestSite();
    expect(await screen.findByText("Войти")).toBeInTheDocument();
    expect(screen.getByTestId("nav-login")).toHaveAttribute("href", "/login");
  });

  it("authed header shows avatar link to profile, no account links", async () => {
    mockMe(makeMe(makeBuyer()));
    renderSite();
    const avatar = await screen.findByTestId("nav-profile");
    expect(avatar).toHaveAttribute("href", "/profile");
    const links = within(screen.getByRole("navigation", { name: "Основная" })).getAllByRole("link");
    expect(links).toHaveLength(4);
    expect(screen.queryByTestId("nav-login")).not.toBeInTheDocument();
  });

  it("avatar link shows photo when avatar_url present", async () => {
    mockMe(makeMe(makeBuyer()));
    renderSite();
    const avatar = await screen.findByTestId("nav-profile");
    const img = avatar.querySelector("img");
    expect(img).toHaveAttribute("src", "https://cdn.example/a.png");
  });

  it("avatar link shows placeholder image without avatar_url", async () => {
    const me = makeMe(makeBuyer());
    me.profile.avatar_url = undefined;
    mockMe(me);
    renderSite();
    const avatar = await screen.findByTestId("nav-profile");
    const img = within(avatar).getByRole("img", { name: "аватар" });
    expect(img).toHaveAttribute("src", "/img/avatar-placeholder.svg");
    expect(avatar).not.toHaveTextContent("ИП");
  });

  it("avatar link shows placeholder image for empty full_name", async () => {
    const me = makeMe(makeBuyer());
    me.profile.avatar_url = undefined;
    me.profile.full_name = "";
    mockMe(me);
    renderSite();
    const avatar = await screen.findByTestId("nav-profile");
    const img = within(avatar).getByRole("img", { name: "аватар" });
    expect(img).toHaveAttribute("src", "/img/avatar-placeholder.svg");
    expect(avatar).not.toHaveTextContent("А");
  });

  it("cart is an icon link with count badge", async () => {
    const me = makeMe(makeBuyer());
    me.cart = makeCart([makeCartItem("p-1", 2), makeCartItem("p-2", 3)]);
    mockMe(me);
    renderSite();
    // nav-cart renders before the session loads; wait for the data-driven badge.
    const badge = await screen.findByTestId("nav-cart-badge");
    expect(badge).toHaveTextContent("5");
    const cart = screen.getByTestId("nav-cart");
    expect(cart).toHaveAttribute("href", "/cart");
    expect(cart).toHaveAccessibleName("Корзина, 5");
  });

  it("cart badge caps at 999", async () => {
    const me = makeMe(makeBuyer());
    me.cart = makeCart([makeCartItem("p-1", 1500)]);
    mockMe(me);
    renderSite();
    // nav-cart renders before the session loads; wait for the data-driven badge.
    const badge = await screen.findByTestId("nav-cart-badge");
    expect(badge).toHaveTextContent("999");
    expect(screen.getByTestId("nav-cart")).toHaveAccessibleName("Корзина, 999");
  });

  it("cart badge hides at 0", async () => {
    const me = makeMe(makeBuyer());
    me.cart = makeCart([]);
    mockMe(me);
    renderSite();
    const cart = await screen.findByTestId("nav-cart");
    expect(cart).toHaveAccessibleName("Корзина");
    expect(within(cart).queryByTestId("nav-cart-badge")).not.toBeInTheDocument();
  });

  it("cart badge hides for guests", async () => {
    renderGuestSite();
    const cart = await screen.findByTestId("nav-cart");
    expect(within(cart).queryByTestId("nav-cart-badge")).not.toBeInTheDocument();
  });

  it("footer has no brand, only socials and legal", async () => {
    renderGuestSite();
    const footer = await screen.findByTestId("site-footer");
    expect(within(footer).queryByTestId("footer-brand")).not.toBeInTheDocument();
    expect(within(footer).queryByTestId("footer-age-badge")).not.toBeInTheDocument();
  });
  it("footer lays out socials and legal as siblings in order", async () => {
    renderGuestSite();
    const footer = await screen.findByTestId("site-footer");
    // Layout contract for the flexbox footer (socials | legal):
    // jsdom cannot assert computed flex/gap, so pin the sibling order instead.
    const sections = within(footer).getAllByTestId(/^(footer-social-instagram|footer-link-terms)$/);
    expect(sections.map((el) => el.dataset.testid)).toEqual([
      "footer-social-instagram",
      "footer-link-terms",
    ]);
    expect(within(footer).getByRole("navigation", { name: "Мы в соцсетях" })).toBeInTheDocument();
    expect(within(footer).getByRole("navigation", { name: "Дополнительно" })).toBeInTheDocument();
  });

  it("footer renders social stubs with labels", async () => {
    renderGuestSite();
    const footer = await screen.findByTestId("site-footer");
    for (const name of ["instagram", "telegram", "youtube", "vk"]) {
      const stub = within(footer).getByTestId(`footer-social-${name}`);
      expect(stub).toBeInTheDocument();
      expect(stub).toHaveAttribute("aria-label", expect.stringContaining("(скоро)"));
    }
    expect(within(footer).getByLabelText("Мы в Instagram (скоро)")).toBeInTheDocument();
    expect(within(footer).getByLabelText("Мы в Telegram (скоро)")).toBeInTheDocument();
    expect(within(footer).getByLabelText("Мы в YouTube (скоро)")).toBeInTheDocument();
    expect(within(footer).getByLabelText("Мы во VK (скоро)")).toBeInTheDocument();
  });

  it("footer renders three stub links", async () => {
    renderGuestSite();
    const footer = await screen.findByTestId("site-footer");
    expect(within(footer).getByTestId("footer-link-terms")).toHaveTextContent(
      "Условия использования",
    );
    expect(within(footer).getByTestId("footer-link-privacy")).toHaveTextContent(
      "Условия обработки персональных данных",
    );
    expect(within(footer).getByTestId("footer-link-help")).toHaveTextContent("Помощь");
  });

  it("footer stubs do not navigate on click", async () => {
    renderGuestSite();
    await screen.findByTestId("site-footer");
    const user = userEvent.setup();
    const before = window.location.pathname + window.location.hash;
    const testids = [
      "footer-social-instagram",
      "footer-social-telegram",
      "footer-social-youtube",
      "footer-social-vk",
      "footer-link-terms",
      "footer-link-privacy",
      "footer-link-help",
    ];
    // Sequential on purpose: the clicks share one page and user session, and
    // each assertion reads the location right after its click, so clicks
    // must not overlap. A promise chain keeps the order without `await`
    // in a loop body.
    await testids.reduce<Promise<void>>(async (prev, testid) => {
      await prev;
      await user.click(screen.getByTestId(testid));
      expect(window.location.pathname + window.location.hash).toBe(before);
    }, Promise.resolve());
  });
});

describe("AdminLayout", () => {
  it("renders three subnav links with correct hrefs", () => {
    render(
      <MemoryRouter initialEntries={["/admin/users"]}>
        <Routes>
          <Route element={<AdminLayout />}>
            <Route path="/admin/users" element={<div data-testid="admin-page" />} />
          </Route>
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByTestId("admin-layout")).toBeInTheDocument();
    expect(screen.getByTestId("admin-nav-users")).toHaveAttribute("href", "/admin/users");
    expect(screen.getByTestId("admin-nav-products")).toHaveAttribute("href", "/admin/products");
    expect(screen.getByTestId("admin-nav-orders")).toHaveAttribute("href", "/admin/orders");
    expect(screen.getByTestId("admin-nav-users")).toHaveTextContent("Пользователи");
    expect(screen.getByTestId("admin-nav-products")).toHaveTextContent("Товары");
    expect(screen.getByTestId("admin-nav-orders")).toHaveTextContent("Заказы");
    expect(screen.getByTestId("admin-page")).toBeInTheDocument();
  });
});
