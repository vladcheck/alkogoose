import { describe, expect, it } from "vitest";
import { http, HttpResponse } from "msw";
import { type ApiClient, createClient } from "@/api/client";
import {
  addAddress,
  adminAssignRole,
  adminCreateProduct,
  adminGetProduct,
  adminGetUser,
  adminListProducts,
  adminListUsers,
  adminPatchProduct,
  adminRefund,
  adminSetOrderStatus,
  cancelOrder,
  clearCart,
  confirmUpload,
  createOrder,
  createUpload,
  deleteAddress,
  deleteMe,
  deleteUpload,
  getCart,
  getMe,
  getOrder,
  getProduct,
  getUserPublic,
  listCatalog,
  listOccasions,
  listOrders,
  login,
  logout,
  patchMe,
  payOrder,
  putCart,
  recommend,
  refresh,
  register,
  sendFeedback,
} from "@/api/endpoints";
import { server } from "@/test/handlers";
function client(): ApiClient {
  return createClient({
    baseUrl: "/v1",
    getAccess: () => "access-1",
    getRefresh: () => "refresh-1",
    onUnauthorized: () => undefined,
  });
}

describe("endpoints", () => {
  it("covers all 34 client ops against MSW fixtures", async () => {
    const c = client();
    const reg = await register(c, {
      email: "n@example.com",
      password: "password123",
      full_name: "Тест",
      birthdate: "2000-01-01",
    });
    expect(reg.access_token).toBe("access-1");
    const logged = await login(c, { email: "n@example.com", password: "password123" });
    expect(logged.user.id).toBeTruthy();
    const tok = await refresh(c, { refresh_token: "refresh-1" });
    expect(tok.access_token).toBe("access-2");
    await logout(c, { refresh_token: "refresh-1" });
    const me = await getMe(c);
    expect(me.user.id).toBeTruthy();
    expect((await patchMe(c, { full_name: "Имя" })).full_name).toBe("Имя");
    expect((await addAddress(c, { label: "Дом", line: "ул.1" })).id).toBeTruthy();
    await deleteAddress(c, "a-1");
    expect((await getUserPublic(c, "u-1")).id).toBe("u-1");

    expect(
      (await createUpload(c, { filename: "a.png", content_type: "image/png", size_bytes: 10 }))
        .upload_id,
    ).toBeTruthy();
    await deleteUpload(c, "up-1");
    expect((await confirmUpload(c, "up-1")).media_id).toBeTruthy();

    const catalog = await listCatalog(c, { kind: "wine", page: 1, page_size: 20 });
    expect(catalog.items.length).toBeGreaterThan(0);
    expect((await getProduct(c, "p-1")).id).toBe("p-1");

    expect((await getCart(c)).items.length).toBeGreaterThan(0);
    expect((await putCart(c, { items: [{ product_id: "p-1", qty: 2 }] })).items[0].qty).toBe(2);
    expect((await clearCart(c)).items).toEqual([]);

    const rec = await recommend(c, { vibe_text: "вечер" });
    expect(rec.items.length).toBeGreaterThan(0);
    await sendFeedback(c, "req-1", { product_id: "p-1", rating: 5 });
    expect((await listOccasions(c)).occasions.length).toBeGreaterThan(0);

    const order = await createOrder(c, { address_line: "ул.1", slot: "s" });
    expect(order.id).toBeTruthy();
    expect((await listOrders(c, 1)).orders.length).toBeGreaterThan(0);
    expect((await getOrder(c, "o-1")).id).toBe("o-1");
    expect((await cancelOrder(c, "o-1")).status).toBe("cancelled");
    const pay = await payOrder(c, "o-1", { provider: "stub" });
    expect(pay.payment_url).toContain("http");

    expect((await adminListUsers(c, 1)).users.length).toBeGreaterThan(0);
    expect((await adminGetUser(c, "u-admin")).user.id).toBeTruthy();
    expect((await adminAssignRole(c, "u-1", { role: "buyer" })).id).toBeTruthy();
    expect(
      (
        await adminCreateProduct(c, {
          sku: "S",
          name: "N",
          kind: "spirits",
          price: { amount_minor: 100, currency: "RUB" },
        })
      ).id,
    ).toBeTruthy();
    expect((await adminListProducts(c, {})).products.length).toBeGreaterThan(0);
    expect((await adminGetProduct(c, "p-1")).id).toBe("p-1");
    expect((await adminPatchProduct(c, "p-1", { name: "N2" })).name).toBe("N2");
    expect((await adminSetOrderStatus(c, "o-1", { status: "paid" })).status).toBe("paid");
    expect((await adminRefund(c, "o-1")).status).toBe("refunded");
    expect((await adminRefund(c, "o-1", { amount_minor: 100 })).status).toBe("refunded");
  });

  it("deletes own account (204, no content)", async () => {
    const c = client();
    let seen = 0;
    server.use(
      http.delete("/v1/me", () => {
        seen += 1;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    await deleteMe(c);
    expect(seen).toBe(1);
  });

  it("passes vintage filters through to the query string", async () => {
    const c = client();
    let url = "";
    server.use(
      http.get("/v1/catalog", ({ request }) => {
        url = request.url;
        return HttpResponse.json({ items: [], page: { page: 1, page_size: 20, total: 0 } });
      }),
    );
    await listCatalog(c, { min_vintage: 2020, max_vintage: 2022 });
    expect(url).toContain("min_vintage=2020");
    expect(url).toContain("max_vintage=2022");
  });
});
