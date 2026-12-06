import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { expect, it } from "vitest";
import { createClient } from "@/api/client";
import { isRecord } from "@/api/guards";
import { setTestClient } from "@/auth/session";
import { server } from "@/test/handlers";
import { makeOrderWithPayment, makePage } from "@/test/factories";
import { AdminOrdersPage } from "@/routes/admin/AdminOrdersPage";

it("находит оплаченный заказ, открывает его и проводит до выдачи", async () => {
  const user = userEvent.setup();
  const order = {
    ...makeOrderWithPayment(),
    status: "paid" as const,
    shop_id: "shop-1",
    payment: { id: "pay-1", status: "succeeded" as const, provider: "stub" },
  };
  let current = order.status as string;
  server.use(
    http.get("/v1/admin/orders", ({ request }) => {
      const url = new URL(request.url);
      return HttpResponse.json({
        orders: url.searchParams.get("shop_id") === "shop-1" ? [{ ...order, status: current }] : [],
        page: makePage(),
      });
    }),
    http.get("/v1/shops", () =>
      HttpResponse.json({ shops: [{ id: "shop-1", name: "Центр", address_line: "Площадь" }] }),
    ),
    http.get("/v1/admin/orders/:id", () => HttpResponse.json({ ...order, status: current })),
    http.patch("/v1/admin/orders/:id/status", async ({ request }) => {
      const body: unknown = await request.json();
      if (isRecord(body) && typeof body["status"] === "string") current = body["status"];
      return HttpResponse.json({ ...order, status: current });
    }),
  );
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a" }));
  render(<AdminOrdersPage />);
  await user.selectOptions(await screen.findByLabelText("Магазин"), "shop-1");
  await user.click(await screen.findByRole("button", { name: /o-1/ }));
  expect(await screen.findByText(/Оплата: succeeded/)).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Начать выдачу" }));
  await user.click(await screen.findByRole("button", { name: "Выдать заказ" }));
  await waitFor(() => expect(screen.getByTestId("order-result")).toHaveTextContent("delivered"));
  expect(screen.queryByRole("button", { name: "Выдать заказ" })).not.toBeInTheDocument();
});

it("не предлагает выдачу неоплаченного заказа и открывает известный ID", async () => {
  const user = userEvent.setup();
  server.use(
    http.get("/v1/admin/orders", () => HttpResponse.json({ orders: [], page: makePage(1, 20, 0) })),
    http.get("/v1/admin/orders/:id", () => HttpResponse.json(makeOrderWithPayment())),
  );
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a" }));
  render(<AdminOrdersPage />);
  await user.type(screen.getByLabelText("Открыть заказ по ID"), "o-1");
  await user.click(screen.getByRole("button", { name: "Открыть" }));
  expect(await screen.findByTestId("order-result")).toHaveTextContent("pending");
  expect(screen.queryByRole("button", { name: "Начать выдачу" })).not.toBeInTheDocument();
});
