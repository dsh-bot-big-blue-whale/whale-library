// Whale Library - local ebook catalog and document exporter
// Copyright (C) 2026 Whale Library contributors
// SPDX-License-Identifier: LicenseRef-PerryLink-GPLNC-1.0
// See LICENSE and NOTICE for full terms.

const $ = (selector) => document.querySelector(selector);
const desktopApp = window.go?.main?.DesktopApp;
const state = { q: "", category: "", offset: 0, limit: 40, total: 0, version: 0, controller: null };
function number(value) { return new Intl.NumberFormat("zh-CN").format(value || 0); }
function bytes(value) {
  if (!Number.isFinite(value)) return "未知";
  const units = ["B", "KB", "MB", "GB"];
  let n = value, i = 0;
  while (n >= 1024 && i < units.length - 1) { n /= 1024; i++; }
  return n.toFixed(i ? 1 : 0) + " " + units[i];
}
function element(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}
function renderBooks(items) {
  const fragment = document.createDocumentFragment();
  for (const book of items) {
    const article = element("article", "book");
    const mark = element("div", "book-mark", "藏");
    const main = element("div", "book-main");
    main.append(element("h3", "", book.title));
    const details = [book.author || "未著录作者", book.language].filter(Boolean).join(" · ");
    main.append(element("p", "author", details));
    main.append(element("p", "path", book.path));
    const classification = element("div", "book-field");
    classification.append(element("small", "", "中图分类"), element("span", "", book.category || "未分类"));
    const format = element("div", "book-field");
    format.append(element("small", "", "格式 / 大小"), element("span", "", String(book.format || "").toUpperCase() + " · " + bytes(book.size)));
    const code = element("div", "book-field");
    code.append(element("small", "", "分类号"), element("span", "code", book.code || "—"));
    const download = element("a", "download", "下载");
    download.href = "/api/file?id=" + encodeURIComponent(book.id);
    download.setAttribute("download", "");
    if (desktopApp?.SaveBook) {
      download.href = "#";
      download.removeAttribute("download");
      download.addEventListener("click", async (event) => {
        event.preventDefault();
        if (download.dataset.busy === "1") return;
        download.dataset.busy = "1";
        download.textContent = "保存中…";
        try {
          const result = await desktopApp.SaveBook(book.id);
          if (result.status === "saved") $("#message").textContent = "已保存：" + result.path;
          if (result.status === "error") $("#message").textContent = result.message;
        } catch (_) {
          $("#message").textContent = "保存失败，请稍后重试。";
        } finally {
          download.dataset.busy = "0";
          download.textContent = "下载";
        }
      });
    }
    const fields = element("div", "book-fields");
    fields.append(classification, format, code);
    article.append(mark, main, fields, download);
    fragment.append(article);
  }
  if (!items.length) fragment.append(element("div", "empty", "没有找到匹配的馆藏。可清空检索词、切换分类，或换用作者与分类号。"));
  $("#bookList").replaceChildren(fragment);
  $("#bookList").setAttribute("aria-busy", "false");
}
function renderPagination() {
  const page = Math.floor(state.offset / state.limit) + 1;
  const pages = Math.max(1, Math.ceil(state.total / state.limit));
  $("#pageNumber").textContent = "第 " + number(page) + " / " + number(pages) + " 页";
  $("#previous").disabled = state.offset === 0;
  $("#next").disabled = state.offset + state.limit >= state.total;
}
async function loadCategories() {
  try {
    const response = await fetch("/api/categories");
    if (!response.ok) throw new Error("categories unavailable");
    const data = await response.json();
    const nav = $("#categoryList");
    nav.replaceChildren();
    for (const item of [{ name: "", count: null }, ...data.items]) {
      const button = element("button", item.name === state.category ? "active" : "", item.name || "全部馆藏");
      button.dataset.category = item.name;
      if (item.count !== null) button.append(element("small", "", number(item.count)));
      button.addEventListener("click", () => {
        state.category = item.name;
        nav.querySelectorAll("button").forEach((node) => node.classList.toggle("active", node === button));
        search(state.q, 0);
      });
      nav.append(button);
    }
  } catch (_) {
    $("#message").textContent = "分类目录暂未加载，仍可检索全部馆藏";
  }
}
async function search(query, offset = 0) {
  const version = ++state.version;
  if (state.controller) state.controller.abort();
  state.controller = new AbortController();
  state.q = query.trim();
  state.offset = offset;
  $("#message").textContent = "正在检索…";
  $("#catalogTitle").textContent = state.category || "全部馆藏";
  $("#bookList").setAttribute("aria-busy", "true");
  try {
    const params = new URLSearchParams({ q: state.q, category: state.category, limit: state.limit, offset: state.offset });
    const response = await fetch("/api/search?" + params, { signal: state.controller.signal });
    const data = await response.json();
    if (!response.ok) throw new Error(data.error || "检索失败");
    if (version !== state.version) return;
    state.total = data.total;
    $("#indexed").textContent = number(data.indexed);
    $("#total").textContent = number(data.total);
    $("#shown").textContent = number(data.items.length);
    $("#indexTime").textContent = data.updated ? "索引更新 " + new Date(data.updated).toLocaleString("zh-CN") : "索引已就绪";
    $("#message").textContent = "匹配 " + number(data.total) + " 项 · 第 " + (Math.floor(state.offset / state.limit) + 1) + " 页";
    renderBooks(data.items);
    renderPagination();
    document.querySelector(".content").scrollTo({ top: 0, behavior: "instant" });
  } catch (error) {
    if (version !== state.version || error.name === "AbortError") return;
    $("#message").textContent = error.message;
    $("#bookList").setAttribute("aria-busy", "false");
  }
}
$("#searchForm").addEventListener("submit", (event) => { event.preventDefault(); search($("#query").value, 0); });
document.querySelectorAll("[data-query]").forEach((button) => button.addEventListener("click", () => {
  state.category = "";
  $("#query").value = button.dataset.query;
  $("#categoryList").querySelectorAll("button").forEach((node) => node.classList.toggle("active", node.dataset.category === ""));
  search(button.dataset.query, 0);
}));
$("#previous").addEventListener("click", () => search(state.q, Math.max(0, state.offset - state.limit)));
$("#next").addEventListener("click", () => search(state.q, state.offset + state.limit));
document.addEventListener("keydown", (event) => { if ((event.ctrlKey || event.metaKey) && event.key === "/") { event.preventDefault(); $("#query").focus(); } });
let legalTextPromise;
function loadLegalText() {
  if (!legalTextPromise) {
    legalTextPromise = Promise.all(["/license.txt", "/notice.txt"].map(async (path) => {
      const response = await fetch(path);
      if (!response.ok) throw new Error("license unavailable");
      return response.text();
    })).then(([license, notice]) => license + "\n\n===== NOTICE =====\n\n" + notice);
  }
  return legalTextPromise;
}
$("#aboutApp").addEventListener("click", async () => {
  $("#aboutDialog").showModal();
  try { $("#licenseText").textContent = await loadLegalText(); }
  catch (_) { $("#licenseText").textContent = "许可证文件读取失败。完整 LICENSE 和 NOTICE 也随二进制包及源码包提供。"; }
});
$("#closeAbout").addEventListener("click", () => $("#aboutDialog").close());
$("#aboutDialog").addEventListener("click", (event) => { if (event.target === $("#aboutDialog")) $("#aboutDialog").close(); });
async function loadLibrary() {
  await Promise.all([loadCategories(), search("")]);
}
function showSetup(message = "") {
  $("#librarySetup").hidden = false;
  $("#setupMessage").textContent = message;
}
if (desktopApp?.Quit) {
  $("#exitApp").hidden = false;
  $("#exitApp").addEventListener("click", () => desktopApp.Quit());
  $("#changeLibrary").hidden = false;
  $("#changeLibrary").addEventListener("click", () => showSetup());
}
if (desktopApp?.LibraryStatus && desktopApp?.ChooseLibrary) {
  $("#chooseLibrary").addEventListener("click", async () => {
    const button = $("#chooseLibrary");
    button.disabled = true;
    button.textContent = "正在建立索引…";
    try {
      const status = await desktopApp.ChooseLibrary();
      if (status.ready) {
        $("#librarySetup").hidden = true;
        await loadLibrary();
      } else {
        showSetup(status.message || "已取消选择。");
      }
    } catch (_) {
      showSetup("建立索引失败，请检查目录和配置。");
    } finally {
      button.disabled = false;
      button.textContent = "选择目录并建立索引";
    }
  });
  desktopApp.LibraryStatus().then((status) => {
    if (status.ready) { loadLibrary(); return; }
    showSetup(status.message || "首次运行需要先选择馆藏目录。");
  }).catch(() => showSetup("无法读取用户配置，请重新选择馆藏目录。"));
} else {
  loadLibrary();
}
