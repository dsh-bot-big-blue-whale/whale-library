// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const appSource = fs.readFileSync(path.join(__dirname, "app.js"), "utf8");
const htmlSource = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
const cssSource = fs.readFileSync(path.join(__dirname, "style.css"), "utf8");
const checkSource = fs.readFileSync(__filename, "utf8");
const legacyLicenseMarkers = ["Perry" + "Link", "G" + "PLNC", "No " + "Claude"];
const legacyLicensePattern = new RegExp(legacyLicenseMarkers.join("|"));

function loadI18n() {
  const match = appSource.match(/\/\/ BEGIN I18N\n([\s\S]*?)\/\/ END I18N/);
  assert.ok(match, "app.js must contain a testable I18N section");
  return vm.runInNewContext(match[1] + `\n;({
    LANGUAGES, SUPPORTED_LANGUAGES,
    normalizeLanguage: typeof normalizeLanguage === "function" ? normalizeLanguage : undefined,
    languageDirection: typeof languageDirection === "function" ? languageDirection : undefined,
    translate: typeof translate === "function" ? translate : undefined,
    localizedCategoryLabel: typeof localizedCategoryLabel === "function" ? localizedCategoryLabel : undefined,
    resolveInitialLanguage: typeof resolveInitialLanguage === "function" ? resolveInitialLanguage : undefined
  });`, {});
}

test("all six UN languages have identical translation keys", () => {
  const { LANGUAGES, SUPPORTED_LANGUAGES } = loadI18n();
  assert.deepEqual(Array.from(SUPPORTED_LANGUAGES), ["zh-CN", "en-US", "ar-SA", "fr-FR", "ru-RU", "es-ES"]);
  const expected = Object.keys(LANGUAGES["zh-CN"]).sort();
  assert.ok(expected.length > 0, "Chinese translations must not be empty");
  for (const language of SUPPORTED_LANGUAGES) {
    assert.deepEqual(Object.keys(LANGUAGES[language]).sort(), expected, language + " keys");
    for (const [key, value] of Object.entries(LANGUAGES[language])) {
      assert.equal(typeof value, "string", language + "." + key);
      assert.ok(value.length > 0, language + "." + key + " must not be empty");
    }
  }
});

test("supported browser locales resolve and Arabic uses RTL", () => {
  const { normalizeLanguage, languageDirection } = loadI18n();
  assert.equal(typeof normalizeLanguage, "function");
  assert.equal(typeof languageDirection, "function");
  assert.equal(normalizeLanguage("en-GB"), "en-US");
  assert.equal(normalizeLanguage("ar"), "ar-SA");
  assert.equal(normalizeLanguage("fr-FR"), "fr-FR");
  assert.equal(normalizeLanguage("ja-JP"), "");
  assert.equal(languageDirection("ar-SA"), "rtl");
  for (const language of ["zh-CN", "en-US", "fr-FR", "ru-RU", "es-ES"]) {
    assert.equal(languageDirection(language), "ltr");
  }
});

test("category labels use the current language and retain raw-code fallback", () => {
  const { localizedCategoryLabel } = loadI18n();
  assert.equal(typeof localizedCategoryLabel, "function");
  const labels = { "zh-CN": "文学", "en-US": "Literature", "ar-SA": "الأدب" };
  assert.equal(localizedCategoryLabel(labels, "I 文学", "en-US"), "Literature");
  assert.equal(localizedCategoryLabel({ "en-us": "Literature" }, "I 文学", "en-US"), "Literature");
  assert.equal(localizedCategoryLabel(labels, "I 文学", "fr-FR"), "I 文学");
  assert.equal(localizedCategoryLabel(undefined, "I 文学", "ar-SA"), "I 文学");
  assert.equal(localizedCategoryLabel({ "es-ES": "" }, "I 文学", "es-ES"), "I 文学");
});

test("translation interpolation returns plain localized text", () => {
  const { translate } = loadI18n();
  assert.equal(typeof translate, "function");
  assert.equal(translate("fr-FR", "pageStatus", { page: 2, pages: 9 }), "Page 2 / 9");
  assert.equal(translate("es-ES", "saved", { path: "<libro>.epub" }), "Guardado: <libro>.epub");
});

test("license interface consistently describes MITNC-1.1 and BGV", () => {
  const { LANGUAGES } = loadI18n();
  assert.match(htmlSource, /Copyright © 2026 BGV/);
  for (const language of Object.keys(LANGUAGES)) {
    const summary = LANGUAGES[language].licenseSummary;
    const distribution = LANGUAGES[language].licenseDistribution;
    assert.match(summary, /MITNC-1\.1/);
    assert.match(summary, /LicenseRef-MITNC-1\.1/);
    assert.match(summary, /No Capture/);
    assert.match(distribution, /LicenseRef-MITNC-1\.1/);
    for (const text of [summary, distribution, LANGUAGES[language].licenseWarranty]) {
      assert.doesNotMatch(text, legacyLicensePattern);
      assert.doesNotMatch(text, /2026-12-21/);
    }
  }
});

test("license checks do not embed legacy license markers", () => {
  for (const marker of legacyLicenseMarkers) {
    assert.ok(!checkSource.includes(marker), "check source embeds a legacy license marker");
  }
});

test("static interface elements declare existing translation keys", () => {
  const { LANGUAGES } = loadI18n();
  const keys = Array.from(htmlSource.matchAll(/data-i18n(?:-placeholder|-aria-label)?="([^"]+)"/g), (match) => match[1]);
  assert.ok(keys.length >= 25, "the complete interface must declare translations, not only its title");
  for (const key of keys) assert.ok(LANGUAGES["zh-CN"][key], "missing static key " + key);
  for (const required of ["appTitle", "setupTitle", "searchSubmit", "taxonomy", "quickSearchLabel", "previousPage", "indexedLabel", "aboutLicense", "licenseSummary", "legalSummary"]) {
    assert.ok(keys.includes(required), "missing static binding " + required);
  }
  assert.match(htmlSource, /<select id="languageSelector"/);
  for (const language of ["zh-CN", "en-US", "ar-SA", "fr-FR", "ru-RU", "es-ES"]) {
    assert.match(htmlSource, new RegExp(`<option value="${language}"`));
  }
  assert.match(htmlSource, /<pre id="licenseText"[^>]*dir="ltr"[^>]*lang="en"/);
});

test("stored choice wins, supported browser language is next, Chinese is default", () => {
  const { resolveInitialLanguage } = loadI18n();
  assert.equal(typeof resolveInitialLanguage, "function");
  assert.equal(resolveInitialLanguage("ru-RU", ["en-US"]), "ru-RU");
  assert.equal(resolveInitialLanguage("invalid", ["de-DE", "es-MX"]), "es-ES");
  assert.equal(resolveInitialLanguage(null, ["en-GB"]), "en-US");
  assert.equal(resolveInitialLanguage(null, ["ja-JP"]), "zh-CN");
  assert.equal(resolveInitialLanguage(null, []), "zh-CN");
});

test("language switching redraws loaded data safely without another request", () => {
  assert.doesNotMatch(appSource, /\.innerHTML\b/, "dynamic text must not use innerHTML");
  const start = appSource.indexOf("function applyLanguage(");
  assert.ok(start >= 0, "applyLanguage must exist");
  const end = appSource.indexOf("\n}", start);
  const body = appSource.slice(start, end);
  assert.doesNotMatch(body, /\bfetch\s*\(/);
  assert.match(body, /localStorage\.setItem/);
  assert.match(body, /document\.documentElement\.dir\s*=\s*languageDirection/);
  for (const redraw of ["renderCategories", "renderBooks", "renderPagination", "renderStatus", "renderMessage", "renderSetup"]) {
    assert.ok(body.includes(redraw + "("), "language switch must call " + redraw);
  }
});

test("language selector and RTL layout use local assets only", () => {
  assert.match(cssSource, /#languageSelector/);
  assert.match(cssSource, /\[dir="?rtl"?\]/i);
  assert.doesNotMatch(cssSource, /@import|url\(\s*["']?https?:/i);
  assert.doesNotMatch(htmlSource, /<script[^>]+src="https?:|<link[^>]+href="https?:/i);
});

test("raw category codes drive filtering while labels and taxonomy stay dynamic", () => {
  assert.match(appSource, /button\.dataset\.category = item\.name/);
  assert.match(appSource, /state\.category = item\.name/);
  assert.match(appSource, /category: state\.category/);
  assert.match(appSource, /localizedCategoryLabel\(book\.category_labels, book\.category, state\.language\)/);
  assert.match(appSource, /localizedCategoryLabel\(item\.labels, item\.name, state\.language\)/);
  assert.match(appSource, /state\.taxonomy = typeof data\.taxonomy === "string" \? data\.taxonomy : ""/);
});

test("taxonomy revision refreshes the sidebar and warns without dropping results", () => {
  assert.match(appSource, /taxonomy_revision/);
  assert.match(appSource, /reloadCategories/);
  assert.match(appSource, /taxonomyUpdateFailed/);
  assert.doesNotMatch(appSource, /Promise\.all\(\[loadCategories\(\), search\(""\)\]\)/);
});
