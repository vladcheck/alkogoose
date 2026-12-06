import pw from '/Users/vlad.valekzhanin/.local/share/fnm/node-versions/v24.22.0/installation/lib/node_modules/playwright/index.js';
const { chromium } = pw;
import { mkdirSync } from 'fs';

const BASE = 'http://localhost:8080';
const OUT = 'docs/presentation/img';
mkdirSync(OUT, { recursive: true });

const shots = process.argv.slice(2);

async function shoot(page, path, name, extra) {
  await page.goto(BASE + path, { waitUntil: 'networkidle' });
  await page.waitForTimeout(1500);
  if (extra) await extra();
  await page.screenshot({ path: `${OUT}/${name}.png`, fullPage: true });
  console.log('saved', name);
}

const browser = await chromium.launch();
const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
const page = await ctx.newPage();

// login as admin
await page.goto(BASE + '/login', { waitUntil: 'networkidle' });
await page.waitForTimeout(800);
await page.screenshot({ path: `${OUT}/login.png`, fullPage: true });
console.log('saved login');

const email = process.env.DECK_ADMIN_EMAIL || 'admin@alkogoose.local';
const adminPw = process.env.DECK_ADMIN_PW || 'admin-deck-123';
await page.fill('input[type="email"], input[name="email"]', email);
await page.fill('input[type="password"], input[name="password"]', adminPw);
await Promise.all([
  page.waitForURL((u) => !u.pathname.includes('/login'), { timeout: 15000 }).catch(() => {}),
  page.click('button[type="submit"]'),
]);
await page.waitForTimeout(1500);
const body = await page.textContent('body');
console.log('login looked', body && body.includes('Выйти') || body.includes('admin') ? 'ok' : 'suspicious');
await page.screenshot({ path: `${OUT}/after-login.png`, fullPage: true });

const want = (n) => shots.length === 0 || shots.includes(n);

if (want('catalog')) await shoot(page, '/', 'catalog');
if (want('product')) {
  // pick first product link from catalog
  await page.goto(BASE + '/', { waitUntil: 'networkidle' });
  const link = page.locator('a[href^="/product/"]').first();
  const href = await link.getAttribute('href').catch(() => null);
  if (href) await shoot(page, href, 'product');
  else console.log('no product link found');
}
if (want('cart')) await shoot(page, '/cart', 'cart');
if (want('profile')) await shoot(page, '/profile', 'profile');
if (want('orders')) await shoot(page, '/orders', 'orders');
if (want('admin_users')) await shoot(page, '/admin/users', 'admin-users');
if (want('admin_products')) await shoot(page, '/admin/products', 'admin-products');
if (want('admin_orders')) await shoot(page, '/admin/orders', 'admin-orders');
if (want('vibe')) {
  // vibe page: fill free-text vibe, submit, capture before + results
  await page.goto(BASE + '/vibe', { waitUntil: 'networkidle' });
  await page.waitForTimeout(1000);
  const ta = page.locator('textarea').first();
  await ta.fill('лёгкий летний вечер на даче с друзьями, что-нибудь освежающее');
  await page.waitForTimeout(300);
  await page.screenshot({ path: `${OUT}/vibe-form.png`, fullPage: true });
  console.log('saved vibe-form');
  await page.click('button[type="submit"]');
  await page.waitForTimeout(5000);
  await page.screenshot({ path: `${OUT}/vibe-recommendations.png`, fullPage: true });
  console.log('saved vibe-recommendations');
}

await browser.close();
