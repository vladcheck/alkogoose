import type {
  Address,
  Cart,
  CartItem,
  MeAggregate,
  MediaConfirm,
  Occasion,
  Order,
  OrderWithPayment,
  Payment,
  PaymentStatus,
  Product,
  ProductCard,
  ProductDetail,
  Profile,
  Recommendation,
  Shop,
  Upload,
  User,
  UserPublic,
} from "@/api/types";

export function makeBuyer(email = "buyer@example.com"): User {
  return {
    id: "u-buyer",
    email,
    roles: ["buyer"],
    created_at: "2026-01-01T00:00:00Z",
  };
}

export function makeAdminUser(): User {
  return {
    id: "u-admin",
    email: "admin@example.com",
    roles: ["admin"],
    created_at: "2026-01-01T00:00:00Z",
  };
}

export function makeProfile(id = "u-buyer"): Profile {
  return {
    id,
    full_name: "Иван Покупателев",
    birthdate: "1990-01-01",
    avatar_url: "https://cdn.example/a.png",
    age_verified: true,
  };
}

const PRODUCT_PHOTOS = ["/img/wine.jpg", "/img/beer.jpg", "/img/whiskey.jpg"];

/** Deterministic local photo served by vite public dir and backend dist. */
export function productPhoto(id: string): string {
  let hash = 0;
  for (const ch of id) hash = (hash * 31 + ch.charCodeAt(0)) >>> 0;
  return PRODUCT_PHOTOS[hash % PRODUCT_PHOTOS.length];
}

export function makeProductCard(id = "p-1", overrides: Partial<ProductCard> = {}): ProductCard {
  return {
    id,
    name: "Виски Выдержанный",
    kind: "spirits",
    brand: "Гусь",
    price: { amount_minor: 299900, currency: "RUB" },
    photo_url: productPhoto(id),
    ...overrides,
  };
}

export function makeCartItem(productId = "p-1", qty = 1): CartItem {
  return { product_id: productId, qty, card: makeProductCard(productId) };
}

export function makeCart(items: CartItem[] = [makeCartItem()], shopId?: string): Cart {
  const total = items.reduce((sum, i) => sum + (i.card?.price.amount_minor ?? 0) * i.qty, 0);
  return { items, total: { amount_minor: total, currency: "RUB" }, shop_id: shopId ?? null };
}

export function makeMe(user: User = makeBuyer(), addresses: Address[] = []): MeAggregate {
  return { user, profile: makeProfile(user.id), cart: makeCart(), addresses };
}

export function makeTokens(user: User = makeBuyer()): {
  user: User;
  access_token: string;
  refresh_token: string;
  refresh: { access_token: string; refresh_token: string };
} {
  return {
    user,
    access_token: "access-1",
    refresh_token: "refresh-1",
    refresh: { access_token: "access-2", refresh_token: "refresh-2" },
  };
}

export function makeAddress(id = "a-1", overrides: Partial<Address> = {}): Address {
  return {
    id,
    label: "Дом",
    line: "ул. Ленина, 1",
    city: "Москва",
    postal_code: "101000",
    is_default: true,
    ...overrides,
  };
}

export function makeShop(id = "s-center", overrides: Partial<Shop> = {}): Shop {
  const names: Record<string, { name: string; address_line: string }> = {
    "s-center": { name: "Alkogoose — Tverskaya", address_line: "ул. Тверская, 12, Москва" },
    "s-north": { name: "Alkogoose — Sever", address_line: "Дмитровское шоссе, 55, Москва" },
    "s-south": { name: "Alkogoose — Yug", address_line: "Каширское шоссе, 39, Москва" },
  };
  const known = names[id] ?? { name: `Alkogoose — ${id}`, address_line: `${id}, Москва` };
  return { id, city: "Moscow", ...known, ...overrides };
}

export function makeUserPublic(id = "u-1"): UserPublic {
  return {
    id,
    name: "Покупатель",
    age_verified: true,
    created_at: "2026-01-01T00:00:00Z",
  };
}

export function makeUpload(): Upload {
  return {
    upload_id: "up-1",
    upload_url: "https://upload.example/up-1",
    expires_at: "2026-01-02T00:00:00Z",
  };
}

export function makeMediaConfirm(id = "up-1"): MediaConfirm {
  return { media_id: `media-${id}`, url: "https://cdn.example/m.png" };
}

export function makeProductDetail(id = "p-1"): ProductDetail {
  return {
    id,
    name: "Виски Выдержанный",
    description: "Описание",
    kind: "spirits",
    brand: "Гусь",
    abv_bp: 4500,
    volume_ml: 700,
    vintage_year: 2015,
    price: { amount_minor: 299900, currency: "RUB" },
    tags: ["smoke"],
    photo_urls: [productPhoto(id)],
    in_stock: true,
  };
}

export function makeProduct(id = "p-1"): Product {
  return {
    id,
    sku: `SKU-${id}`,
    name: "Виски Выдержанный",
    description: "Описание",
    kind: "spirits",
    brand: "Гусь",
    abv_bp: 4500,
    volume_ml: 700,
    vintage_year: 2015,
    price: { amount_minor: 299900, currency: "RUB" },
    tags: ["smoke"],
    photo_urls: [productPhoto(id)],
    in_stock: true,
    created_at: "2026-01-01T00:00:00Z",
  };
}

export function makePage(
  page = 1,
  page_size = 20,
  total = 1,
): { page: number; page_size: number; total: number } {
  return { page, page_size, total };
}

export function makeRecommendations(): Recommendation[] {
  return [
    { card: makeProductCard("p-1"), score: 0.9, reason: "под вайб" },
    { card: makeProductCard("p-2"), score: 0.7, reason: "похожее" },
  ];
}

export function makeOccasions(): Occasion[] {
  return [
    { slug: "dinner", title: "Ужин" },
    { slug: "party", title: "Вечеринка" },
  ];
}

export function makeOrder(
  id = "o-1",
  overrides: Partial<Order> = {},
  status: Order["status"] = "created",
): Order {
  return {
    items: [
      {
        product_id: "p-1",
        name: "Виски",
        qty: 1,
        price: { amount_minor: 299900, currency: "RUB" },
      },
    ],
    total: { amount_minor: 299900, currency: "RUB" },
    address_line: "ул. Ленина, 1",
    slot: "2026-11-04T10:00:00Z",
    created_at: "2026-11-03T00:00:00Z",
    ...overrides,
    id: overrides.id ?? id,
    status: overrides.status ?? status,
  };
}

export function makeOrderWithPayment(id = "o-1"): OrderWithPayment {
  const o = makeOrder(id);
  return {
    ...o,
    payment: { id: "pay-1", status: "pending", provider: "stub" },
  };
}

export function makePayment(
  id = "pay-1",
  orderId = "o-1",
  status: PaymentStatus = "pending",
): Payment {
  return {
    id,
    order_id: orderId,
    provider: "stub",
    status,
    amount: { amount_minor: 299900, currency: "RUB" },
    created_at: "2026-11-03T00:00:00Z",
  };
}
