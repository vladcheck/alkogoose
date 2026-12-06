// TS interfaces 1:1 with api/swagger.yaml (28 schemas + inline bodies).
// snake_case keys preserved.

export interface ApiError {
  status: number;
  code: string;
  message: string;
}

// --- schemas ---

export interface ErrorBody {
  code: string;
  message: string;
}

export interface Money {
  amount_minor: number;
  currency: string;
}

export interface Page {
  page: number;
  page_size: number;
  total: number;
}

export type Role = "buyer" | "admin";

export interface User {
  id: string;
  email: string;
  roles: Role[];
  created_at: string;
}

export interface UserPublic {
  id: string;
  name: string;
  age_verified: boolean;
  created_at: string;
}

export interface Profile {
  id: string;
  full_name: string;
  birthdate?: string;
  avatar_url?: string;
  age_verified: boolean;
}

export interface Shop {
  id: string;
  name: string;
  address_line: string;
  city?: string;
}

export interface Address {
  id: string;
  label: string;
  line: string;
  city?: string;
  postal_code?: string;
  is_default: boolean;
}

export interface CartItem {
  product_id: string;
  qty: number;
  card?: ProductCard;
}

export interface Cart {
  /** Shop the cart is bound to; absent until the buyer picks a shop. */
  shop_id?: string | null;
  /** Server snapshot of the bound shop (swagger Cart.shop); may be absent. */
  shop?: Shop | null;
  items: CartItem[];
  total: Money;
}

export interface CartPut {
  items: { product_id: string; qty: number }[];
  /** Rebind the cart to a shop (used by the shop-pick flow). */
  shop_id?: string | null;
}
export type CartLineChangeReason = "adjusted" | "dropped";

export interface CartLineChange {
  product_id: string;
  old_qty: number;
  new_qty: number;
  reason: CartLineChangeReason;
}

export interface CartRevalidateResult {
  cart: Cart;
  changes: CartLineChange[];
}

export interface MeAggregate {
  user: User;
  profile: Profile;
  cart: Cart;
  addresses: Address[];
}

export interface Upload {
  upload_id: string;
  upload_url: string;
  expires_at: string;
}

export interface MediaConfirm {
  media_id: string;
  url: string;
}

export interface ProductCard {
  id: string;
  name: string;
  kind: string;
  brand?: string;
  abv_bp?: number;
  abv_mode?: "unknown" | "exact" | "max";
  non_alcoholic?: boolean;
  price: Money;
  photo_url?: string;
  /**
   * Per-item stock hint for the picked shop (present only on shop-scoped listings). Absent
   * pre-pick: no availability signals are shown at all.
   */
  in_stock?: boolean;
  stock_qty?: number;
}

export interface ProductDetail {
  id: string;
  name: string;
  description?: string;
  kind: string;
  brand?: string;
  abv_bp?: number;
  abv_mode?: "unknown" | "exact" | "max";
  non_alcoholic?: boolean;
  volume_ml?: number;
  vintage_year?: number;
  price: Money;
  tags?: string[];
  photo_urls?: string[];
  in_stock: boolean;
}

export interface Product {
  id: string;
  sku: string;
  name: string;
  description?: string;
  kind: string;
  brand?: string;
  abv_bp?: number;
  abv_mode?: "unknown" | "exact" | "max";
  non_alcoholic?: boolean;
  volume_ml?: number;
  vintage_year?: number;
  price: Money;
  tags?: string[];
  photo_urls?: string[];
  in_stock: boolean;
  created_at: string;
}

export interface Recommendation {
  card: ProductCard & { abv_bp?: number; volume_ml?: number };
  score: number;
  reason: string;
}

export interface RecommendRequest {
  vibe_text: string;
  limit?: number;
  shop_id?: string;
  occasion_tags?: string[];
  preferred_kinds?: string[];
  max_price?: number;
  budget?: number;
}

export interface RecommendResponse {
  items: Recommendation[];
  request_id: string;
  status: "matched" | "no_match";
  summary: string[];
  message?: string;
  shop?: { id: string; name: string };
}

export interface Occasion {
  slug: string;
  title: string;
}

export interface OrderItem {
  product_id: string;
  name: string;
  qty: number;
  price: Money;
}

export type OrderStatus =
  | "created"
  | "payment_pending"
  | "paid"
  | "delivering"
  | "delivered"
  | "cancelled"
  | "unpayable";

export interface Order {
  id: string;
  status: OrderStatus;
  items: OrderItem[];
  total: Money;
  address_line: string;
  slot: string;
  created_at: string;
}

export type PaymentStatus = "pending" | "succeeded" | "failed" | "refunded" | "partially_refunded";

export interface PaymentSummary {
  id: string;
  status: PaymentStatus;
  provider: string;
}

export interface OrderWithPayment {
  shop_id?: string;
  id: string;
  status: OrderStatus;
  items: OrderItem[];
  total: Money;
  address_line: string;
  slot: string;
  created_at: string;
  payment: PaymentSummary;
}

export interface Payment {
  id: string;
  order_id: string;
  provider: string;
  status: PaymentStatus;
  amount: Money;
  created_at: string;
}

export interface RefundRequest {
  amount_minor?: number;
}

export interface WebhookRequest {
  provider: string;
  payload: Record<string, unknown>;
  signature: string;
}

export interface WebhookAck {
  payment_id: string;
  processed: boolean;
}

export interface RoleAssign {
  role: Role;
}

// --- inline request/response bodies ---

export interface AuthTokens {
  user: User;
  access_token: string;
  refresh_token: string;
}

export interface LoginBody {
  email: string;
  password: string;
}

export interface RegisterBody {
  email: string;
  password: string;
  full_name: string;
  birthdate: string;
}

export interface RefreshBody {
  refresh_token: string;
}

export interface RefreshTokens {
  access_token: string;
  refresh_token: string;
}

export interface AddressBody {
  label: string;
  line: string;
  city?: string;
  postal_code?: string;
  is_default?: boolean;
}

export interface ProfilePatch {
  full_name?: string;
  birthdate?: string;
  avatar_media_id?: string;
}

export interface UploadBody {
  filename: string;
  content_type: string;
  size_bytes: number;
}

export interface ProductCreate {
  sku: string;
  name: string;
  description?: string;
  kind: string;
  brand?: string;
  abv_bp?: number;
  abv_mode?: "unknown" | "exact" | "max";
  non_alcoholic?: boolean;
  volume_ml?: number;
  vintage_year?: number;
  price: Money;
  tags?: string[];
  photo_media_ids?: string[];
}

export interface ProductPatch {
  name?: string;
  description?: string;
  brand?: string;
  abv_bp?: number;
  abv_mode?: "unknown" | "exact" | "max";
  non_alcoholic?: boolean;
  volume_ml?: number;
  vintage_year?: number;
  price?: Money;
  tags?: string[];
  photo_media_ids?: string[];
  retain_photo_urls?: string[];
  in_stock?: boolean;
}

export interface StatusBody {
  status: OrderStatus;
}

export interface PayBody {
  provider: string;
}

export interface FeedbackBody {
  product_id: string;
  rating: number;
}

export interface CreateOrderBody {
  /** Pickup window. The address snapshot comes from the picked shop. */
  slot: string;
}

export interface PayResult {
  payment: Payment;
  payment_url: string;
}
