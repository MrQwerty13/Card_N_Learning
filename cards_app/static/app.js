"use strict";

const app = document.getElementById("app");
const state = { me: null };

// ---------- utils ----------
async function api(method, url, body) {
  const res = await fetch(url, {
    method,
    headers: body ? { "Content-Type": "application/json" } : {},
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!res.ok) {
    const e = await res.json().catch(() => ({}));
    throw Object.assign(new Error(e.error || "Ошибка"), { status: res.status, code: e.code });
  }
  return res.status === 204 ? null : res.json();
}

// Безопасная сборка DOM: строки становятся текстом, а не HTML (защита от XSS).
function h(tag, props = {}, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className = v;
    else el.setAttribute(k, v);
  }
  el.append(...kids.flat().filter((x) => x != null && x !== false));
  return el;
}

// Экран может держать таймеры (Спринт): при любой смене экрана гасим их,
// иначе timeout/RAF «убегут» и перерисуют экран, с которого ушли.
let screenCleanup = null;
const mount = (node) => {
  if (screenCleanup) { screenCleanup(); screenCleanup = null; }
  app.replaceChildren(node);
};
const shuffle = (a) => a.map((x) => [Math.random(), x]).sort((p, q) => p[0] - q[0]).map((p) => p[1]);
const fmt = (ms) => (ms / 1000).toFixed(1) + " с";
const words = (text) => text.trim().split(/\s+/).length;

let toastTimer;
function toast(msg) {
  const t = document.getElementById("toast");
  t.textContent = msg;
  t.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.remove("show"), 2800);
}

function deviceId() {
  let id = localStorage.getItem("qz_device_id");
  if (!id) {
    const a = new Uint8Array(16);
    crypto.getRandomValues(a);
    id = [...a].map((b) => b.toString(16).padStart(2, "0")).join("");
    localStorage.setItem("qz_device_id", id);
  }
  return id;
}

function applyTheme() {
  document.documentElement.dataset.theme = localStorage.getItem("qz_theme") || "light";
}
function toggleTheme() {
  localStorage.setItem("qz_theme", document.documentElement.dataset.theme === "dark" ? "light" : "dark");
  applyTheme();
}

const isPro = () => state.me && state.me.status !== "basic";

// ---------- screens ----------
function header(title) {
  return h("div", { class: "row between", style: "margin-bottom:14px" },
    h("div", { class: "row" },
      h("h1", { style: "margin:0;cursor:pointer", onclick: home }, title),
      h("span", { class: "badge " + state.me.status }, { basic: "Free", trial: "PRO · триал", pro: "PRO" }[state.me.status])),
    h("div", { class: "row" },
      h("button", { class: "ghost", onclick: leaderboard }, "🏆"),
      h("button", { class: "ghost", onclick: subscriptionPage }, "⭐"),
      h("button", { class: "ghost", onclick: () => { toggleTheme(); } }, "🌓"),
      h("button", { class: "ghost", onclick: logout }, "Выйти")));
}

function loginScreen() {
  // Временный вход по логину+паролю (до OAuth — tasks/05).
  const login = h("input", { placeholder: "Логин", maxlength: 80, autocomplete: "username" });
  const pass = h("input", { type: "password", placeholder: "Пароль", autocomplete: "current-password" });
  const goPwd = async () => {
    try {
      await api("POST", "/api/auth/login", { login: login.value, password: pass.value });
      await start();
    } catch (e) { toast(e.message); }
  };
  pass.addEventListener("keydown", (e) => e.key === "Enter" && goPwd());

  const name = h("input", { placeholder: "Твоё имя", maxlength: 40 });
  const go = async () => {
    try {
      await api("POST", "/api/auth/dev", { name: name.value, deviceId: deviceId() });
      await start();
    } catch (e) { toast(e.message); }
  };
  name.addEventListener("keydown", (e) => e.key === "Enter" && go());

  mount(h("div", { class: "panel" },
    h("h1", {}, "🃏 Карточки"),
    h("p", { class: "muted" }, "Вход по паролю — временный, до Яндекс / VK ID (tasks/05)."),
    login, h("div", { style: "height:8px" }), pass, h("div", { style: "height:10px" }),
    h("button", { onclick: goPwd }, "Войти"),
    h("p", { class: "muted", style: "margin-top:18px" }, "Dev-вход без пароля:"),
    name, h("div", { style: "height:8px" }), h("button", { class: "ghost", onclick: go }, "Dev-войти")));
}

// Языки озвучки для формы папки; "" = «Без озвучки» (диктант в такую папку не пускаем).
const VOICE_LANGS = [
  ["", "Без озвучки"], ["ru-RU", "Русский"], ["en-US", "Английский (US)"],
  ["en-GB", "Английский (UK)"], ["de-DE", "Немецкий"], ["fr-FR", "Французский"],
  ["es-ES", "Испанский"], ["it-IT", "Итальянский"], ["uk-UA", "Украинский"],
  ["pt-BR", "Португальский"], ["zh-CN", "Китайский"], ["ja-JP", "Японский"],
];
const langSelect = (val) => h("select", {},
  VOICE_LANGS.map(([v, l]) => h("option", { value: v, ...(v === val ? { selected: "" } : {}) }, l)));

async function home() {
  const folders = await api("GET", "/api/folders");
  const name = h("input", { placeholder: "Новая папка", maxlength: 80 });
  const langF = langSelect(""), langB = langSelect("");
  const add = async () => {
    if (!name.value.trim()) return;
    try { await api("POST", "/api/folders",
      { name: name.value, langFront: langF.value, langBack: langB.value }); home(); }
    catch (e) { toast(e.message); }
  };
  name.addEventListener("keydown", (e) => e.key === "Enter" && add());
  mount(h("div", {},
    header("🃏 Карточки"),
    h("div", { class: "panel" },
      h("h3", {}, "Папки"),
      folders.length === 0 && h("p", { class: "muted" }, "Пока пусто — создай первую папку."),
      folders.map((f) => h("div", { class: "list-item click",
        onclick: () => openFolder({ id: f.id, title: f.name, langFront: f.langFront, langBack: f.langBack }) },
        h("span", {}, f.name), h("span", { class: "muted" }, f.count + " карт."))),
      h("div", { class: "row", style: "margin-top:12px" }, h("div", { style: "flex:1" }, name), h("button", { onclick: add }, "Создать")),
      h("div", { class: "row", style: "margin-top:8px" },
        h("div", { style: "flex:1" }, h("div", { class: "muted" }, "Язык вопроса"), langF),
        h("div", { style: "flex:1" }, h("div", { class: "muted" }, "Язык ответа"), langB)))));
}

// folder: { id, title, langFront, langBack } — языки нужны Диктанту на клиенте,
// поэтому тащим их из списка папок и раздаём всем режимам.
async function openFolder(folder) {
  const { id, title } = folder;
  const cards = await api("GET", `/api/folders/${id}/cards`);
  const front = h("input", { placeholder: "Слово" });
  const back = h("input", { placeholder: "Перевод" });
  const add = async () => {
    try { await api("POST", `/api/folders/${id}/cards`, { front: front.value, back: back.value }); openFolder(folder); }
    catch (e) { toast(e.message); }
  };
  const pro = (label, fn) => h("button", {
    onclick: () => (isPro() ? fn() : needPro(label)),
  }, `${label} ${isPro() ? "" : "🔒"}`);
  const importBox = h("textarea", { rows: 4, placeholder: "слово;перевод — по одному на строку (PRO)" });

  mount(h("div", {},
    header(title),
    h("div", { class: "panel" },
      h("button", { class: "ghost", onclick: home }, "← Назад"),
      h("div", { class: "modes" },
        h("button", { onclick: () => study(folder, cards) }, "📖 Изучение"),
        h("button", { onclick: () => runTest(folder, cards) }, "✅ Тест")),
      h("div", { class: "modes pro" },
        pro("⚡ Спринт", () => runSprint(folder, cards)),
        pro("🎧 Диктант", () => toast("«Диктант» — заготовка, см. tasks/")),
        pro("🧩 Собери фразу", () => toast("«Собери фразу» — заготовка, см. tasks/")))),
    h("div", { class: "panel" },
      h("h3", {}, `Карточки (${cards.length})`),
      cards.map((c) => h("div", { class: "list-item" },
        h("span", {}, (c.learned ? "✅ " : "") + c.front + " — " + c.back),
        h("button", { class: "danger", onclick: async () => { await api("DELETE", `/api/cards/${c.id}`); openFolder(folder); } }, "✕"))),
      h("div", { class: "row", style: "margin-top:12px" },
        h("div", { style: "flex:1" }, front), h("div", { style: "flex:1" }, back), h("button", { onclick: add }, "Добавить"))),
    h("div", { class: "panel" },
      h("h3", {}, "Массовый импорт ⭐"), importBox, h("div", { style: "height:8px" }),
      h("button", { class: "ghost", onclick: async () => {
        try { const r = await api("POST", `/api/folders/${id}/import`, { text: importBox.value }); toast(`Добавлено: ${r.imported}`); openFolder(folder); }
        catch (e) { e.code === "pro_required" ? needPro("Массовый импорт") : toast(e.message); }
      } }, "Импортировать")),
    h("button", { class: "danger", onclick: async () => {
      if (confirm("Удалить папку со всеми карточками?")) { await api("DELETE", `/api/folders/${id}`); home(); }
    } }, "Удалить папку")));
}

function needPro(feature) {
  toast(`«${feature}» доступно в PRO`);
  subscriptionPage();
}

// ---------- study (Free) ----------
function study(folder, cards) {
  if (!cards.length) return toast("В папке нет карточек");
  let i = 0, shown = false;
  const draw = () => {
    const c = cards[i];
    mount(h("div", {},
      header(folder.title),
      h("div", { class: "panel" },
        h("div", { class: "muted" }, `${i + 1} / ${cards.length}`),
        h("div", { class: "flip", onclick: () => { shown = !shown; draw(); } }, shown ? c.back : c.front),
        h("div", { class: "row between" },
          h("button", { class: "ghost", onclick: () => openFolder(folder) }, "← Выйти"),
          h("div", { class: "row" },
            h("button", { class: "ghost", onclick: () => { i = (i - 1 + cards.length) % cards.length; shown = false; draw(); } }, "←"),
            h("button", { onclick: () => { i = (i + 1) % cards.length; shown = false; draw(); } }, "→"))))));
  };
  draw();
}

// ---------- test (Free) ----------
// pool — все карточки папки (для вариантов ответа), questions — что спрашиваем.
function runTest(folder, pool, questions = pool) {
  if (pool.length < 4) return toast("Для теста нужно минимум 4 карточки");
  const order = shuffle([...questions]);
  const t = { i: 0, ok: 0, times: [], wrong: [], t0: 0 };

  const next = () => {
    if (t.i >= order.length) return summary("test", folder, pool, t, order.length);
    const card = order[t.i];
    const opts = shuffle([card, ...shuffle(pool.filter((c) => c.id !== card.id)).slice(0, 3)]);
    let answered = false;
    t.t0 = Date.now();
    mount(h("div", { class: "panel" },
      h("div", { class: "muted" }, `${t.i + 1} / ${order.length}`),
      h("div", { class: "progress" }, h("div", { style: `width:${(t.i / order.length) * 100}%` })),
      h("div", { class: "q" }, card.front),
      h("div", { class: "opts" }, opts.map((o) => h("button", {
        class: "opt",
        onclick: (e) => {
          if (answered) return;
          answered = true;
          t.times.push(Date.now() - t.t0);
          const good = o.id === card.id;
          if (good) t.ok++; else t.wrong.push(card);
          api("POST", `/api/cards/${card.id}/learned`, { learned: good }).catch(() => {});
          e.currentTarget.classList.add(good ? "good" : "bad");
          if (!good) [...e.currentTarget.parentNode.children].find((b) => b.textContent === card.back)?.classList.add("good");
          setTimeout(() => { t.i++; next(); }, 700);
        },
      }, o.back)))));
  };
  next();
}

// ---------- sprint (PRO) ----------
// Скоростной тест: слово + 4 варианта перевода, 5 сек на вопрос.
const SPRINT_MS = 5000;
const SPRINT_PAUSE = 400; // подсветка перед автопереходом

function runSprint(folder, cards) {
  const pool = cards.filter((c) => words(c.front) <= 3 && words(c.back) <= 3);
  if (pool.length < 4) {
    return toast("Для Спринта нужно минимум 4 коротких слова (до 3 слов в карточке)");
  }
  const order = shuffle([...pool]);
  const t = { i: 0, ok: 0, times: [], wrong: [], t0: 0 };

  const next = () => {
    if (t.i >= order.length) return summary("sprint", folder, pool, t, order.length);
    const card = order[t.i];
    const opts = shuffle([card, ...shuffle(pool.filter((c) => c.id !== card.id)).slice(0, 3)]);
    const goodIdx = opts.findIndex((o) => o.id === card.id);
    let answered = false, raf = 0, expiry = 0, advance = 0;
    t.t0 = Date.now();

    // Одна точка остановки: таймер вопроса, пауза 400 мс и полоса — всё здесь.
    // Замыкание на let-переменные: вызов повторно безопасен (идемпотентен).
    const stop = () => {
      cancelAnimationFrame(raf);
      clearTimeout(expiry);
      clearTimeout(advance);
    };

    const barBox = h("div", { class: "timer" }, h("div", { style: "width:100%" }));
    const bar = barBox.firstChild;
    const tick = () => {
      const left = Math.max(0, SPRINT_MS - (Date.now() - t.t0));
      bar.style.width = (left / SPRINT_MS) * 100 + "%";
      barBox.classList.toggle("low", left <= 1000);
      if (left > 0) raf = requestAnimationFrame(tick);
    };

    const afterAnswer = (good) => {
      if (good) t.ok++; else t.wrong.push(card);
      api("POST", `/api/cards/${card.id}/learned`, { learned: good }).catch(() => {});
      advance = setTimeout(() => { t.i++; next(); }, SPRINT_PAUSE);
    };

    const btns = opts.map((o, idx) => h("button", {
      class: "opt",
      onclick: () => {
        if (answered) return;
        answered = true;
        stop(); // таймер и полоса замирают на месте
        t.times.push(Date.now() - t.t0);
        const good = idx === goodIdx;
        btns[idx].classList.add(good ? "good" : "bad");
        if (!good) btns[goodIdx].classList.add("good");
        afterAnswer(good);
      },
    }, o.back));

    const onTimeout = () => {
      if (answered) return;
      answered = true;
      stop();
      t.times.push(SPRINT_MS);
      btns[goodIdx].classList.add("good");
      afterAnswer(false);
    };

    mount(h("div", { class: "panel" },
      h("div", { class: "muted" }, `${t.i + 1} / ${order.length}`),
      barBox,
      h("div", { class: "q" }, card.front),
      h("div", { class: "opts" }, btns)));
    // После mount: прежний cleanup уже снят, вешаем свой на время вопроса
    // (переживает и паузу 400 мс — выход из режима посреди неё тоже гасит переход).
    screenCleanup = stop;
    raf = requestAnimationFrame(tick);
    expiry = setTimeout(onTimeout, SPRINT_MS);
  };
  next();
}

// ---------- общий финальный экран (основа Блока 2 ТЗ) ----------
// Все режимы вызывают summary(): одинаковые метрики и отправка рекорда.
async function summary(mode, folder, pool, t, total) {
  const sum = t.times.reduce((a, b) => a + b, 0);
  let ranked = false;
  try {
    ranked = (await api("POST", "/api/results", { folderId: folder.id, mode, totalMs: sum, ok: t.ok, questions: total })).ranked;
  } catch (e) { toast(e.message); }

  mount(h("div", { class: "panel" },
    h("h2", {}, "Готово!"),
    h("div", { class: "stat" }, `Правильно: ${t.ok} из ${total}`),
    h("div", { class: "stat" }, `Общее время: ${fmt(sum)}`),
    h("div", { class: "stat" }, `Среднее на ответ: ${fmt(sum / total)}`),
    h("p", { class: "muted" }, ranked ? "Результат попал в рейтинг 🏆" : "В рейтинг попадает точность от 80%"),
    h("div", { class: "row" },
      t.wrong.length > 0 && h("button", { onclick: () => mode === "sprint"
        ? runSprint(folder, t.wrong)
        : runTest(folder, pool, t.wrong) }, `Повторить ошибки (${t.wrong.length})`),
      h("button", { class: "ghost", onclick: () => openFolder(folder) }, "К папке"))));
}

// ---------- leaderboard ----------
async function leaderboard(mode = "test", sort = "total") {
  if (typeof mode !== "string") mode = "test"; // вызов из onclick передаёт Event
  const rows = await api("GET", `/api/leaderboard?mode=${mode}&sort=${sort}`);
  const tabs = [["test", "✅ Тест"], ["sprint", "⚡ Спринт"], ["dict", "🎧 Диктант"], ["asm", "🧩 Фразы"]];
  mount(h("div", {},
    header("🏆 Рейтинг"),
    h("div", { class: "panel" },
      h("div", { class: "tabs" }, tabs.map(([m, label]) => h("button", { class: m === mode ? "on" : "", onclick: () => leaderboard(m, sort) }, label))),
      h("div", { class: "tabs" },
        h("button", { class: sort === "total" ? "on" : "", onclick: () => leaderboard(mode, "total") }, "Общее время"),
        h("button", { class: sort === "avg" ? "on" : "", onclick: () => leaderboard(mode, "avg") }, "Среднее на ответ")),
      rows.length === 0 ? h("p", { class: "muted" }, "Пока нет результатов.") :
        h("table", {},
          h("tr", {}, ["#", "Имя", "Всего", "Среднее", "Верно"].map((x) => h("th", {}, x))),
          rows.map((r, i) => h("tr", {}, h("td", {}, i + 1), h("td", {}, r.name), h("td", {}, fmt(r.totalMs)), h("td", {}, fmt(r.avgMs)), h("td", {}, `${r.ok}/${r.questions}`)))),
      h("button", { class: "ghost", style: "margin-top:12px", onclick: home }, "← Назад"))));
}

// ---------- подписка (заглушка, см. tasks/07) ----------
function subscriptionPage() {
  const left = Math.max(0, state.me.paidUntil - Date.now());
  const text = state.me.status === "basic" ? "Базовый режим"
    : `${state.me.status === "trial" ? "Пробный период" : "PRO"}: осталось ${Math.floor(left / 86400000)} дн. ${Math.floor((left % 86400000) / 3600000)} ч.`;
  mount(h("div", {},
    header("⭐ PRO"),
    h("div", { class: "panel" },
      h("p", {}, text),
      h("p", { class: "muted" }, "Здесь будет экран «Pay What You Want»: tasks/07-pay-page.md и tasks/08-payments.md."),
      h("button", { class: "ghost", onclick: home }, "← Назад"))));
}

// ---------- start ----------
async function logout() { await api("POST", "/api/auth/logout"); state.me = null; loginScreen(); }

async function start() {
  applyTheme();
  try { state.me = await api("GET", "/api/me"); } catch { return loginScreen(); }
  home();
}
start();
