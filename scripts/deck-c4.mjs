import pw from '/Users/vlad.valekzhanin/.local/share/fnm/node-versions/v24.22.0/installation/lib/node_modules/playwright/index.js';
const { chromium } = pw;

const browser = await chromium.launch();
const ctx = await browser.newContext({ viewport: { width: 1920, height: 1080 }, deviceScaleFactor: 2 });
const page = await ctx.newPage();
await page.goto('https://playground.likec4.dev/share/VQE-m8zEqZ/view/index/', { waitUntil: 'networkidle', timeout: 60000 });
// wait for svg canvas to render
await page.waitForSelector('svg', { timeout: 60000 });
await page.waitForTimeout(6000);
// hide any floating UI chrome if possible
await page.screenshot({ path: 'docs/presentation/img/architecture-c4.png', fullPage: true });
console.log('saved architecture-c4');
await browser.close();
