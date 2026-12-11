"use strict";

// ---------------------------------------------------------------- labels --
const DE = {
  material_class: "Materialklasse", material_type: "Materialtyp", material_name: "Materialname",
  brand_name: "Marke", material_abbreviation: "Kürzel", primary_color: "Hauptfarbe",
  secondary_color_0: "Zweitfarbe 1", secondary_color_1: "Zweitfarbe 2", secondary_color_2: "Zweitfarbe 3",
  secondary_color_3: "Zweitfarbe 4", secondary_color_4: "Zweitfarbe 5", primary_color_lab: "Hauptfarbe (CIELAB)",
  primary_color_ral: "RAL-Code", transmission_distance: "Transmission Distance (HueForge)", tags: "Eigenschaften",
  nominal_netto_full_weight: "Nettogewicht (nominal)", actual_netto_full_weight: "Nettogewicht (tatsächlich)",
  empty_container_weight: "Leergewicht Spule", nominal_full_length: "Länge (nominal)", actual_full_length: "Länge (tatsächlich)",
  density: "Dichte", filament_diameter: "Filamentdurchmesser", min_nozzle_diameter: "Min. Düsendurchmesser",
  min_print_temperature: "Drucktemp. min", max_print_temperature: "Drucktemp. max", preheat_temperature: "Vorheiztemperatur",
  min_bed_temperature: "Betttemp. min", max_bed_temperature: "Betttemp. max", min_chamber_temperature: "Kammertemp. min",
  max_chamber_temperature: "Kammertemp. max", chamber_temperature: "Kammertemperatur", drying_temperature: "Trocknungstemp.",
  drying_time: "Trocknungsdauer", hardness_shore_a: "Härte Shore A", hardness_shore_d: "Härte Shore D",
  container_width: "Spulenbreite", container_outer_diameter: "Spule Außen-Ø", container_inner_diameter: "Spule Innen-Ø",
  container_hole_diameter: "Spule Loch-Ø", manufactured_date: "Herstellungsdatum", expiration_date: "Ablaufdatum",
  gtin: "GTIN / EAN", country_of_origin: "Herkunftsland", certifications: "Zertifizierungen", write_protection: "Schreibschutz",
  brand_specific_instance_id: "Hersteller-ID Exemplar", brand_specific_package_id: "Hersteller-ID Produkt",
  brand_specific_material_id: "Hersteller-ID Material", instance_uuid: "Instance UUID", package_uuid: "Package UUID",
  material_uuid: "Material UUID", brand_uuid: "Brand UUID", viscosity_18c: "Viskosität 18 °C", viscosity_25c: "Viskosität 25 °C",
  viscosity_40c: "Viskosität 40 °C", viscosity_60c: "Viskosität 60 °C", container_volumetric_capacity: "Behältervolumen",
  cure_wavelength: "Aushärte-Wellenlänge",
  consumed_weight: "Verbrauchtes Gewicht", workgroup: "Arbeitsgruppe", general_purpose_range_user: "GP-Bereich Nutzer",
  last_stir_time: "Zuletzt umgerührt", storage_location: "Lagerort", purchase_time: "Kaufdatum",
  purchase_price: "Kaufpreis", purchase_currency: "Währung",
};
const GROUPS = [
  ["Material", ["material_class", "material_type", "material_name", "brand_name", "material_abbreviation"]],
  ["Farbe", ["primary_color", "primary_color_ral", "primary_color_lab", "transmission_distance",
    "secondary_color_0", "secondary_color_1", "secondary_color_2", "secondary_color_3", "secondary_color_4"]],
  ["Eigenschaften", ["tags"]],
  ["Gewicht & Länge", ["nominal_netto_full_weight", "actual_netto_full_weight", "empty_container_weight",
    "nominal_full_length", "actual_full_length", "density", "filament_diameter", "min_nozzle_diameter"]],
  ["Temperaturen", ["min_print_temperature", "max_print_temperature", "preheat_temperature", "min_bed_temperature",
    "max_bed_temperature", "min_chamber_temperature", "max_chamber_temperature", "chamber_temperature",
    "drying_temperature", "drying_time", "hardness_shore_a", "hardness_shore_d"]],
  ["Spule", ["container_width", "container_outer_diameter", "container_inner_diameter", "container_hole_diameter"]],
  ["Herkunft & Daten", ["manufactured_date", "expiration_date", "gtin", "country_of_origin", "certifications", "write_protection"]],
  ["Kennungen", ["brand_specific_instance_id", "brand_specific_package_id", "brand_specific_material_id",
    "brand_uuid", "material_uuid", "package_uuid", "instance_uuid"]],
  ["Resin (SLA)", ["viscosity_18c", "viscosity_25c", "viscosity_40c", "viscosity_60c", "container_volumetric_capacity", "cure_wavelength"]],
];
const UNITS = { "degree_celsius": "°C", "C": "°C" };

// ----------------------------------------------------------------- state --
let schema = null;
let tag = null;          // last tag info from server
let connected = false;
let mode = "usb";
const $ = (s) => document.querySelector(s);

async function api(path, opts = {}) {
  const init = { method: opts.method || (opts.body !== undefined ? "POST" : "GET"), headers: {} };
  if (opts.body !== undefined) {
    if (opts.raw) init.body = opts.body;
    else { init.body = JSON.stringify(opts.body); init.headers["Content-Type"] = "application/json"; }
  }
  const r = await fetch(path, init);
  if (opts.download) {
    if (!r.ok) throw new Error((await r.json()).error || r.statusText);
    return r.blob();
  }
  const j = await r.json();
  if (!j.ok) throw new Error(j.error || "Fehler");
  return j;
}

function toast(text, bad = false) {
  const t = $("#toast");
  t.textContent = text;
  t.className = "show" + (bad ? " bad" : "");
  clearTimeout(toast._t);
  toast._t = setTimeout(() => (t.className = ""), bad ? 6000 : 3000);
}

function label(f) { return DE[f.name] || f.name.replace(/_/g, " "); }
function unit(f) { return f.unit ? (UNITS[f.unit] || f.unit) : ""; }

// ----------------------------------------------------------- connection --
function setMode(m) {
  mode = m;
  document.querySelectorAll(".seg-btn").forEach((b) => b.classList.toggle("active", b.dataset.mode === m));
  $("#usb-box").hidden = m !== "usb";
  $("#ble-box").hidden = m !== "ble";
}

async function loadPorts() {
  const sel = $("#port");
  try {
    const { ports } = await api("/api/ports");
    sel.innerHTML = "";
    if (!ports.length) sel.innerHTML = '<option value="">– kein Port gefunden –</option>';
    for (const p of ports) {
      const o = document.createElement("option");
      o.value = p.port;
      o.textContent = `${p.port} ${p.flipper ? "· Flipper" : "· " + p.description}`;
      sel.appendChild(o);
    }
  } catch (e) { toast(e.message, true); }
}

async function bleScan() {
  const btn = $("#ble-scan");
  btn.disabled = true; btn.textContent = "Suche…";
  try {
    const { devices } = await api("/api/ble/scan");
    const sel = $("#ble-dev");
    sel.innerHTML = devices.length ? "" : '<option value="">– nichts gefunden –</option>';
    for (const d of devices) {
      const o = document.createElement("option");
      o.value = d.address;
      o.textContent = `${d.name}${d.flipper ? " ★" : ""} (${d.rssi ?? "?"} dBm)`;
      sel.appendChild(o);
    }
  } catch (e) { toast(e.message, true); }
  btn.disabled = false; btn.textContent = "Suchen";
}

async function connect() {
  const btn = $("#connect");
  btn.disabled = true; btn.textContent = "Verbinde…";
  try {
    const body = { type: mode, app_path: $("#app-path").value.trim() };
    if (mode === "usb") body.port = $("#port").value; else body.address = $("#ble-dev").value;
    const r = await api("/api/connect", { body });
    toast(`Verbunden über ${r.transport}`);
  } catch (e) { toast(e.message, true); }
  btn.textContent = "Verbinden";
  await refreshStatus();
}

async function disconnect() {
  try { await api("/api/disconnect", { body: {} }); } catch (e) { toast(e.message, true); }
  await refreshStatus();
}

function setConnected(c, transport) {
  connected = c;
  const chip = $("#conn-chip");
  chip.className = "chip " + (c ? "on" : "off");
  chip.textContent = c ? `Verbunden · ${transport}` : "Nicht verbunden";
  $("#connect").disabled = c;
  $("#disconnect").disabled = !c;
  $("#read").disabled = !c;
  $("#write").disabled = !c || !tag;
}

async function refreshStatus() {
  try {
    const s = await api("/api/status");
    setConnected(s.connected, s.transport);
    return s;
  } catch (e) { setConnected(false); }
}

// ------------------------------------------------------------ tag flows --
function overlay(show, title, text) {
  $("#overlay").hidden = !show;
  if (title) $("#ov-title").textContent = title;
  if (text) $("#ov-text").textContent = text;
}

async function readTag() {
  overlay(true, "Tag lesen", "Den Tag flach an die Rückseite des Flippers halten.");
  try {
    const r = await api("/api/read", { body: {} });
    showTag(r.tag);
    toast(r.tag.decoded.ok ? "Tag gelesen" : "Tag gelesen – keine OpenPrintTag-Daten (leer?)");
  } catch (e) { toast(e.message, true); }
  overlay(false);
}

async function writeTag() {
  const data = collect();
  const same = $("#same-tag").checked;
  if (!same && data.main.instance_uuid && tag && tag.source === "tag") {
    if (!confirm("Die Instance UUID gehört zum gelesenen Tag. Beim Kopieren auf einen anderen Tag sollte sie entfernt werden.\n\nTrotzdem mit dieser UUID schreiben?")) return;
  }
  overlay(true, "Auf Tag schreiben", same && tag && tag.uid ? `Denselben Tag (UID ${tag.uid}) an den Flipper halten.` : "Den Ziel-Tag an die Rückseite des Flippers halten.");
  try {
    const r = await api("/api/write", { body: { ...data, same_tag_only: same } });
    showTag(r.tag, true);
    toast(r.message || "Geschrieben");
  } catch (e) { toast("Schreiben fehlgeschlagen:\n" + e.message, true); }
  overlay(false);
}

async function cancelOp() {
  try { await api("/api/cancel", { body: {} }); } catch (e) { /* ignore */ }
}

async function newData() {
  if (tag && !confirm("Aktuelle Daten verwerfen?")) return;
  const r = await api("/api/new", { body: {} });
  showTag(r.tag);
}

async function importFile(file) {
  try {
    const buf = await file.arrayBuffer();
    const r = await api("/api/import?name=" + encodeURIComponent(file.name), { body: buf, raw: true });
    showTag(r.tag);
    toast(r.tag.decoded.ok ? `${file.name} geladen` : `${file.name}: keine OpenPrintTag-Daten`);
  } catch (e) { toast(e.message, true); }
}

async function exportFile(format) {
  try {
    const blob = await api("/api/export", { body: { ...collect(), format }, download: true });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    const name = (collect().main.material_name || "openprinttag").replace(/[^\w.-]+/g, "_");
    a.download = `${name}.${format}`;
    a.click();
    URL.revokeObjectURL(a.href);
  } catch (e) { toast(e.message, true); }
}

// --------------------------------------------------------------- editor --
function showTag(t, keepScroll = false) {
  tag = t;
  $("#empty").hidden = true;
  $("#editor").hidden = false;
  $("#info-card").hidden = false;
  $("#export-bin").disabled = false;
  $("#export-json").disabled = false;
  $("#write").disabled = !connected;
  const src = { tag: "Tag (gelesen)", file: "Datei", new: "Neu" }[t.source] || t.source;
  $("#i-source").textContent = src;
  $("#i-uid").textContent = t.uid || "–";
  $("#i-size").textContent = t.size ? `${t.size} Byte (${t.block_count} × ${t.block_size})` : "SLIX2-Standard (wird beim Schreiben formatiert)";
  const d = t.decoded;
  buildForm(d.ok ? d.main || {} : {}, d.ok ? d.aux || {} : {}, d);
  if (!d.ok) {
    if (!d.main) buildForm({ material_class: "FFF" }, {}, d);
    showMessages([{ cls: "warn", text: d.error + " – beim Schreiben wird der Tag neu formatiert." }]);
  }
  updateRegions(d.regions);
  updateSummary();
  if (!keepScroll) window.scrollTo(0, 0);
}

function showMessages(list) {
  const box = $("#msgs");
  box.innerHTML = "";
  for (const m of list) {
    const div = document.createElement("div");
    div.className = "msg " + m.cls;
    div.textContent = m.text;
    box.appendChild(div);
  }
}

function updateRegions(regions) {
  for (const n of ["main", "aux"]) {
    const r = regions && regions[n];
    const bar = $("#bar-" + n), txt = $("#txt-" + n);
    if (!r) { bar.style.width = "0"; txt.textContent = n === "aux" && tag && tag.size ? "kein Bereich" : "–"; continue; }
    const pct = Math.min(100, Math.round((100 * r.used_size) / r.size));
    bar.style.width = pct + "%";
    bar.className = pct >= 100 ? "full" : pct > 85 ? "high" : "";
    txt.textContent = `${r.used_size} / ${r.size} Byte`;
  }
}

function fieldDefs(section) { return schema[section]; }

function buildForm(main, aux, decoded) {
  const form = $("#form");
  form.innerHTML = "";
  const byName = Object.fromEntries(fieldDefs("main").map((f) => [f.name, f]));
  const used = new Set();
  for (const [title, names] of GROUPS) {
    const defs = names.map((n) => byName[n]).filter(Boolean);
    defs.forEach((f) => used.add(f.name));
    form.appendChild(group(title, defs, "main", main, title));
  }
  const rest = fieldDefs("main").filter((f) => !used.has(f.name));
  if (rest.length) form.appendChild(group("Weitere", rest, "main", main));
  form.appendChild(group("Verbrauch & Lager (aux)", fieldDefs("aux"), "aux", aux));

  const unknown = Object.entries((decoded && decoded.main_unknown) || {}).concat(Object.entries((decoded && decoded.aux_unknown) || {}));
  if (unknown.length) {
    const c = document.createElement("section");
    c.className = "card group";
    c.innerHTML = `<h3>Unbekannte Felder (bleiben erhalten)</h3>`;
    const pre = document.createElement("div");
    pre.className = "mono";
    pre.textContent = unknown.map(([k, v]) => `CBOR ${k} → ${v}`).join("\n");
    c.appendChild(pre);
    form.appendChild(c);
  }
  updateClassVisibility();
}

function group(title, defs, section, values, key) {
  const c = document.createElement("section");
  c.className = "card group";
  if (key) c.dataset.group = key;
  const head = document.createElement("div");
  head.className = "group-head";
  head.innerHTML = `<h3></h3>`;
  head.querySelector("h3").textContent = title;
  if (title === "Material") {
    const b = document.createElement("button");
    b.type = "button"; b.className = "btn ghost small"; b.textContent = "Standardwerte des Typs übernehmen";
    b.title = "Füllt leere Felder mit den Prusa-Standardwerten des Materialtyps";
    b.onclick = applyTypeDefaults;
    head.appendChild(b);
  }
  if (title === "Kennungen") {
    const b = document.createElement("button");
    b.type = "button"; b.className = "btn ghost small"; b.textContent = "UUIDs berechnen";
    b.onclick = computeUuids;
    head.appendChild(b);
  }
  c.appendChild(head);
  const grid = document.createElement("div");
  grid.className = "grid";
  for (const f of defs) grid.appendChild(field(f, section, values[f.name]));
  c.appendChild(grid);
  return c;
}

function field(f, section, value) {
  const w = document.createElement("div");
  w.className = "f";
  w.dataset.section = section;
  w.dataset.name = f.name;
  w.dataset.type = f.type;
  if (f.category) w.dataset.category = f.category;
  const lab = document.createElement("label");
  lab.className = "name";
  const id = `${section}-${f.name}`;
  lab.htmlFor = id;
  lab.innerHTML = `<span></span>`;
  lab.querySelector("span").textContent = label(f);
  if (f.required === true) lab.insertAdjacentHTML("beforeend", '<span class="rec" title="Pflichtfeld">*</span>');
  else if (f.required === "recommended") lab.insertAdjacentHTML("beforeend", '<span class="rec" title="empfohlen">•</span>');
  w.appendChild(lab);
  let ctl;

  switch (f.type) {
    case "enum": {
      ctl = document.createElement("select");
      ctl.innerHTML = '<option value="">–</option>';
      for (const it of f.items) {
        const o = document.createElement("option");
        o.value = it.name;
        o.textContent = it.label && it.label !== it.name ? `${it.name} – ${it.label}` : it.name;
        ctl.appendChild(o);
      }
      if (value !== undefined && value !== null) {
        if (![...ctl.options].some((o) => o.value === String(value))) {
          const o = document.createElement("option"); o.value = String(value); o.textContent = `#${value} (unbekannt)`; ctl.appendChild(o);
        }
        ctl.value = String(value);
      }
      if (f.name === "material_class") ctl.addEventListener("change", updateClassVisibility);
      break;
    }
    case "enum_array":
      w.classList.add("wide");
      w.appendChild(chips(f, value || []));
      break;
    case "color_rgba": {
      ctl = document.createElement("div");
      ctl.className = "unit-wrap";
      const col = document.createElement("input"); col.type = "color";
      const hex = document.createElement("input"); hex.placeholder = "#rrggbb[aa]"; hex.className = "mono"; hex.id = id;
      const clr = document.createElement("button"); clr.type = "button"; clr.className = "btn ghost small"; clr.textContent = "×"; clr.title = "Leeren";
      if (value) { hex.value = value; col.value = value.slice(0, 7); }
      col.addEventListener("input", () => { const a = hex.value.length === 9 ? hex.value.slice(7) : ""; hex.value = col.value + a; changed(); });
      hex.addEventListener("change", () => { if (/^#[0-9a-f]{6}/i.test(hex.value)) col.value = hex.value.slice(0, 7); });
      clr.onclick = () => { hex.value = ""; changed(); };
      ctl.append(col, hex, clr);
      w.appendChild(ctl);
      ctl = null;
      break;
    }
    case "color_lab": {
      const box = document.createElement("div"); box.className = "lab";
      ["L*", "a*", "b*"].forEach((p, i) => {
        const inp = document.createElement("input"); inp.type = "number"; inp.step = "any"; inp.placeholder = p;
        if (i === 0) inp.id = id;
        if (Array.isArray(value)) inp.value = value[i];
        box.appendChild(inp);
      });
      w.appendChild(box);
      break;
    }
    case "timestamp": {
      ctl = document.createElement("input"); ctl.type = "date";
      if (value) {
        ctl.value = new Date(value * 1000).toISOString().slice(0, 10);
        ctl.dataset.orig = value; // keep exact time when the day is not changed
        ctl.dataset.origDay = ctl.value;
      }
      break;
    }
    case "int":
    case "number": {
      ctl = document.createElement("input"); ctl.type = "number"; ctl.step = f.type === "int" ? "1" : "any";
      if (f.min != null) ctl.min = f.min;
      if (f.max != null) ctl.max = f.max;
      if (value !== undefined && value !== null) ctl.value = value;
      break;
    }
    case "uuid": {
      ctl = document.createElement("input"); ctl.className = "mono"; ctl.placeholder = "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx";
      if (value) ctl.value = value;
      w.classList.add("wide");
      break;
    }
    default: { // string
      ctl = document.createElement("input");
      if (f.max_length) ctl.maxLength = f.max_length;
      if (value !== undefined && value !== null) ctl.value = value;
      if (f.max_length) {
        const cnt = document.createElement("span"); cnt.className = "count";
        const upd = () => (cnt.textContent = `${new TextEncoder().encode(ctl.value).length}/${f.max_length}`);
        ctl.addEventListener("input", upd); upd();
        lab.appendChild(cnt);
      }
    }
  }
  if (ctl) {
    ctl.id = id;
    if (unit(f)) {
      const uw = document.createElement("div"); uw.className = "unit-wrap";
      const u = document.createElement("span"); u.className = "unit"; u.textContent = unit(f);
      uw.append(ctl, u); w.appendChild(uw);
    } else w.appendChild(ctl);
  }
  if (f.description) {
    const d = document.createElement("div"); d.className = "desc"; d.textContent = f.description.length > 140 ? f.description.slice(0, 137) + "…" : f.description;
    d.title = f.description;
    w.appendChild(d);
  }
  w.addEventListener("input", changed);
  w.addEventListener("change", changed);
  markSet(w);
  return w;
}

function chips(f, value) {
  const wrap = document.createElement("div");
  const set = new Set(value);
  const known = new Set(f.items.map((i) => i.name));
  if (f.items.length > 12) {
    const tools = document.createElement("div"); tools.className = "chips-tools";
    const q = document.createElement("input"); q.placeholder = "Filtern…";
    q.addEventListener("input", () => {
      const s = q.value.toLowerCase();
      wrap.querySelectorAll(".tagchip").forEach((c) => (c.hidden = s && !c.textContent.toLowerCase().includes(s) && !c.title.toLowerCase().includes(s)));
    });
    tools.appendChild(q);
    const cnt = document.createElement("span"); cnt.className = "unit"; cnt.dataset.counter = "1";
    tools.appendChild(cnt);
    wrap.appendChild(tools);
  }
  const cats = {};
  for (const it of f.items) (cats[it.category || ""] ||= []).push(it);
  for (const [cat, items] of Object.entries(cats)) {
    if (cat) { const h = document.createElement("div"); h.className = "chip-cat"; h.textContent = (schema.tag_categories[cat] || cat); wrap.appendChild(h); }
    const box = document.createElement("div"); box.className = "chips";
    for (const it of items) box.appendChild(chip(it.name, it.label || it.name, it.description, set.has(it.name), f));
    wrap.appendChild(box);
  }
  const unk = value.filter((v) => !known.has(v));
  if (unk.length) {
    const box = document.createElement("div"); box.className = "chips";
    for (const v of unk) { const c = chip(String(v), `#${v}`, "Unbekannter Wert (bleibt erhalten)", true, f); c.classList.add("unknown"); c.dataset.raw = v; box.appendChild(c); }
    wrap.appendChild(box);
  }
  setTimeout(() => countChips(wrap, f), 0);
  return wrap;
}

function chip(name, text, desc, on, f) {
  const c = document.createElement("button");
  c.type = "button"; c.className = "tagchip" + (on ? " on" : ""); c.textContent = text; c.dataset.value = name;
  c.title = desc || name;
  c.onclick = () => {
    const wrap = c.closest(".f");
    const n = wrap.querySelectorAll(".tagchip.on").length;
    if (!c.classList.contains("on") && f.max_length && n >= f.max_length) { toast(`Maximal ${f.max_length} Einträge`, true); return; }
    c.classList.toggle("on");
    countChips(wrap, f);
    changed();
  };
  return c;
}

function countChips(el, f) {
  const wrap = el.closest ? el.closest(".f") || el : el;
  const cnt = wrap.querySelector("[data-counter]");
  if (cnt) cnt.textContent = `${wrap.querySelectorAll(".tagchip.on").length}/${f.max_length || "∞"} gewählt`;
}

function markSet(w) {
  const v = readField(w);
  w.classList.toggle("set", v !== undefined);
}

function readField(w) {
  const t = w.dataset.type;
  if (t === "enum_array") {
    const out = [...w.querySelectorAll(".tagchip.on")].map((c) => (c.dataset.raw !== undefined ? Number(c.dataset.raw) : c.dataset.value));
    return out.length ? out : undefined;
  }
  if (t === "color_lab") {
    const vals = [...w.querySelectorAll("input")].map((i) => i.value.trim());
    if (vals.every((v) => v === "")) return undefined;
    return vals.map((v) => Number(v || 0));
  }
  if (t === "color_rgba") {
    const v = w.querySelector("input.mono").value.trim().toLowerCase();
    return v ? v : undefined;
  }
  const el = w.querySelector("input, select");
  const v = el.value.trim();
  if (v === "") return undefined;
  if (t === "int") return parseInt(v, 10);
  if (t === "number") return parseFloat(v);
  if (t === "timestamp") {
    if (el.dataset.origDay === v) return Number(el.dataset.orig);
    return Math.floor(Date.parse(v + "T00:00:00Z") / 1000);
  }
  if (t === "enum") {
    const o = el.selectedOptions && el.selectedOptions[0];
    return o && o.textContent.startsWith("#") ? Number(v) : v; // unknown enum value keeps its number
  }
  return v;
}

function collect() {
  const out = { main: {}, aux: {} };
  document.querySelectorAll("#form .f").forEach((w) => {
    const v = readField(w);
    if (v !== undefined && !Number.isNaN(v)) out[w.dataset.section][w.dataset.name] = v;
  });
  return out;
}

function updateClassVisibility() {
  const cls = document.getElementById("main-material_class")?.value;
  const sla = cls === "SLA";
  document.querySelectorAll("#form .f[data-category]").forEach((w) => {
    const cat = w.dataset.category;
    const hide = (cat === "sla" && !sla) || (cat === "fff" && sla);
    w.hidden = hide && readField(w) === undefined;
  });
  document.querySelectorAll("#form .group").forEach((g) => {
    const fields = g.querySelectorAll(".f");
    if (fields.length) g.hidden = [...fields].every((f) => f.hidden);
  });
}

let previewTimer = null;
function changed(e) {
  if (e && e.target) { const w = e.target.closest(".f"); if (w) markSet(w); }
  updateSummary();
  clearTimeout(previewTimer);
  previewTimer = setTimeout(preview, 350);
}

async function preview() {
  if (!tag) return;
  try {
    const r = await api("/api/preview", { body: collect() });
    updateRegions(r.regions);
    const msgs = [];
    for (const e of (r.validation && r.validation.errors) || []) msgs.push({ cls: "err", text: e });
    for (const w of ((r.validation && r.validation.warnings) || []).filter((w) => !/recommended/.test(w))) msgs.push({ cls: "warn", text: w });
    const missing = ((r.validation && r.validation.warnings) || []).filter((w) => /recommended/.test(w)).map((w) => w.match(/'(.+)'/)?.[1]).filter(Boolean);
    if (missing.length) msgs.push({ cls: "warn", text: "Empfohlen, aber leer: " + missing.map((n) => DE[n] || n).join(", ") });
    showMessages(msgs);
    $("#write").disabled = !connected;
  } catch (e) {
    showMessages([{ cls: "err", text: e.message }]);
    $("#write").disabled = true;
  }
}

function updateSummary() {
  const { main, aux } = collect();
  $("#sum-title").textContent = main.material_name || "(ohne Namen)";
  $("#sum-sub").textContent = [main.brand_name, main.material_type, main.material_class].filter(Boolean).join(" · ");
  const col = main.primary_color;
  $("#sum-swatch").style.setProperty("--sw", col ? (col.length === 9 ? col : col + "ff") : "transparent");
  const full = main.actual_netto_full_weight ?? main.nominal_netto_full_weight;
  $("#sum-rem").textContent = full != null ? `${Math.round((full - (aux.consumed_weight || 0)) * 10) / 10} g` : "–";
}

function applyTypeDefaults() {
  const type = document.getElementById("main-material_type")?.value;
  const def = fieldDefs("main").find((f) => f.name === "material_type")?.items.find((i) => i.name === type);
  if (!def || !def.defaults) { toast("Kein Materialtyp mit Standardwerten gewählt", true); return; }
  let n = 0;
  for (const [k, v] of Object.entries(def.defaults)) {
    const el = document.getElementById("main-" + k);
    if (el && el.value === "") { el.value = v; markSet(el.closest(".f")); n++; }
  }
  toast(n ? `${n} Standardwerte übernommen` : "Alle Felder waren schon gesetzt");
  changed();
}

async function computeUuids() {
  try {
    const { uuids } = await api("/api/uuids", { body: collect() });
    let n = 0;
    for (const [k, v] of Object.entries(uuids)) {
      const el = document.getElementById("main-" + k);
      if (el && !el.value) { el.value = v; markSet(el.closest(".f")); n++; }
    }
    toast(n ? `${n} UUID(s) eingetragen` : "Keine leeren UUID-Felder (oder Marke/Name fehlen)");
    changed();
  } catch (e) { toast(e.message, true); }
}

// ------------------------------------------------------------------ init --
async function init() {
  document.querySelectorAll(".seg-btn").forEach((b) => (b.onclick = () => setMode(b.dataset.mode)));
  $("#ports-refresh").onclick = loadPorts;
  $("#ble-scan").onclick = bleScan;
  $("#connect").onclick = connect;
  $("#disconnect").onclick = disconnect;
  $("#read").onclick = readTag;
  $("#write").onclick = writeTag;
  $("#new").onclick = newData;
  $("#import").onchange = (e) => { if (e.target.files[0]) importFile(e.target.files[0]); e.target.value = ""; };
  $("#export-bin").onclick = () => exportFile("bin");
  $("#export-json").onclick = () => exportFile("json");
  $("#ov-cancel").onclick = cancelOp;
  try {
    schema = (await api("/api/schema")).schema;
  } catch (e) { toast("Schema konnte nicht geladen werden: " + e.message, true); return; }
  await loadPorts();
  const s = await refreshStatus();
  if (s && s.tag) showTag(s.tag);
  setInterval(async () => {
    const st = await refreshStatus();
    if (st && !$("#overlay").hidden && st.device_status) $("#ov-text").textContent = st.device_status;
  }, 3000);
}
init();
