"use strict";
// The Materials side of Connect's OpenPrintTag page, shown while this app is linked to
// Connect: spools, tag links, printer slots and catalogue suggestions. It follows
// openprinttag-connect/ui/src/page.svelte; the server passes the requests on (api_bridge_api).
// Uses the helpers of app.js, which calls matInit, matBridge, matForm, matShown, matRender and matKeep.

const mat = {
  linked: "",          // address of the linked Connect, "" while not linked
  missing: false,      // the Materials module does not answer
  spools: [], links: {}, brands: [], rows: [], printers: [], allPrinters: [], tools: [],
  pick: "", slot: "", printer: "", namesFor: "", auto: {},
};
try { mat.printer = localStorage.getItem("opt-printer") || ""; } catch (e) { /* private mode */ }

const connectApi = async (module, method, path, extra = {}) =>
  (await api("/api/bridge/api", { body: { module, method, path, ...extra } })).data;
const materials = (method, path, extra) => connectApi("materials", method, path, extra);
const linksApi = (method, path, extra) => connectApi("own", method, path, extra);

const matFail = (e) => toast(e.message, true);
const fieldOf = (name) => fieldDefs("main").find((f) => f.name === name);
const grams = (g) => (g === undefined || g === null ? "?" : Math.round(g));
const tagUid = () => (tag && tag.uid ? tag.uid.replace(/\s/g, "") : "");
// The UID of the chip the editor stands for; a loaded file names none.
const chipUid = () => (tag && tag.source !== "file" ? tagUid().toUpperCase() || undefined : undefined);
const fullWeight = (main) => main.actual_netto_full_weight ?? main.nominal_netto_full_weight;

function linkKey(main) {
  if (typeof main.instance_uuid === "string" && main.instance_uuid) return main.instance_uuid.toLowerCase();
  if (tagUid() && (tag.source === "tag" || tag.source === "spool")) return `uid-${tagUid().toLowerCase()}`;
  return undefined;
}

// The editor's data and what Materials knows of it.
function matState() {
  const { main, aux } = tag ? collect() : { main: {}, aux: {} };
  const key = tag ? linkKey(main) : undefined;
  const link = key ? mat.links[key] : undefined;
  const spool = link ? mat.spools.find((s) => s.id === link.spool_id) : undefined;
  const full = fullWeight(main);
  const remaining = full === undefined ? undefined : Math.round((full - Number(aux.consumed_weight || 0)) * 10) / 10;
  return { main, aux, key, link, spool, remaining };
}

// Puts other values into the editor. The form is built anew, so the field the person is in
// gets the focus back.
function setEditor(main, aux) {
  const id = document.activeElement?.closest("#form") ? document.activeElement.id : "";
  buildForm(main, aux, tag.decoded);
  const el = id ? document.getElementById(id) : null;
  if (el) {
    el.focus({ preventScroll: true });
    if (el.type === "text") el.setSelectionRange(el.value.length, el.value.length);
  }
  changed();
}

// ---------------------------------------------------------------- loading --
function matBridge(b) {
  const url = b && b.linked ? b.url : "";
  if (url === mat.linked) return;
  mat.linked = url;
  Object.assign(mat, { spools: [], links: {}, brands: [], rows: [], printers: [], allPrinters: [], tools: [], missing: false, pick: "", slot: "", namesFor: "" });
  matRender();
  if (url) loadMaterials();
}

async function loadMaterials() {
  if (!mat.linked) return;
  const spools = async () => {
    const out = [];
    for (let offset = 0; offset < 2000; offset += 100) {
      const page = await materials("GET", "/spools", { query: { offset, limit: 100 } });
      const rows = Array.isArray(page) ? page : page.spools || [];
      out.push(...rows);
      if (rows.length < 100) break;
    }
    return out;
  };
  await Promise.all([
    spools().then((l) => { mat.spools = l.filter((s) => !s.archived_at); mat.missing = false; }, () => (mat.missing = true)),
    linksApi("GET", "/links").then((r) => (mat.links = r.links || {}), matFail),
    materials("GET", "/catalogue/brands").then((r) => (mat.brands = r.brands || []), () => (mat.brands = [])),
    materials("GET", "/printers").then((r) => {
      mat.allPrinters = r.printers || [];
      mat.printers = mat.allPrinters.filter((p) => p.may_operate);
      if (!mat.printers.some((p) => p.id === mat.printer)) mat.printer = mat.printers[0]?.id || "";
    }, () => (mat.allPrinters = mat.printers = [])),
  ]);
  await loadTools();
  if (tag) {
    const { link } = matState();
    if (link) mat.pick = String(link.spool_id);
    suggest();
    matRender();
  }
}

// The tools (MMU slots) of the chosen printer.
async function loadTools() {
  const id = mat.printer;
  let list = [];
  if (id) {
    try { list = (await materials("GET", `/printers/${id}/tools`)).tools || []; } catch (e) { list = []; }
  }
  if (id === mat.printer) mat.tools = list;
  matRender();
}

// ------------------------------------------------------------- the card --
function toolLabel(tool) {
  const n = Number(tool.id.split(".")[1] ?? tool.id.split(".")[0]) + 1;
  const what = tool.assignment?.material_name || tool.assignment?.abbreviation || tool.reported?.abbreviation;
  return `${t(tool.kind === "slot" ? "slotSlot" : "slotTool")} ${n}${what ? ` · ${what}` : ""}`;
}

// "Printer · Slot 1" for a spool on a printer, "" for one that is not.
function placeOf(spool) {
  const on = spool.tool;
  if (!on || on.gone) return "";
  const [head, sub] = on.tool_id.split(".");
  const where = `${t(sub === undefined ? "slotTool" : "slotSlot")} ${Number(sub ?? head) + 1}`;
  const name = mat.allPrinters.find((p) => p.id === on.device_id)?.name;
  return name ? `${name} · ${where}` : where;
}

function spoolLabel(s) {
  const left = s.remaining_weight_g === undefined ? "" : `, ${grams(s.remaining_weight_g)} g`;
  const place = placeOf(s);
  return `#${s.id} ${s.brand_name} ${s.material_name} (${s.type}${left})${place ? ` · ${place}` : ""}`;
}

// Rebuilds a select only when its entries changed, so an open list is not closed under the hand.
function options(sel, list, value) {
  const made = JSON.stringify(list);
  if (sel.dataset.made !== made) {
    sel.dataset.made = made;
    sel.replaceChildren(...list.map(([v, text, off]) => {
      const o = new Option(text, v);
      o.disabled = !!off;
      return o;
    }));
  }
  sel.value = value;
}

function matRender() {
  $("#mat-card").hidden = !mat.linked;
  if (!mat.linked) return;
  $("#mat-missing").hidden = !mat.missing;
  $("#mat-body").hidden = mat.missing;
  if (mat.missing) return;
  const { key, link, spool, remaining } = matState();
  $("#mat-tag").hidden = !tag;
  if (tag) {
    $("#mat-state").textContent = link
      ? t("matLinked", { id: link.spool_id }) + (spool ? ` · ${spool.brand_name} ${spool.material_name} · ${grams(spool.remaining_weight_g)} g` : "")
      : t("matNotLinked");
  }
  $("#mat-linked").hidden = !link;
  $("#mat-add").hidden = !!link;
  $("#mat-add").disabled = !key;
  const place = spool ? placeOf(spool) : "";
  $("#mat-place").textContent = place ? t("matPlace", { place }) : "";
  $("#mat-compare").textContent = spool ? t("matCompare", { tag: remaining ?? "?", materials: grams(spool.remaining_weight_g) }) : "";
  $("#mat-sync").disabled = remaining === undefined;
  $("#mat-pull").disabled = spool?.remaining_weight_g === undefined;
  $("#mat-pull-write").disabled = spool?.remaining_weight_g === undefined || !connected;

  options($("#mat-spool"), [["", t("matPick")], ...mat.spools.map((s) => [String(s.id), spoolLabel(s)])], mat.pick);
  $("#mat-link").hidden = !tag || !!link;
  $("#mat-link").disabled = !mat.pick || !key;

  $("#slot-box").hidden = !mat.printers.length;
  options($("#slot-printer"), mat.printers.map((p) => [p.id, p.state ? `${p.name} (${p.state})` : p.name]), mat.printer);
  const reason = (r) => { const k = `slot_${r}`; const v = t(k); return v === k ? r : v; };
  options($("#slot-tool"), [["", t("slotPick")], ...mat.tools.map((x) => [x.id, x.assign ? `${toolLabel(x)} – ${reason(x.assign)}` : toolLabel(x), !!x.assign])], mat.slot);
  const chosen = mat.tools.find((x) => x.id === mat.slot);
  const free = !!chosen && !chosen.assign;
  $("#slot-assign").disabled = !free || !(link || mat.pick);
  $("#slot-add-assign").hidden = !tag || !!link;
  $("#slot-add-assign").disabled = !free || !key;
}

// The form was built anew: offer the suggestions again.
function matForm() {
  if (mat.linked && tag) suggest();
  matRender();
}

// Other data is in the editor: the list shows the spool it belongs to.
function matShown() {
  const { link } = matState();
  mat.pick = link ? String(link.spool_id) : "";
  matRender();
}

// --------------------------------------------- brands and material names --
function suggest() {
  const brand = $("#main-brand_name");
  brand?.setAttribute("list", "brand-list");
  $("#main-material_name")?.setAttribute("list", "name-list");
  const brands = [...new Set([...mat.brands.map((b) => b.name), ...mat.spools.map((s) => s.brand_name)].filter(Boolean))].sort((a, b) => a.localeCompare(b));
  $("#brand-list").replaceChildren(...brands.map((b) => new Option(b)));
  loadNames(brand?.value.trim() || "");
}

async function loadNames(brand) {
  if (brand === mat.namesFor) return;
  mat.namesFor = brand;
  mat.rows = [];
  $("#name-list").replaceChildren();
  if (!brand) return;
  const known = mat.brands.find((b) => b.name.toLowerCase() === brand.toLowerCase());
  const query = known ? { brand: known.slug } : { q: brand };
  const rows = [];
  try {
    for (let offset = 0; offset < 300;) {
      const page = await materials("GET", "/materials", { query: { ...query, offset, limit: 100 } });
      rows.push(...(page.rows || []));
      if (page.next === undefined) break;
      offset = page.next;
    }
  } catch (e) { return; }
  if (mat.namesFor !== brand) return;
  mat.rows = rows.filter((r) => r.brand_name.toLowerCase() === brand.toLowerCase());
  $("#name-list").replaceChildren(...[...new Set(mat.rows.map((r) => r.name))].map((n) => new Option(n)));
}

// uuids set by picking a catalogue entry; dropped again when the pick no longer fits.
function setAuto(main, k, v) {
  if (!fieldOf(k)) return;
  main[k] = v;
  mat.auto[k] = v;
}
function dropAuto(main, k) {
  if (main[k] !== undefined && main[k] === mat.auto[k]) delete main[k];
  delete mat.auto[k];
}

// Fills what is still empty from the material type, and 1.75 mm for filament.
function fillDefaults(main) {
  const type = fieldOf("material_type")?.items.find((i) => i.name === main.material_type);
  for (const [k, v] of Object.entries(type?.defaults || {})) {
    if (main[k] === undefined && fieldOf(k)) main[k] = v;
  }
  if (main.material_class !== "SLA" && main.filament_diameter === undefined && fieldOf("filament_diameter")) main.filament_diameter = 1.75;
}

// Material (key in Materials) -> tag field.
const FROM_MATERIAL = [
  ["material_class", "class"], ["material_type", "type"], ["material_abbreviation", "abbreviation"], ["primary_color", "color_rgba"],
  ["density", "density"], ["min_print_temperature", "min_print_temp"], ["max_print_temperature", "max_print_temp"],
  ["preheat_temperature", "preheat_temp"], ["min_bed_temperature", "min_bed_temp"], ["max_bed_temperature", "max_bed_temp"],
  ["chamber_temperature", "chamber_temp"], ["min_chamber_temperature", "min_chamber_temp"], ["max_chamber_temperature", "max_chamber_temp"],
  ["drying_temperature", "drying_temp"], ["drying_time", "drying_time_min"], ["hardness_shore_a", "hardness_shore_a"],
  ["hardness_shore_d", "hardness_shore_d"], ["transmission_distance", "transmission_distance"], ["min_nozzle_diameter", "min_nozzle_diameter"],
];

// A name from Materials fills the material with what Materials knows of it.
async function pickMaterial() {
  const typed = ($("#main-material_name")?.value || "").trim().toLowerCase();
  const row = mat.rows.find((r) => r.name.toLowerCase() === typed);
  let detail;
  if (row) {
    try { detail = await materials("GET", `/materials/${row.uuid}`); } catch (e) { return matFail(e); }
  }
  const { main, aux } = collect();
  dropAuto(main, "material_uuid");
  if (!row) return setEditor(main, aux);
  const m = detail.material || detail.custom || {};
  for (const [field, key] of FROM_MATERIAL) {
    let v = m[key] ?? (key === "class" ? row.class : undefined);
    const def = fieldOf(field);
    if (v === undefined || v === null || v === "" || !def) continue;
    if (field === "primary_color" && typeof v === "string") v = v.toLowerCase();
    if (def.type === "enum" && !def.items?.some((i) => i.name === v)) continue;
    main[field] = v;
  }
  if (typeof m.diameter_um === "number" && fieldOf("filament_diameter")) main.filament_diameter = m.diameter_um / 1000;
  if (!row.is_custom) setAuto(main, "material_uuid", row.uuid);
  fillDefaults(main);
  setEditor(main, aux);
  toast(t("matPicked", { name: row.name }));
}

// A field of the editor was changed by the person.
function edited(name) {
  if (!mat.linked || !tag) return;
  if (name === "material_name") return void pickMaterial();
  const { main, aux } = collect();
  if (name === "material_type" || name === "material_class") {
    fillDefaults(main);
  } else if (name === "brand_name") {
    const typed = (main.brand_name || "").toLowerCase();
    const known = mat.brands.find((b) => b.name.toLowerCase() === typed);
    dropAuto(main, "brand_uuid");
    dropAuto(main, "material_uuid");
    if (known && main.brand_uuid === undefined) setAuto(main, "brand_uuid", known.uuid);
  } else return;
  setEditor(main, aux);
}

// ------------------------------------------------------------- spools --
// The tag's fields in the shape Materials keeps a custom material in.
function customMaterial(main) {
  const out = {
    name: String(main.material_name ?? main.material_type ?? "OpenPrintTag"),
    class: String(main.material_class ?? "FFF"),
  };
  const num = (k) => (typeof main[k] === "number" ? main[k] : undefined);
  const int = (v) => (v === undefined ? undefined : Math.round(v));
  const put = (k, v) => { if (v !== undefined && v !== null && v !== "") out[k] = v; };
  put("brand_name", main.brand_name);
  put("type", main.material_type);
  put("abbreviation", main.material_abbreviation);
  put("color_rgba", main.primary_color);
  put("diameter_um", int(num("filament_diameter") === undefined ? undefined : num("filament_diameter") * 1000));
  put("density", num("density"));
  for (const [field, key] of FROM_MATERIAL) {
    if (field.endsWith("temperature")) put(key, int(num(field)));
  }
  put("drying_time_min", int(num("drying_time")));
  for (const k of ["min_nozzle_diameter", "transmission_distance", "hardness_shore_a", "hardness_shore_d"]) put(k, num(k));
  put("ral_code", main.primary_color_ral);
  const second = [0, 1, 2, 3, 4].map((i) => main[`secondary_color_${i}`]).filter((c) => typeof c === "string");
  if (second.length) out.secondary_colors = second;
  for (const k of ["certifications", "tags"]) {
    const list = Array.isArray(main[k]) ? main[k].filter((x) => typeof x === "string") : [];
    if (list.length) out[k] = list;
  }
  return out;
}

// The line a spool's notes name its tag by.
function tagNote(key) {
  const uid = chipUid();
  const uuid = key.startsWith("uid-") ? undefined : key;
  return `NFC-Tag: ${[uid ?? (uuid ? undefined : key.slice(4)), uuid].filter(Boolean).join(" · ")}`;
}

// Links the editor's tag to a spool, keeping its fields; a blank tag must not replace saved ones.
function putLink(key, spoolId, main, aux) {
  const data = main.material_type || main.material_name ? { main, aux, uid: chipUid() } : undefined;
  return linksApi("PUT", `/links/${key}`, { body: { spool_id: spoolId, tag: data } });
}

// After a read or a write: a linked spool keeps what its tag holds now.
async function matKeep() {
  const { main, aux, key, link } = matState();
  if (!mat.linked || !key || !link) return;
  try {
    await putLink(key, link.spool_id, main, aux);
    await loadMaterials();
  } catch (e) { matFail(e); }
}

async function addSpool() {
  const { main, aux, key, remaining } = matState();
  if (!key) return void toast(t("matNoKey"), true);
  try {
    let uuid = typeof main.material_uuid === "string" ? main.material_uuid : "";
    if (!uuid) uuid = (await api("/api/uuids", { body: { main, aux } })).uuids.material_uuid || "";
    let custom = false;
    try {
      if (!uuid) throw new Error("no uuid");
      await materials("GET", `/materials/${uuid}`);
    } catch (e) {
      // Not in the catalogue: keep the tag's material as a custom material.
      uuid = (await materials("POST", "/custom-materials", { body: customMaterial(main) })).uuid;
      custom = true;
    }
    const full = fullWeight(main);
    const draft = { material_uuid: uuid, quantity: 1, notes: tagNote(key) };
    if (!custom && typeof main.package_uuid === "string") draft.package_uuid = main.package_uuid;
    if (full !== undefined) draft.full_weight_g = full;
    if (typeof main.empty_container_weight === "number") draft.empty_weight_g = main.empty_container_weight;
    if (typeof main.actual_full_length === "number") draft.length_mm = Math.round(main.actual_full_length);
    if (remaining !== undefined) draft.remaining_weight_g = Math.max(0, remaining);
    const id = (await materials("POST", "/spools", { body: draft })).ids[0];
    if (id === undefined) return undefined;
    await putLink(key, id, main, aux);
    toast(t("matAdded", { id }));
    await loadMaterials();
    return id;
  } catch (e) { matFail(e); }
}

async function linkTo() {
  const { main, aux, key } = matState();
  if (!key || !mat.pick) return toast(t("matNoKey"), true);
  try {
    const id = Number(mat.pick);
    await putLink(key, id, main, aux);
    const s = mat.spools.find((x) => x.id === id);
    // Materials refuses a change to a spool on a printer; the link holds anyway.
    if (s && !s.tool && !s.notes?.includes(key)) {
      await materials("PATCH", `/spools/${id}`, { body: { notes: [s.notes, tagNote(key)].filter(Boolean).join("\n") } }).catch(() => {});
    }
    await loadMaterials();
  } catch (e) { matFail(e); }
}

async function unlink() {
  const { key } = matState();
  if (!key) return;
  try {
    await linksApi("DELETE", `/links/${key}`);
    await loadMaterials();
  } catch (e) { matFail(e); }
}

// Consumed = full weight - the weight left Materials counts.
function takeWeight(main, aux, spool) {
  const full = fullWeight(main) ?? spool.full_weight_g;
  if (full === undefined || spool.remaining_weight_g === undefined) return false;
  aux.consumed_weight = Math.max(0, Math.round((full - spool.remaining_weight_g) * 10) / 10);
  return true;
}

async function pullRemaining(write) {
  const { main, aux, spool } = matState();
  if (!spool || !takeWeight(main, aux, spool)) return toast(t("matPullNone"), true);
  setEditor(main, aux);
  if (write) await writeTag();
  else toast(t("matPulled", { weight: grams(spool.remaining_weight_g) }));
}

async function syncRemaining() {
  const { link, remaining } = matState();
  if (!link || remaining === undefined) return;
  try {
    await materials("PATCH", `/spools/${link.spool_id}`, { body: { remaining_weight_g: Math.max(0, remaining) } });
    toast(t("matSynced"));
    await loadMaterials();
  } catch (e) { matFail(e); }
}

// Loads a spool picked in the list: its saved tag, or else what Materials knows of it,
// ready to write. Works without a tag.
async function fillFromSpool(id) {
  const s = mat.spools.find((x) => x.id === id);
  if (!s) return;
  const [key, saved] = Object.entries(mat.links)
    .filter(([, l]) => l.spool_id === s.id)
    .sort(([, x], [, y]) => y.updated.localeCompare(x.updated))[0] || [];
  const keyUid = key?.startsWith("uid-") ? key.slice(4).toUpperCase() : undefined;
  const before = matState();
  // A tag just read and linked to no spool yet stays the one to write and link;
  // otherwise the editor moves to the spool's own tag.
  const inHand = tag?.source === "tag" && !before.link;
  const instance = inHand ? before.main.instance_uuid : saved?.tag?.main.instance_uuid ?? (keyUid ? undefined : key);
  if (!inHand) {
    try {
      showTag((await api("/api/new", { body: { uid: saved?.tag?.uid || keyUid || "" } })).tag);
    } catch (e) { return matFail(e); }
  }
  let main = { material_class: "FFF" };
  let aux = {};
  if (saved?.tag) {
    main = structuredClone(saved.tag.main);
    aux = structuredClone(saved.tag.aux || {});
  } else {
    const put = (k, v) => { if (v !== undefined && v !== null && v !== "" && fieldOf(k)) main[k] = v; };
    put("material_class", s.class || "FFF");
    put("material_type", s.type);
    put("material_name", s.material_name);
    put("brand_name", s.brand_name);
    if (s.color_rgba) {
      const c = s.color_rgba.replace(/^#?/, "#").toLowerCase();
      put("primary_color", c.length === 7 ? `${c}ff` : c);
    }
    put("density", s.density);
    if (s.diameter_um) put("filament_diameter", s.diameter_um / 1000);
    put("actual_netto_full_weight", s.full_weight_g);
    put("empty_container_weight", s.empty_weight_g);
    put("actual_full_length", s.length_mm);
    if (/^[0-9a-f-]{36}$/i.test(s.material_uuid)) put("material_uuid", s.material_uuid);
    if (s.package_uuid && /^[0-9a-f-]{36}$/i.test(s.package_uuid)) put("package_uuid", s.package_uuid);
  }
  if (instance) main.instance_uuid = instance;
  else delete main.instance_uuid;
  takeWeight(main, aux, s);
  setEditor(main, aux);
  mat.pick = String(s.id);
  matRender();
  toast(t("matFilled", { id: s.id }));
}

// Puts the spool on the chosen slot, then moves on to the next free one.
async function assignTo(spoolId) {
  const { printer, slot, tools } = mat;
  const at = tools.findIndex((x) => x.id === slot);
  if (spoolId === undefined || !printer || at < 0) return;
  try {
    await materials("PUT", `/printers/${printer}/tools/${slot}`, { body: { spool_id: spoolId } });
    toast(t("slotDone", { id: spoolId, slot: toolLabel(tools[at]), printer: mat.printers.find((p) => p.id === printer)?.name || "" }));
    mat.slot = tools.slice(at + 1).find((x) => !x.assign)?.id || "";
    await loadMaterials();
  } catch (e) { matFail(e); }
}

function matInit() {
  $("#mat-add").onclick = () => addSpool();
  $("#mat-link").onclick = linkTo;
  $("#mat-unlink").onclick = unlink;
  $("#mat-sync").onclick = syncRemaining;
  $("#mat-pull").onclick = () => pullRemaining(false);
  $("#mat-pull-write").onclick = () => pullRemaining(true);
  $("#mat-spool").onchange = (e) => {
    mat.pick = e.target.value;
    if (mat.pick) fillFromSpool(Number(mat.pick));
    else matRender();
  };
  $("#slot-printer").onchange = (e) => {
    mat.printer = e.target.value;
    mat.slot = "";
    try { localStorage.setItem("opt-printer", mat.printer); } catch (err) { /* private mode */ }
    loadTools();
  };
  $("#slot-tool").onchange = (e) => { mat.slot = e.target.value; matRender(); };
  $("#slot-assign").onclick = () => assignTo(matState().link?.spool_id ?? (mat.pick ? Number(mat.pick) : undefined));
  $("#slot-add-assign").onclick = async () => assignTo(await addSpool());
  $("#form").addEventListener("change", (e) => {
    const field = e.target.closest(".f");
    // "change" comes before the focus moves on (Tab): act after it has.
    if (field) setTimeout(() => edited(field.dataset.name));
  });
  // Spools and slots change in Connect too: look again when the window is used again.
  window.addEventListener("focus", () => loadMaterials());
}
