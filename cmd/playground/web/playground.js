import {configRequest, targetSettings} from "./config.js";

const byId = id => document.getElementById(id);
const language = byId("language"), runtime = byId("runtime"), config = byId("config");
const code = byId("code"), highlight = byId("highlight"), status = byId("status");
const labels = {
  go: "Go", python: "Python", cpp: "C++", csharp: "C#", java: "Java", kotlin: "Kotlin",
  typescript: "TypeScript", rust: "Rust", php: "PHP", haskell: "Haskell", ruby: "Ruby", r: "R",
  erlang: "Erlang", elixir: "Elixir", lua: "Lua", c: "C",
  ydb: "YDB SDK", dbapi: "DB-API", sqlalchemy: "SQLAlchemy", adonet: "ADO.NET",
  dapper: "Dapper", jdbc: "JDBC", jooq: "jOOQ", exposed: "Exposed",
  "haskell/odbc": "HDBC-odbc", "ruby/odbc": "ruby-odbc", "r/odbc": "DBI and odbc",
  "erlang/odbc": "erlang_otp_odbc", "elixir/odbc": "erlang_otp_odbc", "lua/odbc": "Lua-ODBC",
  "c/odbc": "unixODBC",
};
const settings = byId("settings"), modes = byId("modes"), message = byId("config-message");
let editor = byId("query");
let profiles, customConfig, activeFile, timer, request;
let draft;

function inputs() {
  return {schema: byId("schema").value, query: byId("query").value, config: config.value};
}

function selectLanguage(selected) {
  const options = profiles.filter(p => p.language === language.value);
  runtime.replaceChildren(...options.map(p =>
    new Option(labels[p.language + "/" + p.runtime] ?? labels[p.runtime] ?? p.runtime, p.runtime)));
  if (!options.length) runtime.add(new Option("From YAML"));
  runtime.disabled = options.length < 2;
  if (selected) runtime.value = selected;
  else if (options.some(p => p.runtime === "ydb")) runtime.value = "ydb";
}

function useProfile() {
  const preset = profiles.find(p => p.language === language.value && p.runtime === runtime.value);
  config.value = preset ? preset.config : customConfig;
  if (editor === config) showEditor();
}

function useCustomConfig() {
  if (customConfig === undefined) language.add(new Option("Custom config", "custom"));
  customConfig = config.value;
  language.value = "custom";
  selectLanguage();
}

language.onchange = () => {
  selectLanguage();
  runtime.onchange();
};
runtime.onchange = async () => {
  if (draft && !await syncConfig({leaving: true})) {
    if (draft) useCustomConfig();
    return;
  }
  useProfile();
  changed(0);
};

const keywords = new Set(`select from where primary key create table as into order group by limit
  values insert upsert update set returning and or not null delete join on declare
  package import const type var func return if else for range struct interface nil
  class public private static void new def async await fn let use true false`.split(/\s+/));

function render(view, text) {
  const lines = text.split("\n").length;
  view.previousElementSibling.textContent = Array.from({length: lines}, (_, i) => i + 1).join("\n");
  view.replaceChildren();
  // Keep large files usable without creating a DOM node for every token.
  if (text.length > 64000) {
    view.textContent = text;
    return;
  }
  const tokens = /\/\/.*|--.*|#.*|"(?:\\.|[^"\\\n])*"|'[^'\n]*'|`[^`]*`|\$\w+|\b\w+/g;
  let offset = 0;
  for (const match of text.matchAll(tokens)) {
    const word = match[0];
    let style;
    if (/^[-/#]/.test(word)) style = "comment";
    else if (/^["'`]/.test(word)) style = "string";
    else if (word.startsWith("$")) style = "param";
    else if (keywords.has(word.toLowerCase())) style = "keyword";
    else if (/^[A-Z]/.test(word) || text[match.index + word.length] === ":") style = "name";
    else continue;
    const span = document.createElement("span");
    span.className = style;
    span.textContent = word;
    view.append(text.slice(offset, match.index), span);
    offset = match.index + word.length;
  }
  view.append(text.slice(offset));
}

function syncScroll() {
  highlight.scrollTo(editor.scrollLeft, editor.scrollTop);
  highlight.previousElementSibling.scrollTop = editor.scrollTop;
}

function cursor() {
  const lines = editor.value.slice(0, editor.selectionStart).split("\n");
  byId("cursor").textContent = "Ln " + lines.length + ", Col " + (lines.at(-1).length + 1);
}

function renderInput() {
  render(highlight, editor.value);
  syncScroll();
  cursor();
}

function syncConfig({leaving = false} = {}) {
  const invalid = settings.querySelector("input:invalid");
  if (invalid) {
    message.textContent = invalid.name + " — " + invalid.validationMessage;
    if (leaving && window.confirm(message.textContent + "\nDiscard unsaved form edits?")) {
      draft = undefined;
      changed(0);
      return true;
    }
    return false;
  }
  return draft.pending ??= saveConfig(draft);
}

async function saveConfig(edit) {
  try {
    const yaml = await configRequest(edit.source, edit.changes);
    if (edit !== draft) return false;
    config.value = customConfig = yaml;
    draft = undefined;
    message.textContent = "";
    return true;
  } catch (error) {
    edit.pending = undefined;
    if (edit === draft) message.textContent = error.message;
    return false;
  }
}

async function showEditor() {
  modes.hidden = editor !== config;
  const visual = !modes.hidden && byId("visual").ariaPressed === "true";
  settings.hidden = !visual;
  byId("input").hidden = visual;
  byId("cursor").hidden = visual;
  byId("format").textContent = visual ? "Generator options" : editor === config ? "YAML" : "YQL";
  message.textContent = "";
  if (!visual) {
    renderInput();
    return;
  }
  settings.replaceChildren();
  const source = config.value;
  const changes = {};
  function change(target, name, value) {
    message.textContent = "";
    (changes[target] ??= {})[name] = value;
    draft = {source, changes};
    useCustomConfig();
    changed(500);
  }
  try {
    const targets = await configRequest(source);
    if (config.value !== source || settings.hidden || draft) return;
    settings.replaceChildren(...targets.map(target =>
      targetSettings(target, labels[target.language] ?? target.language, change)));
  } catch (error) {
    if (config.value !== source || settings.hidden || draft) return;
    byId("yaml").click();
    message.textContent = error.message;
  }
}

for (const mode of modes.querySelectorAll("button")) {
  mode.onclick = async () => {
    if (mode.ariaPressed === "true" || (draft && !await syncConfig({leaving: true}))) return;
    byId("visual").ariaPressed = String(mode.id === "visual");
    byId("yaml").ariaPressed = String(mode.id === "yaml");
    showEditor();
    if (mode.id === "yaml") config.focus();
  };
}

for (const tab of document.querySelectorAll("[data-id]")) {
  const field = byId(tab.dataset.id);
  tab.onclick = async () => {
    if (editor === field || (draft && !await syncConfig({leaving: true}))) return;
    document.querySelector("[data-id][aria-pressed=true]").ariaPressed = "false";
    tab.ariaPressed = "true";
    editor.hidden = true;
    editor = field;
    editor.hidden = false;
    showEditor();
    if (settings.hidden) editor.focus();
  };
  field.onscroll = syncScroll;
  field.onselectionchange = cursor;
  field.oninput = () => {
    if (editor === config) {
      message.textContent = "";
      useCustomConfig();
    }
    renderInput();
    changed(500);
  };
}

function showFile(file, button) {
  for (const tab of byId("files").children) tab.ariaPressed = String(tab === button);
  const nav = button.closest("nav");
  if (button.offsetLeft < nav.scrollLeft || button.offsetLeft + button.offsetWidth > nav.scrollLeft + nav.clientWidth) {
    nav.scrollLeft = button.offsetLeft;
  }
  render(code, file.contents);
  if (activeFile !== file.name) code.scrollTo(0, 0);
  activeFile = file.name;
  const download = byId("download");
  download.download = file.name.split("/").pop();
  download.href = "data:text/plain;charset=utf-8," + encodeURIComponent(file.contents);
  byId("copy").disabled = false;
}

code.onscroll = () => { code.previousElementSibling.scrollTop = code.scrollTop; };

function clearOutput(message) {
  byId("files").replaceChildren();
  byId("output").hidden = true;
  byId("error").hidden = false;
  byId("error").textContent = "";
  byId("copy").disabled = true;
  byId("download").removeAttribute("href");
  status.removeAttribute("data-ready");
  status.textContent = message;
}

function showError(error) {
  clearOutput("Generation failed");
  byId("error").textContent = error.message;
}

async function generate() {
  clearTimeout(timer);
  request?.abort();
  request = new AbortController();
  const {signal} = request;
  clearOutput("Generating…");
  try {
    if (draft && !await syncConfig()) {
      if (!signal.aborted) showError(new Error(message.textContent));
      return;
    }
    const response = await fetch("/generate", {
      method: "POST", signal, headers: {"Content-Type": "application/json"},
      body: JSON.stringify(inputs()),
    });
    if (!response.ok) throw new Error(await response.text());
    const files = await response.json();
    if (signal.aborted) return;
    byId("output").hidden = false;
    byId("error").hidden = true;
    const selected = files.find(f => f.name === activeFile)
      ?? files.find(f => /\/(query\.sql|queries\.)/i.test(f.name)) ?? files[0];
    for (const file of files) {
      const button = document.createElement("button");
      button.textContent = file.name;
      button.onclick = () => showFile(file, button);
      byId("files").append(button);
      if (file === selected) showFile(file, button);
    }
    status.textContent = "✓ Generated " + files.length + (files.length === 1 ? " file" : " files");
    status.dataset.ready = "";
  } catch (error) {
    if (!signal.aborted) showError(error);
  }
}

function changed(delay) {
  clearTimeout(timer);
  request?.abort();
  clearOutput("Inputs changed");
  if (byId("auto").checked) timer = setTimeout(generate, delay);
}

byId("auto").onchange = () => {
  clearTimeout(timer);
  if (byId("auto").checked) generate();
};
byId("generate").onclick = generate;
document.onkeydown = event => {
  if (event.key === "Enter" && (event.ctrlKey || event.metaKey)) generate();
};

async function copy(text) {
  try {
    await navigator.clipboard.writeText(text);
    status.textContent = "✓ Copied";
  } catch {
    window.prompt("Copy this text", text);
  }
}

window.onhashchange = () => location.reload();
byId("copy").onclick = () => copy(code.textContent);
byId("share").onclick = async () => {
  if (!draft || await syncConfig()) copy(location.href.split("#")[0] + "#" + new URLSearchParams(inputs()));
};

try {
  const response = await fetch("/api/profiles");
  if (!response.ok) throw new Error(await response.text());
  profiles = await response.json();
  for (const name of new Set(profiles.map(p => p.language))) {
    language.add(new Option(labels[name] ?? name, name));
  }
  const shared = new URLSearchParams(location.hash.slice(1));
  for (const id of ["schema", "query", "config"]) {
    if (shared.has(id)) byId(id).value = shared.get(id);
  }
  const preset = profiles.find(p => p.config === config.value);
  if (shared.has("config") && !preset) {
    useCustomConfig();
  } else {
    if (preset) language.value = preset.language;
    selectLanguage(preset?.runtime);
    useProfile();
  }
  renderInput();
  generate();
} catch (error) {
  showError(error);
}
