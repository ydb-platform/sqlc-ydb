export async function configRequest(config, changes) {
  const response = await fetch("/api/config", {
    method: "POST", headers: {"Content-Type": "application/json"},
    body: JSON.stringify({config, changes}),
  });
  if (!response.ok) throw new Error(await response.text());
  return response.json();
}

function element(tag, text) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  return node;
}

function control(name, type, value, choices) {
  const field = element(choices ? "select" : "input");
  field.name = name;
  field.setAttribute("aria-label", name);
  if (choices) {
    for (const choice of choices) field.add(new Option(choice, choice));
  } else {
    field.type = type;
  }
  if (type === "checkbox") field.checked = value === true || value === "true";
  else field.value = value ?? "";
  return field;
}

function collection(option, value, update) {
  const rename = option.Type === "map";
  const group = element("details");
  const rows = element("div");
  const add = element("button", rename ? "+ Add rename" : "+ Add override");
  const summary = element("summary");
  group.append(summary, element("small", option.Description), rows, add);

  function refresh() {
    summary.textContent = option.Name + " (" + rows.childElementCount + ")";
  }

  function save() {
    const entries = Array.from(rows.children, row => row.read());
    if (rename) {
      const names = new Set();
      for (const row of rows.children) {
        const key = row.firstChild;
        key.setCustomValidity(names.has(key.value) ? "Use a different SQL name for each rename." : "");
        names.add(key.value);
      }
    }
    update(rename ? Object.fromEntries(entries) : entries);
    refresh();
  }

  function append(item) {
    const row = element("div");
    row.className = "entry";
    const remove = element("button", "Remove");
    remove.onclick = () => { row.remove(); save(); };
    if (rename) {
      const key = control("SQL name", "text", item[0]);
      const name = control("Go name", "text", item[1]);
      key.placeholder = "SQL name";
      name.placeholder = "Go name";
      row.append(key, name);
      row.read = () => [key.value, name.value];
    } else {
      const kind = control("Match by", "", item.column ? "column" : "db_type", ["db_type", "column"]);
      const match = control("YQL type or column", "text", item.column || item.db_type);
      const nullable = control("nullable", "checkbox", item.nullable);
      const label = element("label", "nullable");
      label.prepend(nullable);
      const go = item.go_type ?? "";
      const type = control("Go type", "text", go.type ?? go);
      const path = control("Import path", "text", go.import);
      const pkg = control("Go package", "text", go.package);
      type.placeholder = "Go type";
      path.placeholder = "Import path (optional)";
      pkg.placeholder = "Package (optional)";
      function syncKind() {
        label.hidden = kind.value === "column";
        match.placeholder = label.hidden ? "table.column" : "YQL type";
      }
      kind.oninput = syncKind;
      syncKind();
      row.append(kind, match, type, path, pkg, label);
      row.read = () => {
        const rule = {[kind.value]: match.value, go_type: type.value};
        if (!label.hidden && nullable.checked) rule.nullable = true;
        if (path.value || pkg.value) {
          rule.go_type = {type: type.value};
          if (path.value) rule.go_type.import = path.value;
          if (pkg.value) rule.go_type.package = pkg.value;
        }
        return rule;
      };
    }
    row.append(remove);
    rows.append(row);
    refresh();
  }
  for (const item of rename ? Object.entries(value ?? {}) : value ?? []) append(item);
  refresh();
  rows.oninput = save;
  add.onclick = () => { append({}); rows.lastChild.firstChild.focus(); };
  return group;
}

export function targetSettings(target, title, change) {
  const {language, options, values} = target;
  const section = element("fieldset");
  section.append(element("legend", title));
  const advanced = [];
  const fields = {};
  for (const option of options) {
    const {Name: name, Type: type, Default: fallback} = option;
    const value = values[name];
    const update = next => change(language, name, next);
    if (type === "map" || type === "list") {
      advanced.push(target.yamlOnly?.includes(name)
        ? element("small", "Edit " + name + " in YAML to preserve comments.")
        : collection(option, value, update));
      continue;
    }
    const label = element("label");
    const text = element("span", name);
    text.append(element("small", option.Description));
    const inputType = type === "boolean" ? "checkbox" : type === "integer" ? "number" : "text";
    const field = control(name, inputType, value ?? (type === "string" ? "" : fallback), option.Values);
    if (type === "string") field.placeholder = fallback;
    if (type === "integer") field.min = 0;
    field.required = option.Required;
    fields[name] = field;
    field.oninput = () => {
      if (type === "boolean") update(field.checked);
      else if (type === "integer") update(field.valueAsNumber);
      else update(field.value);
    };
    label.append(text, field);
    if (name === "runtime" || name === "sql_package") section.firstChild.after(label);
    else section.append(label);
  }
  section.append(...advanced);
  function dependencies() {
    if (language === "python") {
      const async = fields.emit_async_querier;
      async.disabled = fields.runtime.value !== "ydb" && !async.checked;
    }
    if (language === "go") fields.json_tags_case_style.disabled = !fields.emit_json_tags.checked;
  }
  section.oninput = dependencies;
  dependencies();
  return section;
}
