"use strict";

// ------------------------------------------------------------------ i18n --
// UI language: "en" (default) or "de", stored in localStorage and sent to the
// server as header X-Lang so its error/status texts match.
const LANGS = ["en", "de"];
let lang = (() => {
  try { const l = localStorage.getItem("opt-lang"); return LANGS.includes(l) ? l : "en"; } catch (e) { return "en"; }
})();

const STR = {
  en: {
    appSub: "Flipper Zero as NFC reader/writer for Prusa filament tags",
    language: "Language",
    notConnected: "Not connected",
    connectedVia: "Connected · {t}",
    connection: "Connection",
    bridge: "Prusa Connect bridge",
    bridgeHint: "Link to a Prusa Connect server with the OpenPrintTag extension. The Flipper then does not have to be at the printer: Connect can use this Flipper, and tags go both ways.",
    bridgeUrl: "Module address",
    bridgeToken: "API token (operate)",
    bridgeKey: "Bridge key (set in the module's options)",
    bridgeShare: "Keep in sync with Connect (share the Flipper, send tags automatically)",
    bridgeLink: "Link",
    bridgeServer: "Server",
    bridgeState: "State",
    bridgeLinkedOnly: "linked",
    bridgeSharing: "Connect uses this Flipper",
    bridgeInsecure: "The address is not https: the token travels unencrypted. Use it only in a network you trust.",
    bridgeTrust: "Connect uses its own certificate. Trust this certificate? Compare the fingerprint with the one of your Connect server first.",
    bridgeTrustYes: "Trust this certificate",
    bridgeStart: "Let Connect use this Flipper",
    bridgeStop: "Stop sharing the Flipper",
    bridgePush: "Send tag to Connect",
    bridgePull: "Get tag from Connect",
    bridgeUnlink: "Unlink",
    bridgeLinked: "Linked to Connect",
    bridgeSent: "Tag sent to Connect",
    bridgeGot: "Tag taken from Connect",
    comPort: "COM port",
    reloadPorts: "Reload ports",
    device: "Device",
    scanFirst: "– scan first –",
    scan: "Scan",
    scanning: "Scanning…",
    reconnect: "Reconnect to {name}",
    autoConnect: "Connect automatically",
    "matTitle": "Materials",
    "matMissing": "The Materials module is not available. Install or enable it to link tags to spools.",
    "matLinked": "Linked to spool #{id}",
    "matNotLinked": "This tag is not linked to a spool.",
    "matAdd": "Add as spool",
    "matLink": "Link",
    "matUnlink": "Unlink",
    "matSync": "Tag → Materials: update remaining weight",
    "matPick": "Choose a spool…",
    "matAdded": "Spool #{id} added and linked",
    "matSynced": "Remaining weight updated",
    "matFilled": "Editor filled from spool #{id}. Write it to a tag.",
    "matNoKey": "Read or write a tag first to link it.",
    "matCompare": "Tag {tag} g · Materials {materials} g",
    "matPlace": "On {place}",
    "matPull": "Materials → tag: take weight left into the editor",
    "matPullWrite": "Materials → tag: take weight left and write the tag",
    "matPulled": "Weight left of {weight} g taken from Materials. Now write the tag.",
    "matPullNone": "The full weight of the spool or the weight left is missing.",
    "matPicked": "Material \"{name}\" taken from Materials: values filled in.",
    "slotTitle": "On the printer",
    "slotPick": "Pick a slot…",
    "slotSlot": "Slot",
    "slotTool": "Tool",
    "slotAssign": "Put spool on slot",
    "slotAddAssign": "Add as spool and put on slot",
    "slotDone": "Spool #{id} is on {slot} of {printer}.",
    "slot_printing": "printing",
    "slot_busy": "busy",
    "slot_reported-loaded": "filament loaded",
    "slot_reported-empty": "empty",
    "slot_nfc": "read from its own tag",
    "slot_load-interrupted": "load interrupted",
    "srcSpool": "Spool in Materials",
    bleHint: "Pair once: Windows Settings → Bluetooth & devices → Add device → choose the Flipper and enter the PIN the Flipper shows. Then scan and connect here.",
    advanced: "Advanced",
    appPath: "App path on the Flipper",
    connect: "Connect",
    connecting: "Connecting…",
    disconnect: "Disconnect",
    tag: "Tag",
    readTag: "Read tag",
    writeTag: "Write to tag",
    sameTag: "Only write to the same tag (UID check)",
    newData: "New empty data",
    loadFile: "Load file (.bin / .nfc)",
    exportBin: "Export .bin",
    exportJson: "Export .json",
    memory: "Memory",
    source: "Source",
    size: "Size",
    meterMain: "Material (main)",
    meterAux: "Usage (aux)",
    emptyTitle: "No data loaded",
    emptyText: "Connect the Flipper and read a tag, load a file or start with “New empty data”.",
    step1: "Install the app <code>openprinttag.fap</code> on the Flipper (<a href=\"https://fynnoverse.github.io/openprinttag-flipper/\" target=\"_blank\">web installer</a>).",
    step2: "Leave the Flipper in the main menu, close qFlipper.",
    step3: "Connect on the left, then click “Read tag” and hold the tag to the back of the Flipper.",
    remaining: "Remaining",
    ovTitle: "Hold the tag to the Flipper",
    ovText: "Hold the tag flat against the back of the Flipper.",
    cancel: "Cancel",
    error: "Error",
    noPort: "– no port found –",
    nothingFound: "– nothing found –",
    connectedToast: "Connected via {t}",
    readOk: "Tag read",
    readNoData: "Tag read – no OpenPrintTag data (empty?)",
    confirmUuid: "The instance UUID belongs to the tag that was read. When copying to another tag it should be removed.\n\nWrite with this UUID anyway?",
    holdSame: "Hold the same tag (UID {uid}) to the Flipper.",
    holdTarget: "Hold the target tag against the back of the Flipper.",
    rejectNoData: "No tag data on the PC. Read or load a tag first.",
    rejectBusy: "PC is busy. Try again.",
    written: "Written",
    writeFailed: "Write failed:\n{e}",
    confirmDiscard: "Discard current data?",
    fileLoaded: "{name} loaded",
    fileNoData: "{name}: no OpenPrintTag data",
    srcTag: "Tag (read)",
    srcFile: "File",
    srcNew: "New",
    sizeBytes: "{size} bytes ({n} × {bs})",
    sizeDefault: "SLIX2 default (formatted when writing)",
    noOptData: "No OpenPrintTag data: {d}",
    reformat: "{e} – the tag will be formatted when writing.",
    noRegion: "no region",
    regionBytes: "{used} / {size} bytes",
    g_material: "Material",
    g_color: "Color",
    g_props: "Properties",
    g_weight: "Weight & length",
    g_temps: "Temperatures",
    g_spool: "Spool",
    g_origin: "Origin & dates",
    g_ids: "Identifiers",
    g_resin: "Resin (SLA)",
    g_more: "More",
    g_aux: "Usage & storage (aux)",
    unknownFields: "Unknown fields (kept)",
    typeDefaults: "Apply type defaults",
    typeDefaultsTip: "Fills empty fields with Prusa's default values for the material type",
    computeUuids: "Compute UUIDs",
    required: "Required",
    recommended: "recommended",
    unknownSuffix: "(unknown)",
    clear: "Clear",
    filter: "Filter…",
    unknownValue: "Unknown value (kept)",
    maxEntries: "At most {n} entries",
    selected: "{n}/{max} selected",
    recommendedEmpty: "Recommended but empty: {list}",
    noName: "(no name)",
    noTypeDefaults: "No material type with default values selected",
    defaultsApplied: "{n} default values applied",
    allSet: "All fields were already set",
    uuidsFilled: "{n} UUID(s) filled in",
    noEmptyUuids: "No empty UUID fields (or brand/name missing)",
    schemaFailed: "Could not load the schema: {e}",
  },
  de: {
    appSub: "Flipper Zero als NFC-Leser/-Schreiber für Prusa-Filamenttags",
    language: "Sprache",
    notConnected: "Nicht verbunden",
    connectedVia: "Verbunden · {t}",
    connection: "Verbindung",
    bridge: "Prusa-Connect-Bridge",
    bridgeHint: "Mit einem Prusa-Connect-Server mit der OpenPrintTag-Erweiterung verbinden. Der Flipper muss dann nicht am Drucker sein: Connect kann diesen Flipper nutzen, und Tags gehen in beide Richtungen.",
    bridgeUrl: "Modul-Adresse",
    bridgeToken: "API-Token (operate)",
    bridgeKey: "Bridge-Schlüssel (in den Modul-Optionen gesetzt)",
    bridgeShare: "Mit Connect synchron halten (Flipper teilen, Tags automatisch senden)",
    bridgeLink: "Verbinden",
    bridgeServer: "Server",
    bridgeState: "Status",
    bridgeLinkedOnly: "verbunden",
    bridgeSharing: "Connect nutzt diesen Flipper",
    bridgeInsecure: "Die Adresse ist nicht https: Das Token wird unverschlüsselt übertragen. Nur in einem vertrauenswürdigen Netz verwenden.",
    bridgeTrust: "Connect nutzt ein eigenes Zertifikat. Diesem Zertifikat vertrauen? Vergleiche vorher den Fingerabdruck mit dem deines Connect-Servers.",
    bridgeTrustYes: "Diesem Zertifikat vertrauen",
    bridgeStart: "Connect diesen Flipper nutzen lassen",
    bridgeStop: "Flipper nicht mehr teilen",
    bridgePush: "Tag an Connect senden",
    bridgePull: "Tag von Connect holen",
    bridgeUnlink: "Trennen",
    bridgeLinked: "Mit Connect verbunden",
    bridgeSent: "Tag an Connect gesendet",
    bridgeGot: "Tag von Connect übernommen",
    comPort: "COM-Port",
    reloadPorts: "Ports neu laden",
    device: "Gerät",
    scanFirst: "– erst suchen –",
    scan: "Suchen",
    scanning: "Suche…",
    reconnect: "Erneut mit {name} verbinden",
    autoConnect: "Automatisch verbinden",
    "matTitle": "Materials",
    "matMissing": "Das Materials-Modul ist nicht verfügbar. Installiere oder aktiviere es, um Tags mit Spulen zu verknüpfen.",
    "matLinked": "Verknüpft mit Spule #{id}",
    "matNotLinked": "Dieser Tag ist mit keiner Spule verknüpft.",
    "matAdd": "Als Spule anlegen",
    "matLink": "Verknüpfen",
    "matUnlink": "Verknüpfung lösen",
    "matSync": "Tag → Materials: Restgewicht übertragen",
    "matPick": "Spule wählen…",
    "matAdded": "Spule #{id} angelegt und verknüpft",
    "matSynced": "Restgewicht aktualisiert",
    "matFilled": "Editor aus Spule #{id} gefüllt. Jetzt auf einen Tag schreiben.",
    "matNoKey": "Erst einen Tag lesen oder schreiben, um ihn zu verknüpfen.",
    "matCompare": "Tag {tag} g · Materials {materials} g",
    "matPlace": "Liegt auf {place}",
    "matPull": "Materials → Tag: Restgewicht in den Editor übernehmen",
    "matPullWrite": "Materials → Tag: Restgewicht übernehmen und Tag schreiben",
    "matPulled": "Restgewicht {weight} g aus Materials übernommen. Jetzt den Tag schreiben.",
    "matPullNone": "Das Vollgewicht oder das Restgewicht der Spule fehlt.",
    "matPicked": "Material „{name}“ aus Materials übernommen: Werte eingetragen.",
    "slotTitle": "Am Drucker",
    "slotPick": "Slot wählen…",
    "slotSlot": "Slot",
    "slotTool": "Werkzeug",
    "slotAssign": "Spule auf Slot legen",
    "slotAddAssign": "Als Spule anlegen und auf Slot legen",
    "slotDone": "Spule #{id} liegt auf {slot} von {printer}.",
    "slot_printing": "druckt gerade",
    "slot_busy": "beschäftigt",
    "slot_reported-loaded": "Filament geladen",
    "slot_reported-empty": "leer",
    "slot_nfc": "vom eigenen Tag gelesen",
    "slot_load-interrupted": "Laden unterbrochen",
    "srcSpool": "Spule in Materials",
    bleHint: "Einmalig koppeln: Windows-Einstellungen → Bluetooth und Geräte → Gerät hinzufügen → Flipper wählen und die PIN eingeben, die der Flipper zeigt. Danach hier suchen und verbinden.",
    advanced: "Erweitert",
    appPath: "App-Pfad auf dem Flipper",
    connect: "Verbinden",
    connecting: "Verbinde…",
    disconnect: "Trennen",
    tag: "Tag",
    readTag: "Tag lesen",
    writeTag: "Auf Tag schreiben",
    sameTag: "Nur auf denselben Tag schreiben (UID-Prüfung)",
    newData: "Neue leere Daten",
    loadFile: "Datei laden (.bin / .nfc)",
    exportBin: "Export .bin",
    exportJson: "Export .json",
    memory: "Speicher",
    source: "Quelle",
    size: "Größe",
    meterMain: "Material (main)",
    meterAux: "Verbrauch (aux)",
    emptyTitle: "Keine Daten geladen",
    emptyText: "Verbinde den Flipper und lies einen Tag, lade eine Datei oder starte mit „Neue leere Daten“.",
    step1: "App <code>openprinttag.fap</code> auf dem Flipper installieren (<a href=\"https://fynnoverse.github.io/openprinttag-flipper/\" target=\"_blank\">Web-Installer</a>).",
    step2: "Flipper im Hauptmenü lassen, qFlipper schließen.",
    step3: "Links verbinden, dann „Tag lesen“ und den Tag an die Rückseite des Flippers halten.",
    remaining: "Rest",
    ovTitle: "Tag an den Flipper halten",
    ovText: "Den Tag flach an die Rückseite des Flippers halten.",
    cancel: "Abbrechen",
    error: "Fehler",
    noPort: "– kein Port gefunden –",
    nothingFound: "– nichts gefunden –",
    connectedToast: "Verbunden über {t}",
    readOk: "Tag gelesen",
    readNoData: "Tag gelesen – keine OpenPrintTag-Daten (leer?)",
    confirmUuid: "Die Instance UUID gehört zum gelesenen Tag. Beim Kopieren auf einen anderen Tag sollte sie entfernt werden.\n\nTrotzdem mit dieser UUID schreiben?",
    holdSame: "Denselben Tag (UID {uid}) an den Flipper halten.",
    holdTarget: "Den Ziel-Tag an die Rückseite des Flippers halten.",
    rejectNoData: "Keine Tag-Daten am PC. Erst Tag lesen oder laden.",
    rejectBusy: "PC ist beschaeftigt. Nochmal versuchen.",
    written: "Geschrieben",
    writeFailed: "Schreiben fehlgeschlagen:\n{e}",
    confirmDiscard: "Aktuelle Daten verwerfen?",
    fileLoaded: "{name} geladen",
    fileNoData: "{name}: keine OpenPrintTag-Daten",
    srcTag: "Tag (gelesen)",
    srcFile: "Datei",
    srcNew: "Neu",
    sizeBytes: "{size} Byte ({n} × {bs})",
    sizeDefault: "SLIX2-Standard (wird beim Schreiben formatiert)",
    noOptData: "Keine OpenPrintTag-Daten: {d}",
    reformat: "{e} – beim Schreiben wird der Tag neu formatiert.",
    noRegion: "kein Bereich",
    regionBytes: "{used} / {size} Byte",
    g_material: "Material",
    g_color: "Farbe",
    g_props: "Eigenschaften",
    g_weight: "Gewicht & Länge",
    g_temps: "Temperaturen",
    g_spool: "Spule",
    g_origin: "Herkunft & Daten",
    g_ids: "Kennungen",
    g_resin: "Resin (SLA)",
    g_more: "Weitere",
    g_aux: "Verbrauch & Lager (aux)",
    unknownFields: "Unbekannte Felder (bleiben erhalten)",
    typeDefaults: "Standardwerte des Typs übernehmen",
    typeDefaultsTip: "Füllt leere Felder mit den Prusa-Standardwerten des Materialtyps",
    computeUuids: "UUIDs berechnen",
    required: "Pflichtfeld",
    recommended: "empfohlen",
    unknownSuffix: "(unbekannt)",
    clear: "Leeren",
    filter: "Filtern…",
    unknownValue: "Unbekannter Wert (bleibt erhalten)",
    maxEntries: "Maximal {n} Einträge",
    selected: "{n}/{max} gewählt",
    recommendedEmpty: "Empfohlen, aber leer: {list}",
    noName: "(ohne Namen)",
    noTypeDefaults: "Kein Materialtyp mit Standardwerten gewählt",
    defaultsApplied: "{n} Standardwerte übernommen",
    allSet: "Alle Felder waren schon gesetzt",
    uuidsFilled: "{n} UUID(s) eingetragen",
    noEmptyUuids: "Keine leeren UUID-Felder (oder Marke/Name fehlen)",
    schemaFailed: "Schema konnte nicht geladen werden: {e}",
  },
};

function t(key, params = {}) {
  const s = (STR[lang] && STR[lang][key]) ?? STR.en[key] ?? key;
  return s.replace(/\{(\w+)\}/g, (m, k) => (k in params ? String(params[k]) : m));
}

// ---------------------------------------------------------------- labels --
const LABELS = {
  en: {
    material_class: "Material class", material_type: "Material type", material_name: "Material name",
    brand_name: "Brand", material_abbreviation: "Abbreviation", primary_color: "Primary color",
    secondary_color_0: "Secondary color 1", secondary_color_1: "Secondary color 2", secondary_color_2: "Secondary color 3",
    secondary_color_3: "Secondary color 4", secondary_color_4: "Secondary color 5", primary_color_lab: "Primary color (CIELAB)",
    primary_color_ral: "RAL code", transmission_distance: "Transmission distance (HueForge)", tags: "Properties",
    nominal_netto_full_weight: "Net weight (nominal)", actual_netto_full_weight: "Net weight (actual)",
    empty_container_weight: "Empty spool weight", nominal_full_length: "Length (nominal)", actual_full_length: "Length (actual)",
    density: "Density", filament_diameter: "Filament diameter", min_nozzle_diameter: "Min. nozzle diameter",
    min_print_temperature: "Print temp. min", max_print_temperature: "Print temp. max", preheat_temperature: "Preheat temperature",
    min_bed_temperature: "Bed temp. min", max_bed_temperature: "Bed temp. max", min_chamber_temperature: "Chamber temp. min",
    max_chamber_temperature: "Chamber temp. max", chamber_temperature: "Chamber temperature", drying_temperature: "Drying temperature",
    drying_time: "Drying time", hardness_shore_a: "Hardness Shore A", hardness_shore_d: "Hardness Shore D",
    container_width: "Spool width", container_outer_diameter: "Spool outer Ø", container_inner_diameter: "Spool inner Ø",
    container_hole_diameter: "Spool hole Ø", manufactured_date: "Manufacturing date", expiration_date: "Expiration date",
    gtin: "GTIN / EAN", country_of_origin: "Country of origin", certifications: "Certifications", write_protection: "Write protection",
    brand_specific_instance_id: "Brand instance ID", brand_specific_package_id: "Brand package ID",
    brand_specific_material_id: "Brand material ID", instance_uuid: "Instance UUID", package_uuid: "Package UUID",
    material_uuid: "Material UUID", brand_uuid: "Brand UUID", viscosity_18c: "Viscosity 18 °C", viscosity_25c: "Viscosity 25 °C",
    viscosity_40c: "Viscosity 40 °C", viscosity_60c: "Viscosity 60 °C", container_volumetric_capacity: "Container capacity",
    cure_wavelength: "Cure wavelength",
    consumed_weight: "Consumed weight", workgroup: "Workgroup", general_purpose_range_user: "General-purpose range (user)",
    last_stir_time: "Last stirred", storage_location: "Storage location", purchase_time: "Purchase date",
    purchase_price: "Purchase price", purchase_currency: "Currency",
  },
  de: {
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
  },
};
// [group key (STR "g_<key>"), field names]
const GROUPS = [
  ["material", ["material_class", "material_type", "material_name", "brand_name", "material_abbreviation"]],
  ["color", ["primary_color", "primary_color_ral", "primary_color_lab", "transmission_distance",
    "secondary_color_0", "secondary_color_1", "secondary_color_2", "secondary_color_3", "secondary_color_4"]],
  ["props", ["tags"]],
  ["weight", ["nominal_netto_full_weight", "actual_netto_full_weight", "empty_container_weight",
    "nominal_full_length", "actual_full_length", "density", "filament_diameter", "min_nozzle_diameter"]],
  ["temps", ["min_print_temperature", "max_print_temperature", "preheat_temperature", "min_bed_temperature",
    "max_bed_temperature", "min_chamber_temperature", "max_chamber_temperature", "chamber_temperature",
    "drying_temperature", "drying_time", "hardness_shore_a", "hardness_shore_d"]],
  ["spool", ["container_width", "container_outer_diameter", "container_inner_diameter", "container_hole_diameter"]],
  ["origin", ["manufactured_date", "expiration_date", "gtin", "country_of_origin", "certifications", "write_protection"]],
  ["ids", ["brand_specific_instance_id", "brand_specific_package_id", "brand_specific_material_id",
    "brand_uuid", "material_uuid", "package_uuid", "instance_uuid"]],
  ["resin", ["viscosity_18c", "viscosity_25c", "viscosity_40c", "viscosity_60c", "container_volumetric_capacity", "cure_wavelength"]],
];
const UNITS = { "degree_celsius": "°C", "C": "°C" };

// ----------------------------------------------------------------- state --
let schema = null;
let tag = null;          // last tag info from server
let connected = false;
let connecting = false;
let transportName = null;
let lastRegions = null;
let renderMsgs = () => [];  // current editor messages, rebuilt on language change
let renderOverlay = null;   // current overlay texts, rebuilt on language change
let mode = "usb";

// The last device is kept between starts, so connecting again takes one click.
const LAST_KEY = "opt-last-device";
function lastDevice() {
  try { return JSON.parse(localStorage.getItem(LAST_KEY)) || {}; } catch (e) { return {}; }
}
function rememberDevice(d) {
  try { localStorage.setItem(LAST_KEY, JSON.stringify({ ...lastDevice(), ...d })); } catch (e) { /* private mode */ }
}
const $ = (s) => document.querySelector(s);

async function api(path, opts = {}) {
  const init = { method: opts.method || (opts.body !== undefined ? "POST" : "GET"), headers: { "X-Lang": lang } };
  if (opts.body !== undefined) {
    if (opts.raw) { init.body = opts.body; init.headers["Content-Type"] = "application/octet-stream"; }
    else { init.body = JSON.stringify(opts.body); init.headers["Content-Type"] = "application/json"; }
  }
  const r = await fetch(path, init);
  if (opts.download) {
    if (!r.ok) throw new Error((await r.json()).error || r.statusText);
    return r.blob();
  }
  const j = await r.json();
  if (!j.ok) throw Object.assign(new Error(j.error || t("error")), { fingerprint: j.fingerprint });
  return j;
}

function toast(text, bad = false) {
  const el = $("#toast");
  el.textContent = text;
  el.className = "show" + (bad ? " bad" : "");
  clearTimeout(toast._t);
  toast._t = setTimeout(() => (el.className = ""), bad ? 6000 : 3000);
}

function labelFor(name) { return LABELS[lang][name] || LABELS.en[name] || name.replace(/_/g, " "); }
function label(f) { return labelFor(f.name); }
function unit(f) { return f.unit ? (UNITS[f.unit] || f.unit) : ""; }

// Set an element's text from a STR key and remember the key for language changes.
function setT(el, key, params) {
  el.dataset.i18n = key;
  if (params) el.dataset.i18nParams = JSON.stringify(params); else delete el.dataset.i18nParams;
  el.textContent = t(key, params);
}

// Static texts: data-i18n (text), data-i18n-html (trusted markup from STR), data-i18n-title, data-i18n-placeholder.
function applyStatic() {
  document.querySelectorAll("[data-i18n]").forEach((el) => {
    el.textContent = t(el.dataset.i18n, el.dataset.i18nParams ? JSON.parse(el.dataset.i18nParams) : {});
  });
  document.querySelectorAll("[data-i18n-html]").forEach((el) => (el.innerHTML = t(el.dataset.i18nHtml)));
  document.querySelectorAll("[data-i18n-title]").forEach((el) => (el.title = t(el.dataset.i18nTitle)));
  document.querySelectorAll("[data-i18n-placeholder]").forEach((el) => (el.placeholder = t(el.dataset.i18nPlaceholder)));
}

function setLang(l) {
  if (!LANGS.includes(l)) l = "en";
  lang = l;
  try { localStorage.setItem("opt-lang", l); } catch (e) { /* private mode */ }
  document.documentElement.lang = l;
  document.querySelectorAll(".lang-btn").forEach((b) => {
    b.classList.toggle("active", b.dataset.lang === l);
    b.setAttribute("aria-pressed", String(b.dataset.lang === l));
  });
  applyStatic();
  setConnected(connected, transportName);
  matRender();
  if (renderOverlay && !$("#overlay").hidden) renderOverlay();
  if (tag && schema) {
    // re-render the editor in the new language, keeping the current (unsaved) values
    const cur = collect();
    buildForm(cur.main, cur.aux, tag.decoded);
    renderInfo();
    updateRegions(lastRegions);
    updateSummary();
    showMessages(renderMsgs());
  }
}


// ----------------------------------------------------------- connection --
function setMode(m) {
  mode = m;
  document.querySelectorAll(".seg-btn").forEach((b) => b.classList.toggle("active", b.dataset.mode === m));
  $("#usb-box").hidden = m !== "usb";
  $("#ble-box").hidden = m !== "ble";
  rememberDevice({ mode: m });
}

// The device of the last successful connect (older data only knows the selected mode).
function lastConnected() {
  const d = lastDevice();
  const m = d.used || d.mode;
  if (m === "ble" && d.address) return { mode: m, id: d.address, name: d.label || d.address };
  if (m === "usb" && d.port) return { mode: m, id: d.port, name: d.port };
  return null;
}

function showReconnect() {
  const btn = $("#reconnect");
  const last = lastConnected();
  btn.hidden = connected || !last;
  btn.disabled = connecting;
  if (last) btn.textContent = t("reconnect", { name: last.name });
}

async function reconnect() {
  const last = lastConnected();
  if (!last || connecting) return;
  setMode(last.mode);
  if (last.mode === "usb") await loadPorts();
  const sel = last.mode === "usb" ? $("#port") : $("#ble-dev");
  if (![...sel.options].some((o) => o.value === last.id)) {
    if (last.mode === "usb") return toast(t("noPort"), true);
    bleOption(last.id, last.name, sel);
  }
  sel.value = last.id;
  await connect();
}

// The remembered Bluetooth device stands in the list before any scan.
function bleOption(address, label, sel) {
  const o = document.createElement("option");
  o.value = address;
  o.textContent = label;
  sel.appendChild(o);
  return o;
}

async function loadPorts() {
  const sel = $("#port");
  try {
    const { ports } = await api("/api/ports");
    sel.innerHTML = "";
    if (!ports.length) { const o = document.createElement("option"); o.value = ""; setT(o, "noPort"); sel.appendChild(o); }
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
  btn.disabled = true; setT(btn, "scanning");
  try {
    const { devices } = await api("/api/ble/scan");
    const sel = $("#ble-dev");
    const last = lastDevice();
    sel.innerHTML = "";
    if (!devices.length && !last.address) { const o = document.createElement("option"); o.value = ""; setT(o, "nothingFound"); sel.appendChild(o); }
    for (const d of devices) bleOption(d.address, `${d.name}${d.flipper ? " ★" : ""} (${d.rssi ?? "?"} dBm)`, sel);
    // The last device stays selectable when the scan did not see it, and is preselected when it did.
    if (last.address && ![...sel.options].some((o) => o.value === last.address)) bleOption(last.address, last.label || last.address, sel);
    if (last.address) sel.value = last.address;
  } catch (e) { toast(e.message, true); }
  btn.disabled = false; setT(btn, "scan");
}

async function connect() {
  const btn = $("#connect");
  connecting = true;
  btn.disabled = true; setT(btn, "connecting");
  showReconnect();
  try {
    const body = { type: mode, app_path: $("#app-path").value.trim() };
    if (mode === "usb") body.port = $("#port").value; else body.address = $("#ble-dev").value;
    const r = await api("/api/connect", { body });
    toast(t("connectedToast", { t: r.transport }));
    const sel = mode === "usb" ? $("#port") : $("#ble-dev");
    rememberDevice(mode === "usb" ? { mode, used: mode, port: sel.value }
      : { mode, used: mode, address: sel.value, label: (sel.selectedOptions[0]?.textContent || sel.value).replace(/ \(.*dBm\)$/, "").replace(/ ★$/, "") });
  } catch (e) { toast(e.message, true); }
  connecting = false;
  setT(btn, "connect");
  await refreshStatus();
}

async function disconnect() {
  try { await api("/api/disconnect", { body: {} }); } catch (e) { toast(e.message, true); }
  await refreshStatus();
}

function setConnected(c, transport) {
  connected = c;
  transportName = transport || null;
  const chip = $("#conn-chip");
  chip.className = "chip " + (c ? "on" : "off");
  chip.textContent = c ? t("connectedVia", { t: transport }) : t("notConnected");
  $("#connect").disabled = c || connecting;
  showReconnect();
  $("#disconnect").disabled = !c;
  $("#read").disabled = !c;
  $("#write").disabled = !c || !tag;
}

// ---------------------------------------------------------------- bridge --
let bridgeInfo = null;

function renderBridge(b) {
  bridgeInfo = b || null;
  const linked = !!(b && b.linked);
  matBridge(b);
  $("#bridge-form").hidden = linked;
  $("#bridge-on").hidden = !linked;
  if (!linked) return;
  let host = b.url;
  try { host = new URL(b.url).host; } catch (e) { /* show as is */ }
  $("#bridge-host").textContent = host;
  setT($("#bridge-state"), b.sharing ? "bridgeSharing" : "bridgeLinkedOnly");
  $("#bridge-warn").hidden = !b.insecure;
  $("#bridge-err").hidden = !b.error;
  $("#bridge-err").textContent = b.error || "";
  const toggle = $("#bridge-toggle");
  setT(toggle, b.sharing ? "bridgeStop" : "bridgeStart");
  toggle.disabled = !b.sharing && !connected;
  $("#bridge-push").disabled = !tag;
}

async function bridgeCall(path, body, okText) {
  try {
    const r = await api(path, { body: body || {} });
    renderBridge(r.bridge);
    if (okText) toast(t(okText));
    return r;
  } catch (e) { toast(e.message, true); }
}

async function bridgeLink(fingerprint = "") {
  const body = { url: $("#bridge-url").value, token: $("#bridge-token").value, key: $("#bridge-key").value, share: $("#bridge-share").checked, fingerprint };
  try {
    const r = await api("/api/bridge/link", { body });
    renderBridge(r.bridge);
    toast(t("bridgeLinked"));
    $("#bridge-token").value = "";
    $("#bridge-key").value = "";
  } catch (e) {
    // Connect Local brings its own certificate: trust exactly the one it shows, once confirmed.
    if (e.fingerprint && !fingerprint && await askTrust(e.fingerprint)) return bridgeLink(e.fingerprint);
    toast(e.message, true);
  }
}

// A dialog in the page, not confirm(): an app window may suppress the browser's own dialogs.
function askTrust(fingerprint) {
  return new Promise((resolve) => {
    const overlayEl = document.createElement("div");
    overlayEl.className = "trust-overlay";
    overlayEl.setAttribute("role", "dialog");
    overlayEl.setAttribute("aria-modal", "true");
    const box = document.createElement("div");
    box.className = "modal trust";
    const text = document.createElement("p");
    text.textContent = t("bridgeTrust");
    const fp = document.createElement("p");
    fp.className = "mono trust-fp";
    fp.textContent = "SHA-256: " + fingerprint.toUpperCase().replace(/(..)(?!$)/g, "$1:");
    const row = document.createElement("div");
    row.className = "row gap";
    const done = (answer) => { overlayEl.remove(); resolve(answer); };
    const yes = document.createElement("button");
    yes.type = "button"; yes.className = "btn accent"; yes.textContent = t("bridgeTrustYes");
    yes.onclick = () => done(true);
    const no = document.createElement("button");
    no.type = "button"; no.className = "btn"; no.textContent = t("cancel");
    no.onclick = () => done(false);
    row.append(yes, no);
    box.append(text, fp, row);
    overlayEl.append(box);
    document.body.append(overlayEl);
    no.focus();
  });
}

async function bridgePull() {
  const r = await bridgeCall("/api/bridge/pull", {}, "bridgeGot");
  if (r && r.tag) showTag(r.tag);
}

async function refreshStatus() {
  try {
    const s = await api("/api/status");
    setConnected(s.connected, s.transport);
    renderBridge(s.bridge);
    handleFlipperRequest(s.flipper_request);
    return s;
  } catch (e) { setConnected(false); }
}

// ------------------------------------------------------------ tag flows --
// title/text: functions returning the (translated) texts, so they follow language changes
function overlay(show, title, text) {
  $("#overlay").hidden = !show;
  renderOverlay = show ? () => {
    if (title) $("#ov-title").textContent = title();
    if (text) $("#ov-text").textContent = text();
  } : null;
  if (renderOverlay) renderOverlay();
}

async function readTag() {
  overlay(true, () => t("readTag"), () => t("ovText"));
  try {
    const r = await api("/api/read", { body: {} });
    showTag(r.tag);
    toast(r.tag.decoded.ok ? t("readOk") : t("readNoData"));
    await matKeep();
  } catch (e) { toast(e.message, true); }
  overlay(false);
}

// "Read tag" / "Write tag" picked on the Flipper itself (a write was already
// confirmed there). Each request is handled once.
let lastFlipperRequest = 0;
async function handleFlipperRequest(req) {
  if (!req || req.id === lastFlipperRequest) return;
  lastFlipperRequest = req.id;
  const reject = (text) => api("/api/reject", { body: { text } }).catch(() => {});
  if (!$("#overlay").hidden) return reject(t("rejectBusy"));
  if (req.kind === "read") return readTag();
  if (!tag) return reject(t("rejectNoData"));
  return writeTag(true);
}

async function writeTag(confirmedOnFlipper = false) {
  const data = collect();
  const same = $("#same-tag").checked;
  if (!confirmedOnFlipper && !same && data.main.instance_uuid && tag && tag.source === "tag") {
    if (!confirm(t("confirmUuid"))) return;
  }
  const uid = same && tag && tag.uid;
  overlay(true, () => t("writeTag"), () => (uid ? t("holdSame", { uid }) : t("holdTarget")));
  try {
    const r = await api("/api/write", { body: { ...data, same_tag_only: same } });
    showTag(r.tag, true);
    toast(r.message || t("written"));
    await matKeep();
  } catch (e) { toast(t("writeFailed", { e: e.message }), true); }
  overlay(false);
}

async function cancelOp() {
  try { await api("/api/cancel", { body: {} }); } catch (e) { /* ignore */ }
}

async function newData() {
  if (tag && !confirm(t("confirmDiscard"))) return;
  const r = await api("/api/new", { body: {} });
  showTag(r.tag);
}

async function importFile(file) {
  try {
    const buf = await file.arrayBuffer();
    const r = await api("/api/import?name=" + encodeURIComponent(file.name), { body: buf, raw: true });
    showTag(r.tag);
    toast(r.tag.decoded.ok ? t("fileLoaded", { name: file.name }) : t("fileNoData", { name: file.name }));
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
function showTag(info, keepScroll = false) {
  tag = info;
  $("#empty").hidden = true;
  $("#editor").hidden = false;
  $("#info-card").hidden = false;
  $("#export-bin").disabled = false;
  $("#export-json").disabled = false;
  $("#write").disabled = !connected;
  renderInfo();
  const d = info.decoded;
  buildForm(d.ok ? d.main || {} : {}, d.ok ? d.aux || {} : {}, d);
  if (!d.ok) {
    if (!d.main) buildForm({ material_class: "FFF" }, {}, d);
    setMsgs(() => [{ cls: "warn", text: t("reformat", { e: d.error_detail != null ? t("noOptData", { d: d.error_detail }) : d.error }) }]);
  }
  updateRegions(d.regions);
  updateSummary();
  matShown();
  if (!keepScroll) window.scrollTo(0, 0);
}

function renderInfo() {
  if (!tag) return;
  const src = { tag: t("srcTag"), file: t("srcFile"), new: t("srcNew"), spool: t("srcSpool") }[tag.source] || tag.source;
  $("#i-source").textContent = src;
  $("#i-uid").textContent = tag.uid || "–";
  $("#i-size").textContent = tag.size ? t("sizeBytes", { size: tag.size, n: tag.block_count, bs: tag.block_size }) : t("sizeDefault");
}

// fn returns the message list; kept so the messages can be re-rendered in another language
function setMsgs(fn) {
  renderMsgs = fn;
  showMessages(fn());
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
  lastRegions = regions;
  for (const n of ["main", "aux"]) {
    const r = regions && regions[n];
    const bar = $("#bar-" + n), txt = $("#txt-" + n);
    if (!r) { bar.style.width = "0"; txt.textContent = n === "aux" && tag && tag.size ? t("noRegion") : "–"; continue; }
    const pct = Math.min(100, Math.round((100 * r.used_size) / r.size));
    bar.style.width = pct + "%";
    bar.className = pct >= 100 ? "full" : pct > 85 ? "high" : "";
    txt.textContent = t("regionBytes", { used: r.used_size, size: r.size });
  }
}

function fieldDefs(section) { return schema[section]; }

function buildForm(main, aux, decoded) {
  const form = $("#form");
  form.innerHTML = "";
  const byName = Object.fromEntries(fieldDefs("main").map((f) => [f.name, f]));
  const used = new Set();
  for (const [key, names] of GROUPS) {
    const defs = names.map((n) => byName[n]).filter(Boolean);
    defs.forEach((f) => used.add(f.name));
    form.appendChild(group(key, defs, "main", main));
  }
  const rest = fieldDefs("main").filter((f) => !used.has(f.name));
  if (rest.length) form.appendChild(group("more", rest, "main", main));
  form.appendChild(group("aux", fieldDefs("aux"), "aux", aux));

  const unknown = Object.entries((decoded && decoded.main_unknown) || {}).concat(Object.entries((decoded && decoded.aux_unknown) || {}));
  if (unknown.length) {
    const c = document.createElement("section");
    c.className = "card group";
    c.innerHTML = "<h3></h3>";
    c.querySelector("h3").textContent = t("unknownFields");
    const pre = document.createElement("div");
    pre.className = "mono";
    pre.textContent = unknown.map(([k, v]) => `CBOR ${k} → ${v}`).join("\n");
    c.appendChild(pre);
    form.appendChild(c);
  }
  updateClassVisibility();
  matForm();
}

function group(key, defs, section, values) {
  const c = document.createElement("section");
  c.className = "card group";
  c.dataset.group = key;
  const head = document.createElement("div");
  head.className = "group-head";
  head.innerHTML = `<h3></h3>`;
  head.querySelector("h3").textContent = t("g_" + key);
  if (key === "material") {
    const b = document.createElement("button");
    b.type = "button"; b.className = "btn ghost small"; b.textContent = t("typeDefaults");
    b.title = t("typeDefaultsTip");
    b.onclick = applyTypeDefaults;
    head.appendChild(b);
  }
  if (key === "ids") {
    const b = document.createElement("button");
    b.type = "button"; b.className = "btn ghost small"; b.textContent = t("computeUuids");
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
  if (f.required === true || f.required === "recommended") {
    const rec = document.createElement("span");
    rec.className = "rec";
    rec.title = f.required === true ? t("required") : t("recommended");
    rec.textContent = f.required === true ? "*" : "•";
    lab.appendChild(rec);
  }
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
          const o = document.createElement("option"); o.value = String(value); o.textContent = `#${value} ${t("unknownSuffix")}`; ctl.appendChild(o);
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
      const clr = document.createElement("button"); clr.type = "button"; clr.className = "btn ghost small"; clr.textContent = "×"; clr.title = t("clear");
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
    const q = document.createElement("input"); q.placeholder = t("filter");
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
    for (const v of unk) { const c = chip(String(v), `#${v}`, t("unknownValue"), true, f); c.classList.add("unknown"); c.dataset.raw = v; box.appendChild(c); }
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
    if (!c.classList.contains("on") && f.max_length && n >= f.max_length) { toast(t("maxEntries", { n: f.max_length }), true); return; }
    c.classList.toggle("on");
    countChips(wrap, f);
    changed();
  };
  return c;
}

function countChips(el, f) {
  const wrap = el.closest ? el.closest(".f") || el : el;
  const cnt = wrap.querySelector("[data-counter]");
  if (cnt) cnt.textContent = t("selected", { n: wrap.querySelectorAll(".tagchip.on").length, max: f.max_length || "∞" });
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
  matRender();
  clearTimeout(previewTimer);
  previewTimer = setTimeout(preview, 350);
}

async function preview() {
  if (!tag) return;
  try {
    const r = await api("/api/preview", { body: collect() });
    updateRegions(r.regions);
    const v = r.validation;
    setMsgs(() => {
      const msgs = [];
      for (const e of (v && v.errors) || []) msgs.push({ cls: "err", text: e });
      for (const w of ((v && v.warnings) || []).filter((w) => !/recommended/.test(w))) msgs.push({ cls: "warn", text: w });
      const missing = ((v && v.warnings) || []).filter((w) => /recommended/.test(w)).map((w) => w.match(/'(.+)'/)?.[1]).filter(Boolean);
      if (missing.length) msgs.push({ cls: "warn", text: t("recommendedEmpty", { list: missing.map(labelFor).join(", ") }) });
      return msgs;
    });
    $("#write").disabled = !connected;
  } catch (e) {
    const text = e.message;
    setMsgs(() => [{ cls: "err", text }]);
    $("#write").disabled = true;
  }
}

function updateSummary() {
  const { main, aux } = collect();
  $("#sum-title").textContent = main.material_name || t("noName");
  $("#sum-sub").textContent = [main.brand_name, main.material_type, main.material_class].filter(Boolean).join(" · ");
  const col = main.primary_color;
  $("#sum-swatch").style.setProperty("--sw", col ? (col.length === 9 ? col : col + "ff") : "transparent");
  const full = main.actual_netto_full_weight ?? main.nominal_netto_full_weight;
  $("#sum-rem").textContent = full != null ? `${Math.round((full - (aux.consumed_weight || 0)) * 10) / 10} g` : "–";
}

function applyTypeDefaults() {
  const type = document.getElementById("main-material_type")?.value;
  const def = fieldDefs("main").find((f) => f.name === "material_type")?.items.find((i) => i.name === type);
  if (!def || !def.defaults) { toast(t("noTypeDefaults"), true); return; }
  let n = 0;
  for (const [k, v] of Object.entries(def.defaults)) {
    const el = document.getElementById("main-" + k);
    if (el && el.value === "") { el.value = v; markSet(el.closest(".f")); n++; }
  }
  toast(n ? t("defaultsApplied", { n }) : t("allSet"));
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
    toast(n ? t("uuidsFilled", { n }) : t("noEmptyUuids"));
    changed();
  } catch (e) { toast(e.message, true); }
}

// ------------------------------------------------------------------ init --
async function init() {
  document.querySelectorAll(".lang-btn").forEach((b) => (b.onclick = () => setLang(b.dataset.lang)));
  setLang(lang);
  document.querySelectorAll(".seg-btn").forEach((b) => (b.onclick = () => setMode(b.dataset.mode)));
  $("#ports-refresh").onclick = loadPorts;
  $("#ble-scan").onclick = bleScan;
  $("#connect").onclick = connect;
  $("#disconnect").onclick = disconnect;
  $("#bridge-link").onclick = () => bridgeLink();
  $("#bridge-toggle").onclick = () => bridgeCall("/api/bridge/share", { on: !(bridgeInfo && bridgeInfo.sharing) });
  $("#bridge-push").onclick = () => bridgeCall("/api/bridge/push", {}, "bridgeSent");
  $("#bridge-pull").onclick = bridgePull;
  $("#bridge-unlink").onclick = () => bridgeCall("/api/bridge/unlink");
  $("#reconnect").onclick = reconnect;
  matInit();
  $("#auto-connect").checked = !!lastDevice().auto;
  $("#auto-connect").onchange = (e) => rememberDevice({ auto: e.target.checked });
  $("#read").onclick = readTag;
  $("#write").onclick = () => writeTag();
  $("#new").onclick = newData;
  $("#import").onchange = (e) => { if (e.target.files[0]) importFile(e.target.files[0]); e.target.value = ""; };
  $("#export-bin").onclick = () => exportFile("bin");
  $("#export-json").onclick = () => exportFile("json");
  $("#ov-cancel").onclick = cancelOp;
  try {
    schema = (await api("/api/schema")).schema;
  } catch (e) { toast(t("schemaFailed", { e: e.message }), true); return; }
  await loadPorts();
  const last = lastDevice();
  if (last.port && [...$("#port").options].some((o) => o.value === last.port)) $("#port").value = last.port;
  if (last.address) {
    const sel = $("#ble-dev");
    sel.innerHTML = "";
    bleOption(last.address, last.label || last.address, sel);
  }
  if (last.mode === "ble" || last.mode === "usb") setMode(last.mode);
  const s = await refreshStatus();
  if (s && s.tag) showTag(s.tag);
  if (last.auto && s && !s.connected) reconnect();
  setInterval(async () => {
    const st = await refreshStatus();
    if (st && !$("#overlay").hidden && st.device_status) $("#ov-text").textContent = st.device_status;
  }, 1000);
}
// Closing the window does not stop the server; tell it, so the tray can say so.
// The server notices when this page goes away (window closed) by this connection breaking.
new EventSource("/api/alive");
init();
