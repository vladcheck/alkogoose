// k6 stress profile for the AlkoGoose gateway (host port 8080).
// Usage: k6 run scripts/k6-stress.js
//
// Mix per iteration: guest catalog browse, product card, a vibe
// recommendation (TEI embed + pgvector hybrid search), and with
// probability ~30% a buyer flow: login, cart put, pickup order
// (emits the Kafka order event). Runs ~9 minutes: ramp 1m → hold 7m
// (24 VUs) → ramp 1m.
import http from "k6/http";
import { check, sleep } from "k6";

const BASE = __ENV.BASE || "http://localhost:8080";

const VIBES = [
  { text: "лёгкий летний вечер на даче, что-нибудь освежающее", tags: [], budget: 2500 },
  { text: "романтический ужин при свечах", tags: ["свидание"], budget: 4000 },
  { text: "громкая вечеринка с друзьями до утра", tags: ["вечеринка"], budget: 3500 },
  { text: "подарок человеку, который ценит виски", tags: ["подарок"], budget: 6000 },
  { text: "тихий зимний вечер с книгой у камина", tags: [], budget: 3000 },
  { text: "легкий аперитив перед ужином", tags: [], budget: 1500 },
  { text: "тёплый осенний вечер, что-нибудь согревающее и крепкое", tags: [], budget: 2800 },
];

export const options = {
  stages: [
    { duration: "1m", target: 24 },
    { duration: "7m", target: 24 },
    { duration: "1m", target: 0 },
  ],
  thresholds: {
    // Generous — the run is for dashboard screenshots, not a gate.
    http_req_failed: ["rate<0.05"],
  },
  summaryTrendStats: ["avg", "p(95)", "max"],
};

let productIds = [];
let shopId = "";
let occasions = [];
let buyerToken = "";

function initOnce() {
  const cat = http.get(`${BASE}/v1/catalog?page=1`);
  try {
    const body = cat.json();
    const list = body.items || body.products || [];
    productIds = list.map((p) => p.id).filter(Boolean);
  } catch (_) {}
  const shops = http.get(`${BASE}/v1/shops`);
  try {
    const body = shops.json();
    const list = body.items || body.shops || [];
    shopId = list.length ? list[0].id : "";
  } catch (_) {}
  const occ = http.get(`${BASE}/v1/vibe/occasions`);
  try {
    const body = occ.json();
    const list = body.items || body.occasions || [];
    occasions = list.map((o) => o.slug || o.name || o.id).filter(Boolean);
  } catch (_) {}
}

function login() {
  const res = http.post(
    `${BASE}/v1/auth/login`,
    JSON.stringify({ email: "ivan.petrov@example.com", password: "buyer-stress-pass" }),
    { headers: { "Content-Type": "application/json" } },
  );
  if (res.status === 200) buyerToken = res.json("access_token");
  return buyerToken;
}

export function setup() {
  initOnce();
  if (!productIds.length) throw new Error("catalog empty — is the gateway up on 8080?");
  return { productIds, shopId, occasions };
}

export default function (data) {
  const jar = http.cookieJar();
  // --- guest browse ---
  const cat = http.get(`${BASE}/v1/catalog?page=${1 + (Math.floor(Math.random() * 3))}`);
  check(cat, { "catalog 200": (r) => r.status === 200 });
  const pid = data.productIds[Math.floor(Math.random() * data.productIds.length)];
  const prod = http.get(`${BASE}/v1/catalog/${pid}`);
  check(prod, { "product 200": (r) => r.status === 200 });

  // --- vibe recommendation ---
  const v = VIBES[Math.floor(Math.random() * VIBES.length)];
  const tags = v.tags.filter((t) => (data.occasions || []).includes(t));
  const vibe = http.post(
    `${BASE}/v1/vibe/recommendations`,
    JSON.stringify({ vibe_text: v.text, occasion_tags: tags, budget: v.budget }),
    { headers: { "Content-Type": "application/json" } },
  );
  check(vibe, { "vibe 200": (r) => r.status === 200 });

  // --- buyer flow (~30%) ---
  if (Math.random() < 0.3) {
    if (!buyerToken) login();
    if (buyerToken) {
      const auth = { headers: { "Content-Type": "application/json", Authorization: `Bearer ${buyerToken}` } };
      const picks = [];
      const n = 1 + Math.floor(Math.random() * 3);
      for (let i = 0; i < n; i++) {
        picks.push({
          product_id: data.productIds[Math.floor(Math.random() * data.productIds.length)],
          qty: 1 + Math.floor(Math.random() * 2),
        });
      }
      const put = http.put(
        `${BASE}/v1/cart`,
        JSON.stringify({ shop_id: data.shopId || undefined, items: picks }),
        auth,
      );
      check(put, { "cart 200/409": (r) => r.status === 200 || r.status === 409 });
      http.post(`${BASE}/v1/cart/sync`, null, auth);
      const order = http.post(`${BASE}/v1/orders`, JSON.stringify({}), auth);
      check(order, { "order 201/4xx": (r) => r.status < 500 });
    }
  }
  jar.clear(); // keep the cookie jar light across iterations
  sleep(1 + Math.random());
}

export function handleSummary(sum) {
  const lines = [];
  for (const [name, s] of Object.entries(sum.metrics)) {
    if (s.values && (name.startsWith("http_req_duration{") || name === "http_req_duration" || name === "http_reqs" || name === "http_req_failed")) {
      lines.push(`${name} ${JSON.stringify(s.values)}`);
    }
  }
  return { stdout: `\n=== stress summary ===\n${lines.join("\n")}\n` };
}
