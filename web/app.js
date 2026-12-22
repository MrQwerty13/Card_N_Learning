"use strict";

/* ---------- helpers ---------- */

function h(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (v == null) continue;
    if (k === "class") node.className = v;
    else if (k === "text") node.textContent = v;
    else if (k.startsWith("on") && typeof v === "function") node.addEventListener(k.slice(2), v);
    else node.setAttribute(k, v);
  }
  for (const c of children.flat(Infinity)) {
    if (c == null || c === false) continue;
    node.append(c.nodeType ? c : document.createTextNode(String(c)));
  }
  return node;
}

class ApiError extends Error {
  constructor(status, code, message) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

async function api(path, options = {}) {
  const opts = { method: options.method || "GET" };
  if (options.rawBody !== undefined) {
    opts.headers = { "Content-Type": "application/json" };
    opts.body = options.rawBody;
  } else if (options.body !== undefined) {
    opts.headers = { "Content-Type": "application/json" };
    opts.body = JSON.stringify(options.body);
  }
  const res = await fetch(path, opts);
  if (res.status === 204) return null;
  const data = await res.json().catch(() => null);
  if (res.status === 401) {
    session = { checked: true, loggedIn: false, user: null, canRegister: session.canRegister };
    renderAuth();
    if (location.hash !== "#/login") location.hash = "#/login";
    throw new ApiError(401, "unauthorized", "Требуется вход");
  }
  if (!res.ok) {
    const e = (data && data.error) || {};
    throw new ApiError(res.status, e.code || "internal", e.message || "Ошибка " + res.status);
  }
  return data;
}

let toastTimer;
function toast(msg, isErr = false) {
  const t = document.getElementById("toast");
  t.textContent = msg;
  t.classList.toggle("err", isErr);
  t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { t.hidden = true; }, 3500);
}

function field(label, value = "", type = "text") {
  const input = h("input", { type, value });
  return { node: h("label", { class: "field" }, h("span", { text: label }), input), input };
}

function openModal(title, body, buttons) {
  const overlay = h("div", { class: "modal-overlay" });
  const actions = h("div", { class: "actions" });
  const close = () => overlay.remove();
  for (const b of buttons) {
    const cls = "btn" + (b.primary ? " btn-primary" : b.danger ? " btn-danger" : "");
    actions.append(h("button", {
      class: cls, text: b.label,
      onclick: async (e) => {
        e.target.disabled = true;
        try {
          const keep = await b.onClick();
          if (!keep) close();
          else e.target.disabled = false;
        } catch (err) {
          toast(err.message, true);
          e.target.disabled = false;
        }
      },
    }));
  }
  overlay.append(h("div", { class: "modal" }, h("h3", { text: title }), body, actions));
  overlay.addEventListener("click", (e) => { if (e.target === overlay) close(); });
  document.body.append(overlay);
  const first = body.querySelector("input, textarea, select");
  if (first) first.focus();
  return close;
}

const STATUS_LABEL = { new: "новая", learning: "учится", mastered: "выучена" };
const LANG_LABEL = { en: "Английский", fr: "Французский", de: "Немецкий" };

function fmtDate(iso) {
  if (!iso) return "—";
  const d = new Date(iso);
  return isNaN(d) ? "—" : d.toLocaleDateString("ru-RU");
}

function normalize(s) {
  return s.trim().toLowerCase().replace(/\s+/g, " ");
}

function radio(name, value, label, checked = false) {
  const input = h("input", { type: "radio", name, value });
  input.checked = checked;
  return { input, node: h("label", { class: "check" }, input, label) };
}

/* ---------- auth (login/password) ---------- */

let session = { checked: false, loggedIn: false, user: null, canRegister: false };

async function loadSession() {
  try {
    const d = await api("/api/auth/me");
    session = {
      checked: true,
      loggedIn: !!d.logged_in,
      user: d.user || null,
      canRegister: !!d.can_register,
    };
  } catch {
    session = { checked: true, loggedIn: false, user: null, canRegister: session.canRegister };
  }
  renderAuth();
}

function renderAuth() {
  const box = document.getElementById("authbox");
  if (!box) return;
  box.replaceChildren();
  document.body.classList.toggle("anon", session.checked && !session.loggedIn);
  if (!session.checked) return;
  if (session.loggedIn) {
    const name = (session.user && session.user.login) || "";
    box.append(
      h("span", { class: "who", text: name }),
      h("button", { class: "btn btn-sm", text: "Выйти", onclick: logout }),
    );
  } else {
    box.append(h("a", { class: "btn btn-sm btn-primary", href: "#/login", text: "Войти" }));
  }
}

async function logout() {
  try { await api("/api/auth/logout", { method: "POST" }); } catch { /* already out */ }
  session = { checked: true, loggedIn: false, user: null, canRegister: session.canRegister };
  renderAuth();
  location.hash = "#/login";
}

async function viewLogin(root) {
  if (!session.checked) await loadSession();
  if (session.loggedIn) {
    location.hash = "#/decks";
    return;
  }
  let mode = "login";
  const card = h("div", { class: "panel login-card" });
  root.append(h("div", { class: "login-wrap" }, card));

  const draw = () => {
    card.replaceChildren();
    const errBox = h("div", { class: "error-box", hidden: true });
    const loginF = h("input", {
      type: "text", name: "login", required: true,
      autocomplete: "username", autocapitalize: "none", spellcheck: false,
      placeholder: "логин",
    });
    const passF = h("input", {
      type: "password", name: "password", required: true,
      autocomplete: mode === "register" ? "new-password" : "current-password",
      placeholder: "пароль",
    });
    const form = h("form", { class: "login-form" },
      h("h1", { style: "margin-top:0", text: mode === "login" ? "Вход" : "Регистрация" }),
      errBox,
      h("label", {}, "Логин", loginF),
      h("label", {}, "Пароль", passF),
      h("button", {
        class: "btn btn-primary btn-lg login-btn", type: "submit",
        text: mode === "login" ? "Войти" : "Создать аккаунт",
      }),
    );
    form.onsubmit = async (e) => {
      e.preventDefault();
      errBox.hidden = true;
      try {
        const d = await api(mode === "login" ? "/api/auth/login" : "/api/auth/register", {
          method: "POST",
          body: { login: loginF.value, password: passF.value },
        });
        session = {
          checked: true, loggedIn: true,
          user: d.user || null, canRegister: !!d.can_register,
        };
        renderAuth();
        location.hash = "#/decks";
      } catch (err) {
        errBox.textContent = (err && err.message) || "Не удалось выполнить вход";
        errBox.hidden = false;
        passF.value = "";
        passF.focus();
      }
    };
    card.append(form);
    if (session.canRegister) {
      card.append(h("p", { class: "muted login-toggle" },
        mode === "login" ? "Нет аккаунта? " : "Уже есть аккаунт? ",
        h("a", {
          href: "#",
          text: mode === "login" ? "Создать аккаунт" : "Войти",
          onclick: (e) => {
            e.preventDefault();
            mode = mode === "login" ? "register" : "login";
            draw();
          },
        }),
      ));
    }
    loginF.focus();
  };
  draw();
}

/* ---------- router ---------- */

let activeSession = null;

function parseHash() {
  const raw = location.hash.replace(/^#/, "") || "/decks";
  const [path, query] = raw.split("?");
  return {
    parts: path.split("/").filter(Boolean),
    params: new URLSearchParams(query || ""),
  };
}

async function route() {
  activeSession = null;
  const app = document.getElementById("app");
  app.replaceChildren();
  const { parts, params } = parseHash();
  if (parts[0] === "login") {
    await viewLogin(app);
    return;
  }
  if (!session.checked) await loadSession();
  if (!session.loggedIn) {
    if (location.hash !== "#/login") location.hash = "#/login"; // re-enters route()
    return;
  }
  try {
    if (parts[0] === "decks" && parts[1]) await viewDeck(app, Number(parts[1]));
    else if (parts[0] === "study") await viewStudy(app, params);
    else if (parts[0] === "stats") await viewStats(app);
    else await viewDecks(app);
  } catch (err) {
    app.append(h("div", { class: "error-box", text: err.message || "Ошибка загрузки" }));
  }
}

/* ---------- decks view ---------- */

async function viewDecks(root) {
  const { decks } = await api("/api/decks");
  root.append(h("h1", { text: "Стопки" }),
    h("div", { class: "muted", text: "Личные стопки слов для повторения" }));

  const title = h("input", { type: "text", placeholder: "Название стопки", required: "" });
  const lang = h("select", {},
    h("option", { value: "en", text: LANG_LABEL.en }),
    h("option", { value: "fr", text: LANG_LABEL.fr }),
    h("option", { value: "de", text: LANG_LABEL.de }));
  const createBtn = h("button", {
    class: "btn btn-primary", text: "Создать",
    onclick: async () => {
      const t = title.value.trim();
      if (!t) { toast("Введите название стопки", true); return; }
      try {
        await api("/api/decks", { method: "POST", body: { title: t, language: lang.value } });
        toast("Стопка создана");
        route();
      } catch (e) { toast(e.message, true); }
    },
  });
  root.append(h("div", { class: "panel" },
    h("div", { class: "row" }, title, lang, createBtn)));

  if (!decks.length) {
    root.append(h("div", { class: "empty", text: "Пока нет стопок — создайте первую." }));
    root.append(dataPanel());
    return;
  }
  const grid = h("div", { class: "deck-grid" });
  for (const d of decks) grid.append(deckCard(d));
  root.append(grid);
  root.append(dataPanel());
}

// Export/import of the whole vocabulary as a JSON backup file.
function dataPanel() {
  const fileInput = h("input", { type: "file", accept: ".json,application/json" });
  const modeMerge = radio("importmode", "merge", "Добавить к имеющимся", true);
  const modeReplace = radio("importmode", "replace", "Заменить всё", false);

  const exportBtn = h("button", {
    class: "btn", text: "Скачать экспорт (JSON)",
    onclick: async () => {
      exportBtn.disabled = true;
      try {
        const res = await fetch("/api/export");
        if (!res.ok) {
          const data = await res.json().catch(() => null);
          throw new ApiError(res.status, "internal",
            (data && data.error && data.error.message) || "Ошибка экспорта");
        }
        const blob = await res.blob();
        const cd = res.headers.get("Content-Disposition") || "";
        const match = cd.match(/filename="?([^";]+)"?/);
        const name = match ? match[1] : "cards_n_learning.json";
        const url = URL.createObjectURL(blob);
        const a = h("a", { href: url, download: name });
        document.body.append(a);
        a.click();
        a.remove();
        setTimeout(() => URL.revokeObjectURL(url), 5000);
        toast("Файл экспорта сохранён");
      } catch (e) {
        toast(e.message, true);
      } finally {
        exportBtn.disabled = false;
      }
    },
  });

  const importBtn = h("button", {
    class: "btn btn-primary", text: "Импортировать",
    onclick: async () => {
      const file = fileInput.files && fileInput.files[0];
      if (!file) { toast("Выберите файл экспорта", true); return; }
      const mode = modeReplace.input.checked ? "replace" : "merge";
      if (mode === "replace" &&
        !confirm("Заменить ВСЕ текущие стопки, карточки и историю данными из файла? Исчезнет всё, что есть сейчас.")) {
        return;
      }
      importBtn.disabled = true;
      try {
        const text = await file.text();
        const res = await api(`/api/import?mode=${mode}`, { method: "POST", rawBody: text });
        toast(`Импорт готов: стопок +${res.decks_created} (объединено ${res.decks_merged}), ` +
          `карточек +${res.cards_created} (пропущено дубликатов: ${res.cards_skipped}), ` +
          `ответов: ${res.reviews_imported}`);
        fileInput.value = "";
        route();
      } catch (e) {
        toast(e.message, true);
      } finally {
        importBtn.disabled = false;
      }
    },
  });

  return h("div", { class: "panel", style: "margin-top:24px" },
    h("h2", { style: "margin-top:0", text: "Данные" }),
    h("div", { class: "muted", style: "margin-bottom:10px",
      text: "Экспорт сохраняет стопки, карточки с расписанием Лейтнера и историю ответов. Импорт объединяет с текущими данными или заменяет их целиком." }),
    h("div", { class: "row" }, exportBtn),
    h("div", { class: "row", style: "margin-top:14px" },
      fileInput, modeMerge.node, modeReplace.node, importBtn));
}

function deckCard(d) {
  const stats = h("div", { class: "stats" },
    h("span", { text: LANG_LABEL[d.language] || d.language }),
    h("span", { text: `${d.card_count} карточек` }));
  if (d.due_count > 0) stats.append(h("span", { class: "badge due", text: `${d.due_count} к повторению` }));

  return h("div", { class: "deck-card" },
    h("h3", { text: d.title }),
    stats,
    h("div", { class: "actions" },
      h("a", { class: "btn btn-sm", href: `#/decks/${d.id}`, text: "Открыть" }),
      d.card_count > 0
        ? h("a", { class: "btn btn-sm btn-primary", href: `#/study?deck=${d.id}`, text: "Повторить" })
        : h("button", {
          class: "btn btn-sm btn-primary", text: "Повторить", disabled: "",
          title: "В стопке пока нет карточек",
        }),
      h("button", { class: "btn btn-sm", text: "Переименовать", onclick: () => renameDeck(d) }),
      h("button", {
        class: "btn btn-sm btn-danger", text: "Удалить",
        onclick: async () => {
          if (!confirm(`Удалить стопку «${d.title}» со всеми карточками?`)) return;
          try {
            await api(`/api/decks/${d.id}`, { method: "DELETE" });
            toast("Стопка удалена");
            route();
          } catch (e) { toast(e.message, true); }
        },
      })));
}

function renameDeck(d) {
  const f = field("Название", d.title);
  openModal("Переименовать стопку", f.node, [
    { label: "Отмена", onClick: async () => {} },
    {
      label: "Сохранить", primary: true,
      onClick: async () => {
        const t = f.input.value.trim();
        if (!t) { toast("Введите название", true); return true; }
        await api(`/api/decks/${d.id}`, { method: "PATCH", body: { title: t } });
        toast("Сохранено");
        route();
      },
    },
  ]);
}

/* ---------- deck view ---------- */

async function viewDeck(root, id) {
  const { decks } = await api("/api/decks");
  const deck = decks.find((d) => d.id === id);
  if (!deck) throw new ApiError(404, "not_found", "Стопка не найдена");

  const head = h("div", { class: "row spread" },
    h("div", {},
      h("a", { class: "muted", href: "#/decks", text: "← Стопки" }),
      h("h1", { text: deck.title }),
      h("div", { class: "row" },
        h("span", { class: "badge", text: LANG_LABEL[deck.language] || deck.language }),
        h("span", { class: "muted", text: `${deck.card_count} карточек` }),
        deck.due_count > 0 ? h("span", { class: "badge due", text: `${deck.due_count} к повторению` }) : null)),
    h("div", { class: "row" },
      h("button", { class: "btn", text: "Переименовать", onclick: () => renameDeck(deck) }),
      deck.card_count > 0
        ? h("a", { class: "btn btn-primary", href: `#/study?deck=${deck.id}`, text: "Начать повторение" })
        : h("button", {
          class: "btn btn-primary", text: "Начать повторение", disabled: "",
          title: "В стопке пока нет карточек",
        })));
  root.append(head);

  root.append(addCardPanel(deck));
  root.append(importPanel(deck));
  root.append(cardsPanel(deck, decks));
}

function addCardPanel(deck) {
  const word = h("input", { type: "text", placeholder: "Слово", required: "" });
  const trans = h("input", { type: "text", placeholder: "Перевод" });
  const example = h("input", { type: "text", placeholder: "Пример (необязательно)" });
  const note = h("input", { type: "text", placeholder: "Заметка (необязательно)" });

  const trBtn = h("button", {
    class: "btn", text: "Перевести",
    onclick: async () => {
      const q = word.value.trim();
      if (!q) { toast("Введите слово для перевода", true); return; }
      trBtn.disabled = true;
      try {
        const r = await api(`/api/translate?q=${encodeURIComponent(q)}&from=${deck.language}&to=ru`);
        trans.value = r.text;
        toast(r.cached ? "Перевод из кэша" : `Перевод: ${r.provider}`);
      } catch (e) { toast(e.message, true); }
      finally { trBtn.disabled = false; }
    },
  });

  const form = h("form", {
    class: "row",
    onsubmit: async (e) => {
      e.preventDefault();
      if (!word.value.trim()) { toast("Введите слово", true); return; }
      try {
        await api(`/api/decks/${deck.id}/cards`, {
          method: "POST",
          body: {
            word: word.value, translation: trans.value,
            example: example.value, note: note.value,
          },
        });
        toast("Карточка добавлена");
        route();
      } catch (err) { toast(err.message, true); }
    },
  }, word, trans, trBtn, example, note,
    h("button", { class: "btn btn-primary", type: "submit", text: "Добавить" }));

  return h("div", { class: "panel" }, h("h2", { text: "Добавить карточку", style: "margin-top:0" }), form);
}

function importPanel(deck) {
  const ta = h("textarea", {
    placeholder: "apple - яблоко\nbanana\ncherry;вишня\n\nФорматы: «слово», «слово - перевод», «слово;перевод».\nСтроки без перевода будут переведены автоматически (лимит 200 строк).",
  });
  const rowsBox = h("div", {});
  let rows = [];

  const commitBtn = h("button", { class: "btn btn-primary", text: "Импортировать выбранные (0)", disabled: "" });
  const previewBtn = h("button", {
    class: "btn", text: "Предпросмотр",
    onclick: async () => {
      const text = ta.value;
      if (!text.trim()) { toast("Вставьте строки для импорта", true); return; }
      previewBtn.disabled = true;
      try {
        const res = await api(`/api/decks/${deck.id}/import/preview`, { method: "POST", body: { text } });
        rows = res.rows;
        renderRows();
        if (!rows.length) toast("Нет строк для импорта");
      } catch (e) { toast(e.message, true); }
      finally { previewBtn.disabled = false; }
    },
  });

  function updateCommit() {
    const n = rows.filter((r) => r.selected && !r.error).length;
    commitBtn.disabled = n === 0;
    commitBtn.textContent = `Импортировать выбранные (${n})`;
  }

  function renderRows() {
    rowsBox.replaceChildren(...rows.map((r) => {
      const cb = h("input", { type: "checkbox", disabled: r.error ? "" : null });
      cb.checked = r.selected;
      cb.addEventListener("change", () => { r.selected = cb.checked; updateCommit(); });
      return h("div", { class: "import-row" + (r.error ? " disabled" : "") },
        cb,
        h("span", { class: "word", text: r.word }),
        h("span", { class: "trans", text: r.error || r.translation }),
        r.duplicate ? h("span", { class: "badge", text: "дубликат" }) : null,
        r.error ? h("span", { class: "badge err", text: "ошибка" }) : null);
    }));
    updateCommit();
  }

  commitBtn.addEventListener("click", async () => {
    const chosen = rows
      .filter((r) => r.selected && !r.error)
      .map((r) => ({ word: r.word, translation: r.translation }));
    if (!chosen.length) return;
    commitBtn.disabled = true;
    try {
      const res = await api(`/api/decks/${deck.id}/import/commit`, {
        method: "POST", body: { rows: chosen },
      });
      toast(`Импортировано карточек: ${res.imported}`);
      rows = [];
      rowsBox.replaceChildren();
      updateCommit();
      ta.value = "";
      route();
    } catch (e) {
      toast(e.message, true);
      updateCommit();
    }
  });

  return h("div", { class: "panel" },
    h("h2", { text: "Быстрый импорт", style: "margin-top:0" }),
    ta,
    h("div", { class: "row", style: "margin-top:10px" }, previewBtn, commitBtn),
    h("div", { style: "margin-top:12px" }, rowsBox));
}

function cardsPanel(deck, decks) {
  const tbody = h("tbody");
  const countEl = h("span", { class: "muted" });
  const search = h("input", { type: "search", placeholder: "Поиск по словам…" });
  let timer;

  async function load() {
    const q = search.value.trim();
    try {
      const { cards } = await api(
        `/api/decks/${deck.id}/cards` + (q ? `?q=${encodeURIComponent(q)}` : ""));
      tbody.replaceChildren(...cards.map((c) => cardRow(c, decks, load)));
      countEl.textContent = `${cards.length} из ${deck.card_count}`;
    } catch (e) { toast(e.message, true); }
  }

  search.addEventListener("input", () => {
    clearTimeout(timer);
    timer = setTimeout(load, 300);
  });
  load();

  const th = (t) => h("th", { text: t });
  const table = h("table", { class: "table" },
    h("thead", {}, h("tr", {},
      th("Слово"), th("Перевод"), th("Статус"), th("Коробка"), th("Повторить"), th("Действия"))),
    tbody);

  return h("div", { class: "panel" },
    h("div", { class: "row spread" },
      h("h2", { text: "Карточки", style: "margin:0" }), countEl),
    h("div", { class: "row", style: "margin:10px 0" }, search),
    h("div", { class: "table-wrap" }, table));
}

function cardRow(c, decks, reload) {
  const moveSel = h("select", {},
    h("option", { value: "", text: "Переместить…" }),
    ...decks.filter((d) => d.id !== c.deck_id)
      .map((d) => h("option", { value: String(d.id), text: d.title })));
  if (decks.length < 2) moveSel.hidden = true;
  moveSel.addEventListener("change", async () => {
    if (!moveSel.value) return;
    try {
      await api(`/api/cards/${c.id}`, { method: "PATCH", body: { deck_id: Number(moveSel.value) } });
      toast("Карточка перемещена");
      reload();
    } catch (e) { toast(e.message, true); moveSel.value = ""; }
  });

  return h("tr", {},
    h("td", { text: c.word }),
    h("td", { text: c.translation }),
    h("td", {}, h("span", { class: "badge " + c.status, text: STATUS_LABEL[c.status] || c.status })),
    h("td", { text: String(c.box) }),
    h("td", { text: fmtDate(c.next_review_at) }),
    h("td", {}, h("div", { class: "actions" },
      h("button", { class: "btn btn-sm", text: "Изменить", onclick: () => editCard(c, reload) }),
      h("button", {
        class: "btn btn-sm btn-danger", text: "Удалить",
        onclick: async () => {
          if (!confirm(`Удалить карточку «${c.word}»?`)) return;
          try {
            await api(`/api/cards/${c.id}`, { method: "DELETE" });
            toast("Карточка удалена");
            reload();
          } catch (e) { toast(e.message, true); }
        },
      }),
      moveSel)));
}

function editCard(c, reload) {
  const fw = field("Слово", c.word);
  const ft = field("Перевод", c.translation);
  const fe = field("Пример", c.example || "");
  const fn = field("Заметка", c.note || "");
  const body = h("div", {}, fw.node, ft.node, fe.node, fn.node);
  openModal("Изменить карточку", body, [
    { label: "Отмена", onClick: async () => {} },
    {
      label: "Сохранить", primary: true,
      onClick: async () => {
        await api(`/api/cards/${c.id}`, {
          method: "PATCH",
          body: {
            word: fw.input.value, translation: ft.input.value,
            example: fe.input.value, note: fn.input.value,
          },
        });
        toast("Сохранено");
        reload();
      },
    },
  ]);
}

/* ---------- study view ---------- */

async function viewStudy(root, params) {
  const { decks } = await api("/api/decks");
  let session = null;

  const presetDeck = params.get("deck") ? Number(params.get("deck")) : 0;
  const hasPreset = !!presetDeck && decks.some((d) => d.id === presetDeck);

  const rDue = radio("scope", "due", "К повторению", !hasPreset);
  const rAll = radio("scope", "all", "Все карточки", false);
  const rDeck = radio("scope", "deck", "Одна стопка", hasPreset);
  if (!decks.length) rDeck.node.hidden = true; // без стопок выбор бессмыслен

  const deckSel = h("select", {},
    ...decks.map((d) => h("option", { value: String(d.id), text: d.title })));
  if (hasPreset) deckSel.value = String(presetDeck);
  const deckRow = h("div", { class: "row", style: "margin-top:10px" },
    h("span", { class: "muted", text: "Стопка:" }), deckSel);

  const limitSel = h("select", {},
    h("option", { value: "0", text: "Без лимита" }),
    h("option", { value: "10", text: "10 карточек" }),
    h("option", { value: "20", text: "20 карточек" }));

  const shuffle = h("input", { type: "checkbox" });
  const shuffleHint = h("span", { class: "muted" });

  const mCards = radio("mode", "cards", "Карточки", true);
  const mChoice = radio("mode", "choice", "Выбор ответа", false);
  const mTyping = radio("mode", "typing", "Написание", false);
  const dFwd = radio("direction", "forward", "Слово → перевод", true);
  const dRev = radio("direction", "reverse", "Перевод → слово", false);

  const choiceHint = h("div", { class: "hint-box", hidden: "" });
  const statusMsg = h("div", { class: "error-box", hidden: "" });
  const startBtn = h("button", { class: "btn btn-primary btn-lg", text: "Начать" });

  function scopeOf() {
    return rDeck.input.checked ? "deck" : rAll.input.checked ? "all" : "due";
  }
  function modeOf() {
    return mChoice.input.checked ? "choice" : mTyping.input.checked ? "typing" : "cards";
  }
  // Сколько карточек будет доступно при текущих настройках (по счётчикам стопок).
  function availableCount() {
    const scope = scopeOf();
    if (scope === "deck") {
      const d = decks.find((x) => x.id === Number(deckSel.value));
      return d ? d.card_count : 0;
    }
    return decks.reduce((sum, d) => sum + (scope === "due" ? d.due_count : d.card_count), 0);
  }

  // Логика связанных контролов: выбор стопки, режим, подсказки, доступность старта.
  function updateLogic() {
    const scope = scopeOf();
    const mode = modeOf();
    deckRow.hidden = scope !== "deck";
    shuffle.checked = scope === "deck" || scope === "all";
    shuffleHint.textContent = scope === "due"
      ? "без перемешивания — сначала самые просроченные"
      : "";
    const n = availableCount();
    if (mode === "choice" && n < 4) {
      choiceHint.hidden = false;
      choiceHint.textContent =
        `Режим «Выбор ответа» нужен минимум в 4 карточки, а доступно: ${n}. Выберите другой режим или добавьте карточки.`;
      startBtn.disabled = true;
    } else {
      choiceHint.hidden = true;
      startBtn.disabled = false;
    }
  }

  for (const r of [rDue, rAll, rDeck]) r.input.addEventListener("change", updateLogic);
  deckSel.addEventListener("change", updateLogic);
  for (const m of [mCards, mChoice, mTyping]) m.input.addEventListener("change", updateLogic);

  const setupPanel = h("div", { class: "study-setup" },
    h("h1", { text: "Повторение" }),
    h("div", { class: "muted", style: "margin-bottom:16px", text: "Настройте сессию и повторяйте слова" }),
    h("div", { class: "panel" },
      h("fieldset", {}, h("legend", { text: "Что повторять" }),
        h("div", { class: "radio-row" }, rDue.node, rAll.node, rDeck.node),
        deckRow),
      h("fieldset", {}, h("legend", { text: "Режим" }),
        h("div", { class: "radio-row" }, mCards.node, mChoice.node, mTyping.node),
        choiceHint),
      h("fieldset", {}, h("legend", { text: "Направление" }),
        h("div", { class: "radio-row" }, dFwd.node, dRev.node)),
      h("fieldset", {}, h("legend", { text: "Параметры" }),
        h("div", { class: "row" },
          h("label", { class: "check" }, limitSel, " лимит"),
          h("label", { class: "check" }, shuffle, " перемешать"),
          shuffleHint)),
      h("div", { class: "row" }, startBtn),
      statusMsg));

  const sessionRoot = h("div", {});
  const sessionPanel = h("div", { class: "study-session", hidden: "" }, sessionRoot);

  root.append(setupPanel, sessionPanel);
  updateLogic();

  function currentOpts() {
    return {
      scope: scopeOf(),
      deckID: Number(deckSel.value) || 0,
      mode: modeOf(),
      direction: dRev.input.checked ? "reverse" : "forward",
      limit: Number(limitSel.value) || 0,
      shuffle: shuffle.checked,
    };
  }

  function showStatus(msg) {
    statusMsg.textContent = msg;
    statusMsg.hidden = false;
  }

  async function start() {
    statusMsg.hidden = true;
    const o = currentOpts();
    if (o.scope === "deck" && !o.deckID) { showStatus("Выберите стопку"); return; }
    const qs = new URLSearchParams({
      scope: o.scope, mode: o.mode, direction: o.direction,
      shuffle: String(o.shuffle),
    });
    if (o.scope === "deck") qs.set("deck", String(o.deckID));
    if (o.limit) qs.set("limit", String(o.limit));

    startBtn.disabled = true;
    try {
      const data = await api("/api/study/queue?" + qs);
      if (!data.cards.length) {
        showStatus("Нет карточек для повторения при этих настройках.");
        return;
      }
      session = {
        items: data.cards, i: 0, correct: 0, wrong: 0,
        mode: o.mode, direction: o.direction, revealed: false, t0: 0,
        done: false, onKey: null,
      };
      activeSession = session;
      setupPanel.hidden = true;
      sessionPanel.hidden = false;
      renderCard();
    } catch (e) {
      showStatus(e.message);
    } finally {
      updateLogic();
    }
  }
  startBtn.addEventListener("click", start);

  function backToSetup() {
    activeSession = null;
    session = null;
    sessionPanel.hidden = true;
    setupPanel.hidden = false;
  }

  async function submit(result) {
    const s = session;
    if (!s) return;
    const card = s.items[s.i];
    const ms = Date.now() - s.t0;
    s.onKey = null;
    if (result === "correct") s.correct++;
    else s.wrong++;
    try {
      await api("/api/study/answers", {
        method: "POST",
        body: {
          card_id: card.id, result, mode: s.mode,
          direction: s.direction, response_ms: ms,
        },
      });
    } catch (e) {
      toast("Не удалось сохранить ответ: " + e.message, true);
    }
    s.i++;
    if (s.i >= s.items.length) s.done = true;
    renderCard();
  }

  function renderCard() {
    const s = session;
    if (!s) return;
    sessionRoot.replaceChildren();
    if (s.done) { renderSummary(); return; }

    const card = s.items[s.i];
    s.t0 = Date.now();
    s.revealed = false;
    s.onKey = null;

    const progress = h("div", {},
      h("div", { class: "row spread" },
        h("span", { class: "muted", text: `Карточка ${s.i + 1} из ${s.items.length}` }),
        h("span", { class: "muted", text: `знаю ${s.correct} · не знаю ${s.wrong}` })),
      h("div", { class: "progress" },
        h("div", { style: `width:${Math.round((s.i / s.items.length) * 100)}%` })));
    sessionRoot.append(progress);

    const prompt = s.direction === "forward" ? card.word : card.translation;
    const answer = s.direction === "forward" ? card.translation : card.word;

    if (s.mode === "choice") renderChoice(card, prompt, answer);
    else if (s.mode === "typing") renderTyping(card, prompt, answer);
    else renderCards(card, prompt, answer);
  }

  function renderCards(card, prompt, answer) {
    const s = session;
    const controls = h("div", { class: "study-controls" });
    const body = h("div", { class: "study-card" },
      h("div", { class: "study-prompt", text: prompt }),
      controls);

    const reveal = () => {
      if (!s || s.revealed) return;
      s.revealed = true;
      s.t0 = Date.now();
      body.insertBefore(h("div", { class: "study-answer", text: answer }), controls);
      controls.replaceChildren(
        h("button", {
          class: "btn btn-green btn-lg", text: "Знаю",
          onclick: () => submit("correct"),
        }),
        h("button", {
          class: "btn btn-danger btn-lg", text: "Не знаю",
          onclick: () => submit("incorrect"),
        }));
      controls.firstChild.focus();
    };
    s.onKey = (e) => {
      if (e.code === "Space" && !s.revealed) { e.preventDefault(); reveal(); }
    };
    controls.append(h("button", {
      class: "btn btn-primary btn-lg", text: "Показать перевод", onclick: reveal,
    }));
    body.append(h("div", { class: "study-hint", text: "Пробел — показать перевод" }));
    sessionRoot.append(body);
  }

  function renderChoice(card, prompt, answer) {
    const s = session;
    const grid = h("div", { class: "options" });
    const body = h("div", { class: "study-card" },
      h("div", { class: "study-prompt", text: prompt }),
      grid,
      h("div", { class: "study-hint", text: "Выберите один вариант" }));
    let locked = false;

    const buttons = (card.options || []).map((opt) => h("button", {
      class: "option", text: opt,
      onclick: () => {
        if (locked) return;
        locked = true;
        s.onKey = null;
        const ok = opt === answer;
        for (const b of buttons) b.disabled = true;
        body.querySelector(".study-hint").textContent = ok ? "Верно" : "Неверно";
        body.querySelector(".study-hint").className = "feedback " + (ok ? "ok" : "no");
        if (ok) {
          buttons.find((b) => b.textContent === answer)?.classList.add("correct");
        } else {
          buttons.find((b) => b.textContent === opt)?.classList.add("wrong");
          buttons.find((b) => b.textContent === answer)?.classList.add("correct");
        }
        setTimeout(() => submit(ok ? "correct" : "incorrect"), 750);
      },
    }));
    for (const b of buttons) grid.append(b);
    sessionRoot.append(body);
  }

  function renderTyping(card, prompt, answer) {
    const s = session;
    const feedback = h("div", { class: "feedback" });
    const input = h("input", {
      type: "text", placeholder: "Введите ответ…", autocomplete: "off", spellcheck: "false",
    });
    const submitBtn = h("button", { class: "btn btn-primary", type: "submit", text: "Ответить" });
    const form = h("form", { class: "typing-row" }, input, submitBtn);
    const body = h("div", { class: "study-card" },
      h("div", { class: "study-prompt", text: prompt }),
      form, feedback,
      h("div", { class: "study-hint", text: "Enter — отправить" }));

    let evaluated = false;
    const evaluate = () => {
      if (evaluated) return;
      const val = normalize(input.value);
      if (!val) return;
      evaluated = true;
      s.onKey = null;
      const ok = val === normalize(answer);
      feedback.className = "feedback " + (ok ? "ok" : "no");
      feedback.textContent = ok ? "Верно!" : `Неверно — правильный ответ: ${answer}`;
      input.disabled = true;
      submitBtn.remove();
      const next = h("button", {
        class: "btn btn-primary btn-lg", text: "Далее",
        onclick: () => submit(ok ? "correct" : "incorrect"),
      });
      form.replaceWith(next);
      next.focus();
    };
    form.addEventListener("submit", (e) => { e.preventDefault(); evaluate(); });
    sessionRoot.append(body);
    input.focus();
  }

  function renderSummary() {
    const s = session;
    sessionRoot.replaceChildren(h("div", { class: "study-card" },
      h("div", { class: "study-prompt", style: "font-size:26px", text: "Сессия завершена" }),
      h("div", { class: "summary" },
        h("span", {}, "Знаю: ", h("b", { class: "ok", text: String(s.correct) })),
        h("span", {}, "Не знаю: ", h("b", { class: "no", text: String(s.wrong) }))),
      h("div", { class: "study-controls" },
        h("button", { class: "btn btn-primary btn-lg", text: "Ещё раз", onclick: start }),
        h("button", { class: "btn btn-lg", text: "Настроить", onclick: backToSetup }),
        h("a", { class: "btn btn-lg", href: "#/decks", text: "К стопкам" }))));
  }
}

/* ---------- stats view ---------- */

function barRow(label, value, max) {
  const pct = value > 0 && max > 0 ? Math.max(3, Math.round((value / max) * 100)) : 0;
  return h("div", { class: "bar-row" },
    h("span", { class: "bar-label", text: label }),
    h("div", { class: "bar-track" }, h("div", { class: "bar-fill", style: `width:${pct}%` })),
    h("span", { class: "bar-value", text: String(value) }));
}

async function viewStats(root) {
  const st = await api("/api/stats");
  root.append(
    h("h1", { text: "Статистика" }),
    h("div", { class: "muted", text: "Ваш прогресс в цифрах" }));

  const metric = (value, label, title) => h("div", { class: "metric", title: title || "" },
    h("div", { class: "metric-value", text: String(value) }),
    h("div", { class: "metric-label", text: label }));
  root.append(h("div", { class: "metrics" },
    metric(st.rating, "рейтинг", "5 баллов за выученное слово, 1 — за слово в процессе, новое = 0"),
    metric(st.cards.total, "карточек"),
    metric(st.due, "к повторению"),
    metric(st.cards.mastered, "выучено"),
    metric(st.reviews.accuracy + "%", "точность"),
    metric(st.reviews.streak_days, "серия дней"),
    metric(st.reviews.total, "ответов")));

  if (st.cards.total === 0 && st.reviews.total === 0) {
    root.append(h("div", { class: "empty", text: "Пока нет данных — добавьте карточки и начните повторение." }));
    return;
  }

  // --- statuses ---
  const maxStatus = Math.max(st.cards.total, 1);
  root.append(h("div", { class: "panel" },
    h("h2", { style: "margin-top:0", text: "Статусы" }),
    barRow("Новые", st.cards.new, maxStatus),
    barRow("Учится", st.cards.learning, maxStatus),
    barRow("Выучено", st.cards.mastered, maxStatus)));

  // --- Leitner boxes ---
  const intervals = [1, 2, 4, 8, 16];
  const maxBox = Math.max(...st.boxes, 1);
  root.append(h("div", { class: "panel" },
    h("h2", { style: "margin-top:0", text: "Коробки Лейтнера" }),
    ...st.boxes.map((n, i) =>
      barRow(`Коробка ${i + 1} · ${intervals[i]} дн.`, n, maxBox))));

  // --- daily activity ---
  const daily = st.reviews.daily || [];
  const maxDay = Math.max(...daily.map((d) => d.total), 1);
  const chart = h("div", { class: "chart" },
    ...daily.map((d) => {
      const pct = d.total > 0 ? Math.max(6, Math.round((d.total / maxDay) * 100)) : 0;
      const dd = new Date(d.date + "T12:00:00");
      const pretty = dd.toLocaleDateString("ru-RU");
      return h("div", {
        class: "col" + (d.total ? "" : " zero"),
        style: `height:${pct}%`,
        title: `${pretty}: ${d.total} отв., ${d.correct} верно`,
      });
    }));
  const fmtShort = (s) => {
    const [, m, d] = s.split("-");
    return `${Number(d)}.${Number(m)}`;
  };
  root.append(h("div", { class: "panel" },
    h("h2", { style: "margin-top:0", text: "Активность за 30 дней" }),
    chart,
    h("div", { class: "chart-axis" },
      daily.length ? h("span", { text: fmtShort(daily[0].date) }) : null,
      h("span", { text: `всего ответов: ${st.reviews.total}, верно: ${st.reviews.correct}` }),
      daily.length ? h("span", { text: fmtShort(daily[daily.length - 1].date) }) : null)));
}

/* ---------- global key handling & boot ---------- */

document.addEventListener("keydown", (e) => {
  if (activeSession && activeSession.onKey) activeSession.onKey(e);
});

window.addEventListener("hashchange", route);
route();
