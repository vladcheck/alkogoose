#!/usr/bin/env node
// AlkoGoose project deck generator (replaces the MCP-generated deck).
//
// Usage:   NODE_PATH=$(npm root -g) node scripts/build-deck.mjs <output.pptx>
// Deps:    pptxgenjs, sharp, react, react-dom, react-icons (global or local)
//
// Pipeline: crop/downscale screenshots from docs/presentation/img (max long
// edge 1920px), round their corners (deck motif), render icons from
// react-icons via sharp, then build a structured deck: theme -> masters ->
// sections -> slides. Theme colors are applied post-write by the pptx skill's
// apply_theme.js.
import { createRequire } from "module";
import { mkdirSync } from "fs";
import path from "path";
import { fileURLToPath } from "url";

const require = createRequire(import.meta.url);
const pptxgen = require("pptxgenjs");
const sharp = require("sharp");
const React = require("react");
const ReactDOMServer = require("react-dom/server");
const fa = require("react-icons/fa");
const gi = require("react-icons/gi");

const HERE = path.dirname(fileURLToPath(import.meta.url));
const WT = path.resolve(HERE, "..");
const SRC = path.join(WT, "docs", "presentation", "img");
const OUT = process.argv[2] || path.join(WT, "docs", "presentation", "overview.pptx");
const TMP = "/tmp/spo-deck-img";
mkdirSync(TMP, { recursive: true });

// ---------- palette & type ----------
const BERRY = "6D2E46"; // primary
const BERRY_DEEP = "4A1E30"; // panels on dark slides
const GOLD = "D4A24E"; // sharp accent
const CREAM = "ECE2D0"; // sparingly, cards + dark-slide text
const INK = "2B2024";
const MUTED = "77655C";
const WHITE = "FFFFFF";
const HEAD = "Cambria";
const BODY = "Calibri";

const W = 13.333;
const H = 7.5;

const THEME = {
  name: "AlkoGoose Berry",
  headFontFace: HEAD,
  bodyFontFace: BODY,
  colors: {
    dk1: INK, lt1: WHITE, dk2: BERRY, lt2: CREAM,
    accent1: BERRY, accent2: GOLD, accent3: "A26769", accent4: BERRY_DEEP,
    accent5: "8C5A6E", accent6: "B9A99B",
    hlink: BERRY, folHlink: "A26769",
  },
};

// ---------- image prep (crop -> downscale -> rounded corners) ----------
async function prep(name, { crop, maxEdge = 1920, tag } = {}) {
  let pipe = sharp(path.join(SRC, `${name}.png`));
  if (crop) pipe = pipe.extract(crop);
  let buf = await pipe.png().toBuffer();
  let meta = await sharp(buf).metadata();
  if (Math.max(meta.width, meta.height) > maxEdge) {
    buf = await sharp(buf)
      .resize({ width: meta.width >= meta.height ? maxEdge : undefined, height: meta.height > meta.width ? maxEdge : undefined, fit: "inside" })
      .png()
      .toBuffer();
    meta = await sharp(buf).metadata();
  }
  const r = Math.max(14, Math.round(Math.min(meta.width, meta.height) * 0.022));
  const mask = Buffer.from(
    `<svg width="${meta.width}" height="${meta.height}"><rect x="0" y="0" width="${meta.width}" height="${meta.height}" rx="${r}" ry="${r}" fill="white"/></svg>`,
  );
  buf = await sharp(buf).composite([{ input: mask, blend: "dest-in" }]).png().toBuffer();
  const file = path.join(TMP, `${name}${tag ? `-${tag}` : ""}.png`);
  await sharp(buf).toFile(file);
  return { file, w: meta.width, h: meta.height, ar: meta.width / meta.height };
}

// ---------- icon rendering (react-icons -> svg -> png data uri) ----------
const iconCache = new Map();
async function icon(Icon, hex, px = 256) {
  const key = `${Icon.name}|${hex}`;
  if (iconCache.has(key)) return iconCache.get(key);
  const svg = ReactDOMServer.renderToStaticMarkup(React.createElement(Icon, { color: `#${hex}`, size: px }));
  const buf = await sharp(Buffer.from(svg)).resize(px, px, { fit: "contain", background: { r: 0, g: 0, b: 0, alpha: 0 } }).png().toBuffer();
  const uri = "image/png;base64," + buf.toString("base64");
  iconCache.set(key, uri);
  return uri;
}

// ---------- helpers ----------
const shadow = () => ({ type: "outer", angle: 90, offset: 0.05, blur: 7, color: "2A1420", opacity: 0.3 });
const chipW = (t) => 0.34 + t.length * 0.09;

// chip pill on top of a framed screenshot
function chipOn(slide, pres, { x, y, text }) {
  slide.addText(text, {
    shape: pres.shapes.ROUNDED_RECTANGLE, rectRadius: 0.15,
    x, y, w: chipW(text), h: 0.33,
    fill: { color: BERRY }, color: CREAM,
    fontFace: BODY, fontSize: 11.5, bold: true, align: "center", valign: "middle",
    margin: 0, isTextBox: true, objectName: `chip:${text}`,
  });
}

function placeImg(slide, pres, img, { x, y, w, h, chip }) {
  const ww = w ?? h * img.ar;
  const hh = h ?? w / img.ar;
  slide.addImage({ path: img.file, x, y, w: ww, h: hh, shadow: shadow(), objectName: `img:${path.basename(img.file)}` });
  if (chip) chipOn(slide, pres, { x: x + 0.16, y: y + 0.16, text: chip });
  return { x, y, w: ww, h: hh };
}

// icon inside a colored circle
function iconCircle(slide, pres, { x, y, d = 0.62, fill = BERRY, data, objectName }) {
  slide.addShape(pres.shapes.OVAL, { x, y, w: d, h: d, fill: { color: fill }, objectName: objectName || "icon-circle" });
  const s = d * 0.5;
  slide.addImage({ data, x: x + (d - s) / 2, y: y + (d - s) / 2, w: s, h: s, objectName: "icon" });
}

// bold header + muted description row with a leading icon circle
function iconRow(slide, pres, { x, y, w, data, head, desc, headSize = 18, descSize = 14.5, d = 0.66 }) {
  iconCircle(slide, pres, { x, y: y + 0.04, d, data });
  slide.addText(head, {
    x: x + d + 0.24, y: y - 0.02, w: w - d - 0.24, h: 0.38,
    fontFace: BODY, fontSize: headSize, bold: true, color: INK, align: "left", valign: "top",
    margin: 0, isTextBox: true, objectName: `head:${head.slice(0, 18)}`,
  });
  slide.addText(desc, {
    x: x + d + 0.24, y: y + 0.38, w: w - d - 0.24, h: 0.7,
    fontFace: BODY, fontSize: descSize, color: MUTED, align: "left", valign: "top",
    margin: 0, isTextBox: true, objectName: `desc:${head.slice(0, 18)}`,
  });
}

// rounded info card with icon, header and body text (cream fill on light slides)
function card(slide, pres, { x, y, w, h, data, head, body, bullets }) {
  slide.addShape(pres.shapes.ROUNDED_RECTANGLE, {
    x, y, w, h, rectRadius: 0.12, fill: { color: CREAM }, shadow: shadow(), objectName: `card:${head.slice(0, 18)}`,
  });
  iconCircle(slide, pres, { x: x + 0.28, y: y + 0.26, d: 0.5, data });
  slide.addText(head, {
    x: x + 0.95, y: y + 0.28, w: w - 1.2, h: 0.46,
    fontFace: BODY, fontSize: 16, bold: true, color: INK, align: "left", valign: "middle",
    margin: 0, isTextBox: true, objectName: `cardhead:${head.slice(0, 18)}`,
  });
  if (bullets) {
    const items = bullets.map((t, i) => ({
      text: t, options: { bullet: { code: "2022", indent: 10 }, color: MUTED, breakLine: i < bullets.length - 1, paraSpaceAfter: 6 },
    }));
    slide.addText(items, {
      x: x + 0.32, y: y + 0.9, w: w - 0.6, h: h - 1.05,
      fontFace: BODY, fontSize: 13.5, align: "left", valign: "top", margin: 0, isTextBox: true, objectName: `cardbody:${head.slice(0, 18)}`,
    });
  } else {
    slide.addText(body, {
      x: x + 0.32, y: y + 0.88, w: w - 0.6, h: h - 1.03,
      fontFace: BODY, fontSize: 13.5, color: MUTED, align: "left", valign: "top", margin: 0, isTextBox: true, objectName: `cardbody:${head.slice(0, 18)}`,
    });
  }
}

// ---------- build ----------
const pres = new pptxgen();
pres.layout = "LAYOUT_WIDE";
pres.author = "AlkoGoose";
pres.title = "AlkoGoose — обзор проекта";
pres.subject = "Витрина, заказы, vibe-подбор и архитектура";
pres.theme = { headFontFace: HEAD, bodyFontFace: BODY };

const SH = pres.shapes ?? { OVAL: "ellipse", ROUNDED_RECTANGLE: "roundRect", LINE: "line" };

pres.defineSlideMaster({
  title: "COVER",
  background: { color: BERRY },
  objects: [],
});
pres.defineSlideMaster({
  title: "DARK",
  background: { color: BERRY },
  slideNumber: { x: 12.45, y: 7.05, w: 0.6, h: 0.3, fontFace: BODY, fontSize: 10, color: CREAM, align: "right" },
  objects: [
    { placeholder: { text: "Title", options: { name: "title", type: "title", x: 0.6, y: 0.42, w: 12.13, h: 0.95, fontFace: HEAD, fontSize: 28, bold: true, color: CREAM, align: "left", valign: "top" } } },
  ],
});
pres.defineSlideMaster({
  title: "LIGHT",
  background: { color: WHITE },
  slideNumber: { x: 12.45, y: 7.05, w: 0.6, h: 0.3, fontFace: BODY, fontSize: 10, color: MUTED, align: "right" },
  objects: [
    { placeholder: { text: "Title", options: { name: "title", type: "title", x: 0.6, y: 0.42, w: 12.13, h: 0.95, fontFace: HEAD, fontSize: 28, bold: true, color: BERRY, align: "left", valign: "top" } } },
  ],
});

const secs = { overview: "Обзор", ui: "Интерфейс", arch: "Архитектура", vibe: "Vibe-подбор", obs: "Наблюдаемость", fin: "Итоги" };
function section(title) { pres.addSection({ title }); }
function slide(master, secTitle) { return pres.addSlide({ masterName: master, sectionTitle: secTitle }); }

(async () => {
  // ---- images ----
  const [catalog, product, cart, login, orders, profile, admUsers, admProducts, admOrders, vibeForm, recoCards, recoRefine, obsGateway, obsKafka, obsPostgres, obsTei, c4] = await Promise.all([
    prep("catalog", { crop: { left: 0, top: 330, width: 1440, height: 1810 } }),
    prep("product"),
    prep("cart"),
    prep("login", { crop: { left: 0, top: 0, width: 1440, height: 620 } }),
    prep("orders"),
    prep("profile"),
    prep("admin-users", { crop: { left: 0, top: 0, width: 1440, height: 1000 } }),
    prep("admin-products", { crop: { left: 0, top: 0, width: 1440, height: 1150 } }),
    prep("admin-orders"),
    prep("vibe-form"),
    prep("vibe-recommendations", { crop: { left: 340, top: 1000, width: 760, height: 640 } }),
    prep("vibe-recommendations", { crop: { left: 330, top: 2590, width: 780, height: 170 }, tag: "refine" }),
    prep("obs-gateway", { crop: { left: 0, top: 0, width: 3200, height: 1400 } }),
    prep("obs-kafka", { crop: { left: 0, top: 0, width: 3200, height: 1400 } }),
    prep("obs-postgres", { crop: { left: 0, top: 0, width: 3200, height: 1340 } }),
    prep("obs-tei", { crop: { left: 0, top: 0, width: 3200, height: 1340 } }),
    prep("architecture-c4"),
  ]);

  // ---- icons ----
  const [icGooseB, icStore, icClip, icMagic, icUsers, icComment, icCal, icBottle, icSearch,
    icSpy, icBox, icUser, icUserShield, icWarehouse, icServer, icGlobe, icDocker, icShield,
    icFlask, icBug, icRoute, icChart, icLink, icWindow, icCogs, icStream, icFile, icTacho, icChartBar, icGooseG] = await Promise.all([
    icon(gi.GiGoose, BERRY), icon(fa.FaStore, WHITE), icon(fa.FaClipboardList, WHITE), icon(fa.FaMagic, WHITE), icon(fa.FaUsers, WHITE),
    icon(fa.FaCommentDots, WHITE), icon(fa.FaCalendarCheck, WHITE), icon(fa.FaWineBottle, WHITE), icon(fa.FaSearch, WHITE),
    icon(fa.FaUserSecret, WHITE), icon(fa.FaBoxOpen, WHITE), icon(fa.FaUserCircle, WHITE), icon(fa.FaUserShield, WHITE),
    icon(fa.FaWarehouse, WHITE), icon(fa.FaServer, WHITE), icon(fa.FaGlobe, WHITE), icon(fa.FaDocker, WHITE), icon(fa.FaShieldAlt, WHITE),
    icon(fa.FaFlask, WHITE), icon(fa.FaBug, BERRY), icon(fa.FaRoute, GOLD), icon(fa.FaChartLine, GOLD), icon(fa.FaLink, GOLD),
    icon(fa.FaWindowMaximize, BERRY), icon(fa.FaCogs, BERRY), icon(fa.FaStream, BERRY), icon(fa.FaFileAlt, BERRY),
    icon(fa.FaTachometerAlt, BERRY), icon(fa.FaChartBar, CREAM), icon(gi.GiGoose, GOLD),
  ]);

  // ================= S1 Титул =================
  section(secs.overview);
  {
    const s = slide("COVER", secs.overview);
    iconCircle(s, pres, { x: 0.75, y: 1.1, d: 0.95, fill: CREAM, data: icGooseB, objectName: "cover-goose" });
    s.addText("AlkoGoose", {
      x: 0.72, y: 2.2, w: 9.2, h: 1.35, fontFace: HEAD, fontSize: 66, bold: true, color: CREAM, align: "left", valign: "top",
      margin: 0, isTextBox: true, objectName: "cover-title",
    });
    s.addText("Магазин алкоголя «у дома» с подбором по настроению", {
      x: 0.75, y: 3.65, w: 9.2, h: 0.55, fontFace: HEAD, fontSize: 24, italic: true, color: GOLD, align: "left", valign: "top",
      margin: 0, isTextBox: true, objectName: "cover-sub",
    });
    s.addText("Go + React · Postgres с векторным поиском · Kafka · свои эмбеддинги (TEI)", {
      x: 0.75, y: 4.45, w: 9.2, h: 0.45, fontFace: BODY, fontSize: 16, color: CREAM, align: "left", valign: "top",
      margin: 0, isTextBox: true, objectName: "cover-meta",
    });
    ["Витрина и заказы", "Вайб-подбор", "Админ-панель"].forEach((t, i) => {
      s.addText(t, {
        shape: SH.ROUNDED_RECTANGLE, rectRadius: 0.16, x: 9.85, y: 2.5 + i * 0.72, w: 2.9, h: 0.58,
        fill: { color: BERRY_DEEP }, color: CREAM, fontFace: BODY, fontSize: 14, align: "center", valign: "middle",
        margin: 0, isTextBox: true, objectName: `cover-chip-${i}`,
      });
    });
    s.addText("Выполнили: Валекжанин В.С. · Ляпунов Д.Д. · Шаломеенко А.А. · Кочегаров М.В.", {
      x: 0.75, y: 5.15, w: 9.2, h: 0.4, fontFace: BODY, fontSize: 15, color: CREAM, align: "left", valign: "top",
      margin: 0, isTextBox: true, objectName: "cover-authors",
    });
    s.addText("РТУ МИРЭА · группа ЭФБО-04-24 · декабрь 2026", {
      x: 0.75, y: 6.5, w: 6, h: 0.35, fontFace: BODY, fontSize: 12, color: "C9AE9E", align: "left", valign: "top",
      margin: 0, isTextBox: true, objectName: "cover-foot",
    });
    s.addNotes("AlkoGoose — магазин алкоголя с витриной, заказами и подбором напитков по свободному тексту-настроению. Бэкенд — Go BFF, который отдает встроенный React SPA с одного origin. Данные — Postgres с pgvector, события — Kafka, эмбеддинги — локальный сервис TEI. В презентации: интерфейс, архитектура, как устроен Вайб и наблюдаемость.");
  }

  // ================= S2 О проекте =================
  {
    const s = slide("LIGHT", secs.overview);
    s.addText("О проекте", { placeholder: "title", objectName: "s2-title" });
    iconRow(s, pres, { x: 0.6, y: 1.85, w: 6.15, data: icStore, head: "Витрина и каталог", desc: "Фильтры по типу, бренду и цене; карточка товара с тегами вкуса, ценой и наличием" });
    iconRow(s, pres, { x: 0.6, y: 3.5, w: 6.15, data: icClip, head: "Корзина, заказы, самовывоз", desc: "Гость собирает корзину без входа; покупатель оформляет самовывоз и оплату" });
    iconRow(s, pres, { x: 0.6, y: 5.15, w: 6.15, data: icMagic, head: "Вайб-подбор", desc: "Свободный текст про настроение → подборка с процентом совпадения и объяснением" });
    placeImg(s, pres, login, { x: 7.15, y: 1.9, w: 5.55, chip: "Вход и регистрация" });
    card(s, pres, {
      x: 7.15, y: 4.7, w: 5.55, h: 1.6, data: icUsers, head: "Три роли: гость, покупатель, админ",
      body: "витрина видна без входа; админ управляет товарами, заказами и пользователями",
    });
    s.addNotes("Три части продукта: витрина с каталогом и карточками, покупательский путь от корзины до заказа и Вайб — подбор по описанию настроения. Роли разграничены: гость может смотреть и собирать корзину, покупатель оформляет заказы, админ управляет контентом через отдельную панель.");
  }

  // ================= S3 Витрина =================
  section(secs.ui);
  {
    const s = slide("LIGHT", secs.ui);
    s.addText("Витрина: каталог и карточка товара", { placeholder: "title", objectName: "s3-title" });
    const c1 = placeImg(s, pres, catalog, { x: 1.35, y: 1.62, h: 5.45, chip: "Каталог и фильтры" });
    const cy = c1.y + c1.h / 2;
    placeImg(s, pres, product, { x: c1.x + c1.w + 0.5, y: cy - 2.42, h: 4.85, chip: "Карточка товара" });
    s.addNotes("Каталог: фильтры по типу напитка и бренду, сетка карточек с ценой и наличием. В карточке товара — теги вкуса и повода, объем, крепость и описание; теги используются и поиском, и Вайбом.");
  }

  // ================= S4 Корзина → заказ =================
  {
    const s = slide("LIGHT", secs.ui);
    s.addText("От корзины до заказа", { placeholder: "title", objectName: "s4-title" });
    s.addText("Гость — витрина и корзина без входа; покупатель — самовывоз, оплата и история заказов", {
      x: 0.6, y: 1.48, w: 12.1, h: 0.4, fontFace: BODY, fontSize: 15, color: MUTED, align: "left", valign: "top",
      margin: 0, isTextBox: true, objectName: "s4-lead",
    });
    const xs = [0.57, 4.77, 8.97];
    placeImg(s, pres, cart, { x: xs[0], y: 2.25, w: 3.8, chip: "Корзина" });
    placeImg(s, pres, orders, { x: xs[1], y: 2.25, w: 3.8, chip: "История заказов" });
    placeImg(s, pres, profile, { x: xs[2], y: 2.25, w: 3.8, chip: "Профиль" });
    const mini = [
      { data: icSpy, head: "Без входа", desc: "витрина, фильтры и корзина доступны гостю" },
      { data: icBox, head: "Самовывоз", desc: "остаток списывается при подтверждении, без брони" },
      { data: icUser, head: "Профиль", desc: "контакты, адрес и история покупок" },
    ];
    mini.forEach((m, i) => {
      iconCircle(s, pres, { x: xs[i], y: 5.4, d: 0.46, data: m.data });
      s.addText(m.head, {
        x: xs[i] + 0.6, y: 5.37, w: 3.2, h: 0.32, fontFace: BODY, fontSize: 15, bold: true, color: INK, align: "left", valign: "top",
        margin: 0, isTextBox: true, objectName: `s4-mini-h-${i}`,
      });
      s.addText(m.desc, {
        x: xs[i] + 0.6, y: 5.7, w: 3.2, h: 0.65, fontFace: BODY, fontSize: 13.5, color: MUTED, align: "left", valign: "top",
        margin: 0, isTextBox: true, objectName: `s4-mini-d-${i}`,
      });
    });
    s.addNotes("Покупательский путь: корзина работает у гостя без регистрации, при оформлении нужен вход. Заказы — самовывоз с оплатой; история и статусы — в кабинете. Склад без брони: остаток уменьшается только при подтверждении заказа (ADR-0003), отмены возвращают товар на витрину.");
  }

  // ================= S5 Админ-панель =================
  {
    const s = slide("LIGHT", secs.ui);
    s.addText("Админ-панель: товары, заказы, пользователи", { placeholder: "title", objectName: "s5-title" });
    placeImg(s, pres, admProducts, { x: 0.6, y: 1.7, h: 3.0, chip: "Товары" });
    placeImg(s, pres, admUsers, { x: 4.85, y: 1.7, h: 3.0, chip: "Пользователи и роли" });
    card(s, pres, {
      x: 9.73, y: 1.7, w: 3.0, h: 3.0, data: icUserShield, head: "Что умеет админка",
      bullets: ["SKU, цены и остатки — из таблицы", "Роли admin / buyer — в клик", "Статусы заказов и возвраты"],
    });
    placeImg(s, pres, admOrders, { x: 0.6, y: 5.0, h: 1.95, chip: "Заказы" });
    card(s, pres, {
      x: 4.3, y: 5.0, w: 8.43, h: 1.95, data: icWarehouse, head: "Склад без брони",
      body: "корзина не резервирует остаток; списание происходит при подтверждении заказа, отмена возвращает товар на витрину",
    });
    s.addNotes("Админ-панель — три раздела: товары (создание, цены, остатки), пользователи (роли admin/buyer, карточки) и заказы (статусы, возвраты). Отдельно зафиксировано решение ADR-0003: остаток не бронируется при добавлении в корзину — списание при подтверждении, отмена возвращает товар.");
  }

  // ================= S6 Архитектура (C4) =================
  section(secs.arch);
  {
    const s = slide("DARK", secs.arch);
    s.addText("Архитектура: из чего состоит система", { placeholder: "title", objectName: "s6-title" });
    const chips = [
      ["Go BFF — ", "сервер отдаёт и данные, и встроенный веб-интерфейс с одного адреса"],
      ["Postgres + pgvector — ", "товары, остатки и векторы для поиска по смыслу"],
      ["Kafka — ", "надёжная отправка событий и журнал действий"],
      ["TEI — ", "свой сервис эмбеддингов для Вайба"],
    ];
    chips.forEach(([lead, rest], i) => {
      const y = 1.72 + i * 1.34;
      s.addShape(SH.ROUNDED_RECTANGLE, { x: 0.6, y, w: 2.78, h: 1.12, rectRadius: 0.1, fill: { color: BERRY_DEEP }, objectName: `s6-chip-${i}` });
      s.addText([
        { text: lead, options: { bold: true, color: GOLD, breakLine: false } },
        { text: rest, options: { color: CREAM } },
      ], {
        x: 0.78, y: y + 0.08, w: 2.44, h: 0.96, fontFace: BODY, fontSize: 14, align: "left", valign: "middle",
        margin: 0, isTextBox: true, objectName: `s6-chiptext-${i}`,
      });
    });
    placeImg(s, pres, c4, { x: 3.62, y: 1.7, w: 9.2 });
    s.addNotes("Контекстная диаграмма системы: три роли — гость, покупатель, администратор — работают с AlkoGoose; наружу — только опциональный LLM-провайдер для переранжирования выдачи, с локальным фолбэком. Внутри: Go BFF со встроенным SPA, Postgres с pgvector, Kafka для событий и TEI как соседний сервис-эмбеддер.");
  }

  // ================= S7 Форма Вайба =================
  section(secs.vibe);
  {
    const s = slide("LIGHT", secs.vibe);
    s.addText("Форма Вайба: что вводит покупатель", { placeholder: "title", objectName: "s7-title" });
    placeImg(s, pres, vibeForm, { x: 0.6, y: 1.75, h: 4.9, chip: "страница /vibe" });
    iconRow(s, pres, { x: 6.7, y: 1.85, w: 6.0, data: icComment, head: "Настроение — свободный текст", desc: "«лёгкий летний вечер на даче…» — понимает русские и английские слова", headSize: 17, descSize: 14 });
    iconRow(s, pres, { x: 6.7, y: 3.15, w: 6.0, data: icCal, head: "Повод", desc: "свидание, вечеринка, подарок — усиливают совпадения", headSize: 17, descSize: 14 });
    iconRow(s, pres, { x: 6.7, y: 4.45, w: 6.0, data: icBottle, head: "Тип напитка и бюджет", desc: "вино, пиво, крепкий, ликёр, шампанское, сидр + ценовой потолок", headSize: 17, descSize: 14 });
    iconRow(s, pres, { x: 6.7, y: 5.75, w: 6.0, data: icSearch, head: "Результат", desc: "карточки с процентом совпадения, причиной и кнопкой «уточнить»", headSize: 17, descSize: 14 });
    s.addNotes("Форма Вайба: одно поле свободного текста плюс структурированные уточнители — повод (свидание, вечеринка, подарок), тип напитка и бюджет. Результат — карточки с процентом совпадения и человеческим объяснением, а если подбор не попал — можно уточнить запрос текстом.");
  }

  // ================= S8 Как работает Vibe =================
  {
    const s = slide("LIGHT", secs.vibe);
    s.addText("Как работает Vibe: от текста до карточки", { placeholder: "title", objectName: "s8-title" });
    s.addShape(SH.LINE, { x: 0.86, y: 2.0, w: 0, h: 4.46, line: { color: GOLD, width: 1.5 }, objectName: "s8-flowline" });
    const steps = [
      ["Вайб", "свободный текст + поводы, тип напитка и бюджет"],
      ["Эмбеддинг — TEI", "запрос превращается в вектор из 384 чисел"],
      ["Гибридный поиск — pgvector", "близость по смыслу (векторы) + теги, типы и остатки"],
      ["Итоговый ранжинг", "оценки от векторов и от правил складываются, повод и цена корректируют"],
      ["Рекомендации", "карточка + процент совпадения + человеческая причина"],
    ];
    steps.forEach(([head, desc], i) => {
      const y = 1.72 + i * 1.12;
      s.addShape(SH.OVAL, { x: 0.6, y, w: 0.52, h: 0.52, fill: { color: BERRY }, objectName: `s8-num-${i}` });
      s.addText(String(i + 1), {
        x: 0.6, y, w: 0.52, h: 0.52, fontFace: HEAD, fontSize: 18, bold: true, color: WHITE, align: "center", valign: "middle",
        margin: 0, isTextBox: true, objectName: `s8-numtext-${i}`,
      });
      s.addText(head, {
        x: 1.35, y: y - 0.03, w: 6.6, h: 0.34, fontFace: BODY, fontSize: 17, bold: true, color: INK, align: "left", valign: "top",
        margin: 0, isTextBox: true, objectName: `s8-h-${i}`,
      });
      s.addText(desc, {
        x: 1.35, y: y + 0.31, w: 6.6, h: 0.6, fontFace: BODY, fontSize: 14, color: MUTED, align: "left", valign: "top",
        margin: 0, isTextBox: true, objectName: `s8-d-${i}`,
      });
    });
    placeImg(s, pres, recoCards, { x: 8.3, y: 1.75, w: 4.43 });
    placeImg(s, pres, recoRefine, { x: 8.3, y: 5.55, w: 4.43 });
    s.addText("70% совпадения, причина подбора и уточнение текстом", {
      x: 8.3, y: 6.78, w: 4.43, h: 0.32, fontFace: BODY, fontSize: 12.5, italic: true, color: MUTED, align: "left", valign: "top",
      margin: 0, isTextBox: true, objectName: "s8-caption",
    });
    s.addNotes("Пайплайн подбора: текст запроса уходит в TEI и возвращается вектором из 384 чисел; pgvector ищет косинусную близость по товарам, параллельно работают словарные правила по тегам, типам и остаткам. Итоговый ранжинг — блендинг векторных и словарных скоров с бонусами за повод и фильтром по цене. Если TEI недоступен, цепочка деградирует до словарного скоринга — подбор продолжает отвечать.");
  }

  // ================= S9 TEI =================
  {
    const s = slide("LIGHT", secs.vibe);
    s.addText("TEI: эмбеддинги на своём сервере", { placeholder: "title", objectName: "s9-title" });
    iconRow(s, pres, { x: 0.6, y: 1.8, w: 7.3, data: icServer, head: "HuggingFace Text Embeddings Inference (TEI)", desc: "готовый образ от HuggingFace; работает как соседний сервис в docker compose" });
    iconRow(s, pres, { x: 0.6, y: 3.12, w: 7.3, data: icGlobe, head: "Модель MiniLM-L12-v2", desc: "384-мерные векторы, мультиязычная модель с сильным русским" });
    iconRow(s, pres, { x: 0.6, y: 4.44, w: 7.3, data: icDocker, head: "Почему свой сервис, а не внешний API", desc: "эмбеддинги остаются внутри контура: приватность, нулевая стоимость, предсказуемость" });
    iconRow(s, pres, { x: 0.6, y: 5.76, w: 7.3, data: icShield, head: "Деградация без падения", desc: "TEI недоступен → подбор продолжает работать по словарным правилам" });
    s.addText("384", {
      x: 8.35, y: 1.7, w: 4.35, h: 1.2, fontFace: HEAD, fontSize: 72, bold: true, color: BERRY, align: "center", valign: "top",
      margin: 0, isTextBox: true, objectName: "s9-stat",
    });
    s.addText("размерность эмбеддинга запроса и товара", {
      x: 8.35, y: 2.95, w: 4.35, h: 0.4, fontFace: BODY, fontSize: 14, color: MUTED, align: "center", valign: "top",
      margin: 0, isTextBox: true, objectName: "s9-statlabel",
    });
    card(s, pres, {
      x: 8.35, y: 3.65, w: 4.35, h: 2.5, data: icFlask, head: "Почему не BGE-M3",
      body: "первая модель BGE-M3 не влезла в 16 ГБ хоста: 1024 размерности — память кончилась. MiniLM-L12-v2: 384 размерности, ~470 МБ весов, быстрый старт и сильный русский",
    });
    s.addNotes("TEI — это HuggingFace Text Embeddings Inference, готовый образ для инференса эмбеддингов. Мы держим его как sidecar-сервис рядом с gateway: модель paraphrase-multilingual-MiniLM-L12-v2, 384-мерные векторы, около 470 МБ весов. BGE-M3 пробовали первым — 1024 размерности не влезли в 16 ГБ хоста под эмуляцией amd64. Если TEI лежит, gateway молча переходит на словарный скоринг — пользователь ничего не замечает.");
  }

  // ================= S10 Наблюдаемость =================
  section(secs.obs);
  {
    const s = slide("LIGHT", secs.obs);
    s.addText("Наблюдаемость: от браузера до дашбордов", { placeholder: "title", objectName: "s10-title" });
    s.addText([
      { text: "Ошибки браузера → Sentry (SaaS), мимо коллектора", options: { color: INK } },
    ], {
      shape: SH.ROUNDED_RECTANGLE, rectRadius: 0.15, x: 8.0, y: 1.32, w: 4.73, h: 0.46,
      fill: { color: CREAM }, fontFace: BODY, fontSize: 13, align: "center", valign: "middle",
      margin: 0, isTextBox: true, objectName: "s10-sentry",
    });
    const box = (x, y, w, h, name, sub, { fill = WHITE, nameColor = INK, subColor = MUTED, data } = {}) => {
      s.addShape(SH.ROUNDED_RECTANGLE, { x, y, w, h, rectRadius: 0.08, fill: { color: fill }, shadow: shadow(), objectName: `s10-box-${name}` });
      if (data) {
        const dsz = 0.36;
        s.addImage({ data, x: x + 0.18, y: y + (h - dsz) / 2, w: dsz, h: dsz, objectName: `s10-ic-${name}` });
      }
      const tx = data ? x + 0.66 : x + 0.22;
      s.addText([
        { text: name, options: { bold: true, fontSize: 15, color: nameColor, breakLine: true } },
        { text: sub, options: { fontSize: 12, color: subColor } },
      ], {
        x: tx, y, w: x + w - tx - 0.12, h, fontFace: BODY, align: "left", valign: "middle",
        margin: 0, isTextBox: true, objectName: `s10-boxtext-${name}`,
      });
    };
    const line = (x, y, w, h, name, head = false) => s.addShape(SH.LINE, {
      x, y, w, h,
      line: head ? { color: BERRY, width: 1.25, endArrowType: "triangle" } : { color: BERRY, width: 1.25 },
      objectName: `s10-line-${name}`,
    });

    box(0.6, 1.85, 2.95, 0.95, "React SPA", "OpenTelemetry JS: сквозной trace_id", { fill: CREAM, data: icWindow });
    box(0.6, 3.35, 2.95, 0.95, "Gateway (Go)", "трейсы и метрики (otelhttp)", { fill: CREAM, data: icCogs });
    box(4.75, 3.05, 2.6, 1.5, "OTel Collector", "единая точка приёма", { fill: BERRY, nameColor: WHITE, subColor: "E5CBD8" });
    box(4.75, 5.05, 2.6, 0.95, "Grafana Alloy", "логи контейнеров", { fill: CREAM, data: icStream });
    box(8.0, 1.85, 2.5, 0.95, "Tempo", "трейсы", { fill: CREAM, data: icStream });
    box(8.0, 3.45, 2.5, 0.95, "Prometheus", "метрики", { fill: CREAM, data: icTacho });
    box(8.0, 5.05, 2.5, 0.95, "Loki", "логи + trace_id", { fill: CREAM, data: icFile });
    box(11.0, 3.35, 1.73, 0.95, "Grafana", "4 дашборда", { fill: BERRY_DEEP, nameColor: WHITE, subColor: CREAM, data: icChartBar });

    // SPA + Gateway -> collector (orthogonal bus)
    line(3.55, 2.325, 0.6, 0, "spa-stub");
    line(3.55, 3.825, 0.6, 0, "gw-stub");
    line(4.15, 2.325, 0, 1.5, "bus-in");
    line(4.15, 3.8, 0.6, 0, "in-coll", true);
    // collector -> Tempo + Prometheus
    line(7.35, 3.8, 0.25, 0, "coll-stub");
    line(7.6, 2.325, 0, 1.6, "bus-out");
    line(7.6, 2.325, 0.4, 0, "to-tempo", true);
    line(7.6, 3.925, 0.4, 0, "to-prom", true);
    // Alloy -> Loki directly
    line(7.35, 5.525, 0.65, 0, "alloy-loki", true);
    // sinks -> Grafana
    line(10.5, 2.325, 0.25, 0, "t-stub");
    line(10.5, 3.925, 0.25, 0, "p-stub");
    line(10.5, 5.525, 0.25, 0, "l-stub");
    line(10.75, 2.325, 0, 3.2, "bus-graf");
    line(10.75, 3.825, 0.25, 0, "in-graf", true);
    s.addText("Единый trace_id от клика в браузере до SQL-запроса — SPA и gateway работают с одного адреса", {
      x: 0.6, y: 6.55, w: 12.1, h: 0.4, fontFace: BODY, fontSize: 14, italic: true, color: MUTED, align: "left", valign: "top",
      margin: 0, isTextBox: true, objectName: "s10-foot",
    });
    s.addNotes("Схема наблюдаемости по ADR-0004. Фронт — OTel JS SDK с W3C traceparent, бэк — gateway с otelhttp; оба шлют трейсы и метрики в OTel Collector по OTLP/HTTP на :4318 (SPA и gateway в одном origin, поэтому trace_id общий). Логи собирает Grafana Alloy и кладет в Loki с trace_id в каждой строке. Трейсы — Tempo, метрики — Prometheus, все вместе — четыре дашборда Grafana: gateway RED, kafka, postgres, tei. Ошибки браузера уходят в Sentry напрямую, минуя коллектор.");
  }

  // ================= S10b Стресс-тест k6 =================
  {
    const s = slide("LIGHT", secs.obs);
    s.addText("Проверка под нагрузкой: стресс-тест k6", { placeholder: "title", objectName: "s10b-title" });
    s.addText("9 минут под нагрузкой: рост до 24 виртуальных пользователей — каталог, карточки, подбор Вайба и оформление заказов", {
      x: 0.6, y: 1.42, w: 12.1, h: 0.4, fontFace: BODY, fontSize: 15, color: MUTED, align: "left", valign: "top",
      margin: 0, isTextBox: true, objectName: "s10b-lead",
    });
    const kstats = [
      { y: 2.0, n: "29 511", label: "запросов к API за 9 минут", sub: "в среднем 55 запросов в секунду" },
      { y: 3.7, n: "22 мс", label: "p95 отклика", sub: "дольше этого отвечали только 5 % запросов" },
      { y: 5.4, n: "2 249", label: "заказов создано", sub: "Kafka обрабатывает события без отставания" },
    ];
    kstats.forEach((st, i) => {
      s.addText(st.n, {
        x: 0.75, y: st.y, w: 4.3, h: 0.95, fontFace: HEAD, fontSize: 54, bold: true, color: BERRY, align: "left", valign: "top",
        margin: 0, isTextBox: true, objectName: `s10b-n-${i}`,
      });
      s.addText(st.label, {
        x: 0.75, y: st.y + 0.95, w: 4.3, h: 0.32, fontFace: BODY, fontSize: 15, bold: true, color: INK, align: "left", valign: "top",
        margin: 0, isTextBox: true, objectName: `s10b-l-${i}`,
      });
      s.addText(st.sub, {
        x: 0.75, y: st.y + 1.27, w: 4.3, h: 0.4, fontFace: BODY, fontSize: 13, color: MUTED, align: "left", valign: "top",
        margin: 0, isTextBox: true, objectName: `s10b-s-${i}`,
      });
    });
    placeImg(s, pres, obsGateway, { x: 5.5, y: 2.05, w: 7.25, chip: "Grafana · Gateway RED — в момент нагрузки" });
    s.addNotes("Нагрузка генерировалась k6: девять минут, рост до 24 виртуальных пользователей, каждый ходит по каталогу, запрашивает подбор Вайба (это TEI и pgvector), каждый третий оформляет заказ (это Kafka и склад). Дашборд Gateway RED: rate, ошибки и p95 по маршрутам. Нюанс для вопросов: ~0,5 % запросов PUT /v1/cart вернули 500 — все VU делят один сидовый аккаунт, конкурентные записи в одну корзину сталкиваются; у реальных пользователей корзины раздельные. Латентность и очереди от этого не страдали.");
  }

  // ================= S10c..e Дашборды по одному =================
  const dashboards = [
    {
      img: obsKafka, title: "Kafka: события заказов не копятся", chip: "Grafana · Kafka",
      takeaway: "Очередь необработанных событий — 0 на всём прогоне: заказы разбираются сразу, сбоев и падений нет",
      notes: "Дашборд Kafka во время стресс-теста: лаг группы gateway-audit держится на нуле, ретраев релея и фатальных ошибок консюмера нет — один брокер, один участник группы. График «мягких» сбоев пуст просто потому, что сбоев не было.",
    },
    {
      img: obsPostgres, title: "Postgres: запас по соединениям", chip: "Grafana · Postgres",
      takeaway: "Под пиковой нагрузкой — 7 соединений из лимита; объём базы растёт вместе с заказами (2 249 за прогон)",
      notes: "Postgres под нагрузкой: пул соединений вырос с 2 до 7 и держится ровно, лимит далеко. Объём базы растёт плавно — это созданные заказы и их события.",
    },
    {
      img: obsTei, title: "TEI: эмбеддинги справляются", chip: "Grafana · TEI",
      takeaway: "Очередь — 0–1 запрос даже в пике; время ответа p95 — 24,5 мс при 14 запросах в секунду",
      notes: "TEI под нагрузкой: очередь встраивания не накапливается даже на пике подбора, p95 латентности — 24,5 мс при ~14 запросах в секунду. Своий sidecar-сервис вытягивает нагрузку без внешнего API.",
    },
  ];
  for (const d of dashboards) {
    const s = slide("LIGHT", secs.obs);
    s.addText(d.title, { placeholder: "title", objectName: `s10d-title-${d.chip}` });
    placeImg(s, pres, d.img, { x: 0.92, y: 1.62, w: 11.5, chip: d.chip });
    s.addText(d.takeaway, {
      x: 0.92, y: 6.78, w: 11.5, h: 0.4, fontFace: BODY, fontSize: 14, italic: true, color: MUTED, align: "left", valign: "top",
      margin: 0, isTextBox: true, objectName: `s10d-take-${d.chip}`,
    });
    s.addNotes(d.notes);
  }

  // ================= S11 Итоги =================
  section(secs.fin);
  {
    const s = slide("DARK", secs.fin);
    s.addText("Итоги", { placeholder: "title", objectName: "s11-title" });
    const stats = [
      { x: 0.9, data: icRoute, n: "13", head: "маршрутов SPA", sub: "витрина, вайб, кабинет и админка" },
      { x: 5.05, data: icChart, n: "4", head: "дашборда Grafana", sub: "gateway RED, kafka, postgres, tei" },
      { x: 9.2, data: icLink, n: "1", head: "trace_id на запрос", sub: "от браузера до базы без склейки" },
    ];
    stats.forEach((st, i) => {
      iconCircle(s, pres, { x: st.x, y: 2.6, d: 0.8, fill: BERRY_DEEP, data: st.data, objectName: `s11-ic-${i}` });
      s.addText(st.n, {
        x: st.x, y: 3.55, w: 3.3, h: 1.15, fontFace: HEAD, fontSize: 66, bold: true, color: GOLD, align: "left", valign: "top",
        margin: 0, isTextBox: true, objectName: `s11-n-${i}`,
      });
      s.addText(st.head, {
        x: st.x, y: 4.8, w: 3.3, h: 0.38, fontFace: BODY, fontSize: 17, bold: true, color: CREAM, align: "left", valign: "top",
        margin: 0, isTextBox: true, objectName: `s11-h-${i}`,
      });
      s.addText(st.sub, {
        x: st.x, y: 5.2, w: 3.3, h: 0.65, fontFace: BODY, fontSize: 14, color: "D8C3B4", align: "left", valign: "top",
        margin: 0, isTextBox: true, objectName: `s11-s-${i}`,
      });
    });
    s.addText("Ключевые решения (склад без брони, схема наблюдаемости) зафиксированы как ADR в репозитории", {
      x: 0.9, y: 6.4, w: 11.5, h: 0.4, fontFace: BODY, fontSize: 13.5, color: "C9AE9E", align: "left", valign: "top",
      margin: 0, isTextBox: true, objectName: "s11-foot",
    });
    s.addNotes("Что получилось: 13 маршрутов SPA — от витрины до админки, наблюдаемость из коробки — четыре дашборда Grafana, и сквозной trace_id от клика в браузере до SQL-запроса. Все архитектурные решения зафиксированы в docs/adr, схема наблюдаемости — в observability/. Вопросы?");
  }

  await pres.writeFile({ fileName: OUT });
  const { applyTheme } = require("/Users/vlad.valekzhanin/.agents/skills/pptx/scripts/apply_theme.js");
  await applyTheme(OUT, THEME);
  console.log(`OK ${OUT}`);
})().catch((e) => { console.error(e); process.exit(1); });
