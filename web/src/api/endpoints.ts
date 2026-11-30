import type { ApiClient } from "@/api/client";
import type {
  Address,
  AddressBody,
  AuthTokens,
  Cart,
  CartPut,
  CartRevalidateResult,
  CreateOrderBody,
  FeedbackBody,
  LoginBody,
  MeAggregate,
  MediaConfirm,
  Occasion,
  Order,
  OrderWithPayment,
  Page,
  PayBody,
  PayResult,
  Payment,
  Product,
  ProductCard,
  ProductCreate,
  ProductDetail,
  ProductPatch,
  Profile,
  ProfilePatch,
  Recommendation,
  RecommendRequest,
  RefreshBody,
  RefundRequest,
  RegisterBody,
  RoleAssign,
  Shop,
  StatusBody,
  Upload,
  UploadBody,
  User,
  UserPublic,
} from "@/api/types";

export interface CatalogQuery {
  [key: string]: string | number | boolean | undefined;
  kind?: string;
  brand?: string;
  min_price?: number;
  max_price?: number;
  min_abv?: number;
  max_abv?: number;
  min_vintage?: number;
  max_vintage?: number;
  q?: string;
  page?: number;
  page_size?: number;
}

export async function register(client: ApiClient, body: RegisterBody): Promise<AuthTokens> {
  return client.request<AuthTokens>("POST", "/auth/register", { body });
}

export async function login(client: ApiClient, body: LoginBody): Promise<AuthTokens> {
  return client.request<AuthTokens>("POST", "/auth/login", { body });
}

export async function refresh(
  client: ApiClient,
  body: RefreshBody,
): Promise<{ access_token: string; refresh_token: string }> {
  return client.request("POST", "/auth/refresh", { body });
}

export async function logout(client: ApiClient, body: RefreshBody): Promise<void> {
  await client.request<unknown>("POST", "/auth/logout", { body });
}

export async function getMe(client: ApiClient): Promise<MeAggregate> {
  return client.request<MeAggregate>("GET", "/me");
}

export async function patchMe(client: ApiClient, body: ProfilePatch): Promise<Profile> {
  return client.request<Profile>("PATCH", "/me", { body });
}

export async function deleteMe(client: ApiClient): Promise<void> {
  await client.request<unknown>("DELETE", "/me");
}

export async function addAddress(client: ApiClient, body: AddressBody): Promise<Address> {
  return client.request<Address>("POST", "/me/addresses", { body });
}

export async function deleteAddress(client: ApiClient, id: string): Promise<void> {
  await client.request<unknown>("DELETE", `/me/addresses/${encodeURIComponent(id)}`);
}

export async function getUserPublic(client: ApiClient, id: string): Promise<UserPublic> {
  return client.request<UserPublic>("GET", `/users/${encodeURIComponent(id)}`);
}

export async function createUpload(client: ApiClient, body: UploadBody): Promise<Upload> {
  return client.request<Upload>("POST", "/uploads", { body });
}

export async function deleteUpload(client: ApiClient, id: string): Promise<void> {
  await client.request<unknown>("DELETE", `/uploads/${encodeURIComponent(id)}`);
}

export async function confirmUpload(client: ApiClient, id: string): Promise<MediaConfirm> {
  return client.request<MediaConfirm>("POST", `/uploads/${encodeURIComponent(id)}/confirm`);
}

export async function putUploadBlob(
  client: ApiClient,
  id: string,
  bytes: BodyInit,
  contentType: string,
): Promise<void> {
  await client.request<unknown>("PUT", `/uploads/${encodeURIComponent(id)}/blob`, {
    raw: bytes,
    contentType,
  });
}

export async function listCatalog(
  client: ApiClient,
  query: CatalogQuery = {},
): Promise<{ items: ProductCard[]; page: Page }> {
  return client.request("GET", "/catalog", { query });
}

export async function getProduct(
  client: ApiClient,
  id: string,
  query: { shop_id?: string } = {},
): Promise<ProductDetail> {
  return client.request<ProductDetail>("GET", `/catalog/${encodeURIComponent(id)}`, { query });
}

export async function sendFeedback(
  client: ApiClient,
  id: string,
  body: FeedbackBody,
): Promise<void> {
  await client.request<unknown>(
    "POST",
    `/vibe/recommendations/${encodeURIComponent(id)}/feedback`,
    { body },
  );
}

export async function getCart(client: ApiClient): Promise<Cart> {
  return client.request<Cart>("GET", "/cart");
}

export async function putCart(client: ApiClient, body: CartPut): Promise<Cart> {
  return client.request<Cart>("PUT", "/cart", { body });
}

export async function clearCart(client: ApiClient): Promise<Cart> {
  return client.request<Cart>("DELETE", "/cart");
}

/**
 * Revalidate the cart against live shop stock (clamps over-qty, drops out-of-stock) and return the
 * fresh cart plus the before→after diff. The backend reports exactly `{product_id, before_qty,
 * after_qty}` per line — `adjusted`/`dropped` is derived client-side. Throws 404/405 when the
 * backend has no such endpoint — callers fall back to a plain `getCart`.
 */
export async function revalidateCart(client: ApiClient): Promise<CartRevalidateResult> {
  const res = await client.request<{
    cart: Cart;
    changes: { product_id: string; before_qty: number; after_qty: number }[];
  }>("POST", "/cart/sync");
  return {
    cart: res.cart,
    changes: res.changes.map((c) => ({
      product_id: c.product_id,
      old_qty: c.before_qty,
      new_qty: c.after_qty,
      reason: c.after_qty === 0 ? "dropped" : "adjusted",
    })),
  };
}

/**
 * Revalidate the cart against live shop stock (clamps over-qty, drops out-of-stock) and return the
 * fresh cart plus the before→after diff. The backend reports exactly `{product_id, before_qty,
 * after_qty}` per line — `adjusted`/`dropped` is derived client-side. Throws 404/405 when the
 * backend has no such endpoint — callers fall back to a plain `getCart`.
 */
export async function revalidateCart(client: ApiClient): Promise<CartRevalidateResult> {
  const res = await client.request<{
    cart: Cart;
    changes: { product_id: string; before_qty: number; after_qty: number }[];
  }>("POST", "/cart/sync");
  return {
    cart: res.cart,
    changes: res.changes.map((c) => ({
      product_id: c.product_id,
      old_qty: c.before_qty,
      new_qty: c.after_qty,
      reason: c.after_qty === 0 ? "dropped" : "adjusted",
    })),
  };
}

export interface ShopsQuery {
  [key: string]: string | number | boolean | undefined;
  q?: string;
  limit?: number;
}

export async function listShops(
  client: ApiClient,
  query: ShopsQuery = {},
): Promise<{ shops: Shop[] }> {
  return client.request("GET", "/shops", { query });
}

/**
 * Bind the cart to a shop. Switching shops wipes all lines server-side (no carry-over), so this is
 * the single call of the pick confirm path.
 */
export async function setCartShop(client: ApiClient, shopId: string): Promise<Cart> {
  return client.request<Cart>("PUT", "/cart/shop", { body: { shop_id: shopId } });
}

export async function recommend(
  client: ApiClient,
  body: RecommendRequest,
): Promise<{ items: Recommendation[]; request_id: string }> {
  return client.request("POST", "/vibe/recommendations", { body });
}

export async function listOccasions(client: ApiClient): Promise<{ occasions: Occasion[] }> {
  return client.request("GET", "/vibe/occasions");
}

export async function createOrder(client: ApiClient, body: CreateOrderBody): Promise<Order> {
  return client.request<Order>("POST", "/orders", { body });
}

export async function listOrders(
  client: ApiClient,
  page?: number,
): Promise<{ orders: OrderWithPayment[]; page: Page }> {
  return client.request("GET", "/orders", {
    query: page === undefined ? {} : { page },
  });
}

export async function getOrder(client: ApiClient, id: string): Promise<OrderWithPayment> {
  return client.request<OrderWithPayment>("GET", `/orders/${encodeURIComponent(id)}`);
}

export async function cancelOrder(client: ApiClient, id: string): Promise<Order> {
  return client.request<Order>("POST", `/orders/${encodeURIComponent(id)}/cancel`);
}

export async function payOrder(client: ApiClient, id: string, body: PayBody): Promise<PayResult> {
  return client.request<PayResult>("POST", `/orders/${encodeURIComponent(id)}/pay`, { body });
}

/**
 * Rebuild a fresh order from the current cart minus the dead lines of an unpayable order. The
 * conflicted order stays unpayable.
 */
export async function recreateOrder(
  client: ApiClient,
  id: string,
  body: { slot?: string } = {},
): Promise<Order> {
  return client.request<Order>("POST", `/orders/${encodeURIComponent(id)}/recreate`, { body });
}

export async function adminListUsers(
  client: ApiClient,
  page?: number,
): Promise<{ users: User[]; page: Page }> {
  return client.request("GET", "/admin/users", {
    query: page === undefined ? {} : { page },
  });
}

export async function adminGetUser(
  client: ApiClient,
  id: string,
): Promise<{ user: User; profile: Profile }> {
  return client.request("GET", `/admin/users/${encodeURIComponent(id)}`);
}

export async function adminAssignRole(
  client: ApiClient,
  id: string,
  body: RoleAssign,
): Promise<User> {
  return client.request<User>("POST", `/admin/users/${encodeURIComponent(id)}/roles`, { body });
}

export async function adminCreateProduct(client: ApiClient, body: ProductCreate): Promise<Product> {
  return client.request<Product>("POST", "/admin/products", { body });
}

export async function adminListProducts(
  client: ApiClient,
  query: { kind?: string; brand?: string; page?: number } = {},
): Promise<{ products: Product[]; page: Page }> {
  return client.request("GET", "/admin/products", { query });
}

export async function adminGetProduct(client: ApiClient, id: string): Promise<Product> {
  return client.request<Product>("GET", `/admin/products/${encodeURIComponent(id)}`);
}

export async function adminPatchProduct(
  client: ApiClient,
  id: string,
  body: ProductPatch,
): Promise<Product> {
  return client.request<Product>("PATCH", `/admin/products/${encodeURIComponent(id)}`, { body });
}

export async function adminSetOrderStatus(
  client: ApiClient,
  id: string,
  body: StatusBody,
): Promise<Order> {
  return client.request<Order>("PATCH", `/admin/orders/${encodeURIComponent(id)}/status`, { body });
}

export async function adminRefund(
  client: ApiClient,
  id: string,
  body?: RefundRequest,
): Promise<Payment> {
  return client.request<Payment>(
    "POST",
    `/admin/orders/${encodeURIComponent(id)}/refund`,
    body === undefined ? {} : { body },
  );
}
