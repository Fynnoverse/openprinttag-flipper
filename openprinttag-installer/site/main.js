import { Flipper, FlipperError } from "./flipper.js";

const TEXTS = {
  en: {
    title: "Put OpenPrintTag on your Flipper Zero",
    lead: "Read and write the NFC tags on filament spools. Plug the Flipper in over USB; the page picks the file that fits its firmware.",
    version: "Version",
    stable: "Stable",
    rc: "Release candidate",
    versionInfo: "{version} ({commit}) from {date}",
    noRc: "None right now, Stable is the latest",
    firmware: "Firmware",
    disconnect: "Disconnect",
    connect: "Connect Flipper",
    connecting: "Connecting…",
    install: "Install {channel}",
    update: "Replace with {channel}",
    installing: "Installing…",
    appNone: "Not installed",
    appSame: "{channel} is installed",
    appOther: "Another version is installed",
    ready: "Choose “USB Serial Device” or “Flipper” in the browser's list.",
    found: "The file for this firmware is ready.",
    upToDate: "This version is already on the Flipper.",
    transfer: "Keep the Flipper plugged in.",
    done: "Installed. On the Flipper, open Apps > NFC > OpenPrintTag.",
    beforeTitle: "Before you connect",
    before1: "Use Chrome, Edge or Opera on a computer. Firefox, Safari and phones cannot reach the Flipper from a web page.",
    before2: "Close qFlipper, and disconnect the Flipper in Prusa Connect and OpenPrintTag PC. Only one program can use the USB port.",
    before3: "The Flipper needs an SD card and must be unlocked.",
    manualTitle: "Install by hand",
    manual: "Download the file for your firmware and copy it to apps/NFC on the SD card, for example with qFlipper.",
    download: "File",
    footer: "Not affiliated with Prusa Research or Flipper Devices. After a firmware update, come back if the app no longer starts.",
    unsupported: "This browser cannot reach the Flipper. Open the page in Chrome, Edge or Opera on a computer, or install by hand below.",
    noVersions: "The list of versions could not be loaded. Check the internet connection and reload the page.",
    noBuildApi: "There is no file for {firmware} (API {api}). Update the Flipper's firmware, then connect again.",
    noBuildFirmware: "There is no file for the firmware {firmware}. Official firmware and Momentum are supported.",
    portBusy: "The USB port is in use. Close qFlipper, disconnect the Flipper in Prusa Connect and OpenPrintTag PC, then connect again.",
    noAnswer: "The Flipper does not answer. Unlock it, unplug it and plug it back in, then connect again.",
    unplugged: "The connection to the Flipper was lost. Check the USB cable, then connect again.",
    noCard: "The Flipper has no usable SD card. Insert one, then connect again.",
    checksum: "The file arrived damaged and was discarded. The app on the Flipper is unchanged. Connect again and retry.",
    refused: "The Flipper refused the file (error {status}). Close the app on the Flipper, check the free space on the SD card, then connect again.",
    loadFailed: "The app file could not be downloaded. Check the internet connection and retry.",
    unknown: "Installing failed: {message}",
  },
  de: {
    title: "OpenPrintTag auf den Flipper Zero bringen",
    lead: "Lies und beschreibe die NFC-Tags auf Filamentspulen. Schließ den Flipper per USB an; die Seite wählt die Datei, die zu seiner Firmware passt.",
    version: "Version",
    stable: "Stabil",
    rc: "Vorabversion (RC)",
    versionInfo: "{version} ({commit}) vom {date}",
    noRc: "Derzeit keine, Stabil ist aktuell",
    firmware: "Firmware",
    disconnect: "Trennen",
    connect: "Flipper verbinden",
    connecting: "Verbinde…",
    install: "{channel} installieren",
    update: "Durch {channel} ersetzen",
    installing: "Installiere…",
    appNone: "Nicht installiert",
    appSame: "{channel} ist installiert",
    appOther: "Eine andere Version ist installiert",
    ready: "Wähle in der Liste des Browsers „Serielles USB-Gerät“ oder „Flipper“.",
    found: "Die Datei für diese Firmware liegt bereit.",
    upToDate: "Diese Version ist schon auf dem Flipper.",
    transfer: "Lass den Flipper angesteckt.",
    done: "Installiert. Öffne auf dem Flipper Apps > NFC > OpenPrintTag.",
    beforeTitle: "Vor dem Verbinden",
    before1: "Nimm Chrome, Edge oder Opera am Computer. Firefox, Safari und Handys erreichen den Flipper nicht über eine Webseite.",
    before2: "Schließ qFlipper und trenne den Flipper in Prusa Connect und OpenPrintTag PC. Den USB-Port kann nur ein Programm nutzen.",
    before3: "Der Flipper braucht eine SD-Karte und muss entsperrt sein.",
    manualTitle: "Von Hand installieren",
    manual: "Lade die Datei für deine Firmware herunter und kopiere sie auf der SD-Karte nach apps/NFC, zum Beispiel mit qFlipper.",
    download: "Datei",
    footer: "Keine Verbindung zu Prusa Research oder Flipper Devices. Startet die App nach einem Firmware-Update nicht mehr, installiere sie hier neu.",
    unsupported: "Dieser Browser erreicht den Flipper nicht. Öffne die Seite in Chrome, Edge oder Opera am Computer oder installiere unten von Hand.",
    noVersions: "Die Versionsliste ließ sich nicht laden. Prüfe die Internetverbindung und lade die Seite neu.",
    noBuildApi: "Für {firmware} (API {api}) gibt es keine Datei. Aktualisiere die Firmware des Flippers und verbinde ihn neu.",
    noBuildFirmware: "Für die Firmware {firmware} gibt es keine Datei. Unterstützt werden die offizielle Firmware und Momentum.",
    portBusy: "Der USB-Port ist belegt. Schließ qFlipper, trenne den Flipper in Prusa Connect und OpenPrintTag PC und verbinde ihn neu.",
    noAnswer: "Der Flipper antwortet nicht. Entsperre ihn, steck ihn ab und wieder an und verbinde ihn neu.",
    unplugged: "Die Verbindung zum Flipper ist abgebrochen. Prüfe das USB-Kabel und verbinde ihn neu.",
    noCard: "Der Flipper hat keine nutzbare SD-Karte. Leg eine ein und verbinde ihn neu.",
    checksum: "Die Datei kam beschädigt an und wurde verworfen. Die App auf dem Flipper ist unverändert. Verbinde ihn neu und versuche es noch einmal.",
    refused: "Der Flipper hat die Datei abgelehnt (Fehler {status}). Schließ die App auf dem Flipper, prüfe den freien Platz auf der SD-Karte und verbinde ihn neu.",
    loadFailed: "Die App-Datei ließ sich nicht herunterladen. Prüfe die Internetverbindung und versuche es noch einmal.",
    unknown: "Die Installation ist fehlgeschlagen: {message}",
  },
};

const $ = (id) => document.getElementById(id);

let lang = localStorage.getItem("lang") ?? (navigator.language.startsWith("de") ? "de" : "en");
let channels; // from versions.json
let channel = "stable";
let flipper; // connected Flipper
let info; // its device info
let installed; // MD5 of the app on it
let busy; // "connecting" | "installing"
let message = { key: "ready" }; // {key, values, bad}

const t = (key, values = {}) => TEXTS[lang][key].replace(/\{(\w+)\}/g, (_, name) => values[name]);
const say = (key, values, bad = false) => (message = { key, values, bad });

const firmwareName = () => `${info.firmware_origin_fork ?? "?"} ${info.firmware_version ?? ""}`.trim();
const buildFor = (name) =>
  channels[name]?.builds.find(
    (b) => b.firmware === info.firmware_origin_fork && b.api.split(".")[0] === info.firmware_api_major,
  );

const appText = () => {
  if (!installed) return t("appNone");
  const name = Object.keys(channels).find((c) => channels[c].builds.some((b) => b.md5 === installed));
  return name ? t("appSame", { channel: `${t(name)} ${channels[name].version}` }) : t("appOther");
};

const render = () => {
  document.documentElement.lang = lang;
  document.documentElement.dataset.channel = channel;
  for (const el of document.querySelectorAll("[data-t]")) el.textContent = t(el.dataset.t);
  for (const el of document.querySelectorAll("[data-lang]")) el.setAttribute("aria-pressed", el.dataset.lang === lang);

  for (const name of ["stable", "rc"]) {
    const c = channels?.[name];
    const date = c && new Date(c.date).toLocaleDateString(lang, { dateStyle: "medium" });
    $(`${name}-info`).textContent = c ? t("versionInfo", { ...c, date }) : channels ? t("noRc") : "";
    document.querySelector(`[value=${name}]`).disabled = !c || Boolean(busy);
  }

  $("files").replaceChildren(
    ...(channels?.[channel].builds ?? []).map((b) => {
      const row = document.createElement("tr");
      const link = document.createElement("a");
      link.href = b.file;
      link.download = "openprinttag.fap";
      link.textContent = "openprinttag.fap";
      for (const cell of [`${b.firmware} ${b.sdk}`, b.api, link]) row.insertCell().append(cell);
      return row;
    }),
  );

  const build = flipper && buildFor(channel);
  $("device").hidden = !flipper;
  $("disconnect").hidden = !flipper || Boolean(busy);
  if (flipper) {
    $("device-name").textContent = info.hardware_name ?? "";
    $("device-firmware").textContent = `${firmwareName()}, API ${info.firmware_api_major}.${info.firmware_api_minor}`;
    $("device-app").textContent = appText();
  }

  const go = $("go");
  go.disabled = !channels || !navigator.serial || Boolean(busy) || (flipper && (!build || build.md5 === installed));
  go.textContent = busy ? t(busy) : flipper ? t(installed ? "update" : "install", { channel: t(channel) }) : t("connect");

  $("status").textContent = t(message.key, message.values);
  $("status").classList.toggle("bad", Boolean(message.bad));
};

/** What the page says about the connected Flipper and the chosen version. */
const sayFound = () => {
  const build = buildFor(channel);
  if (build) return say(build.md5 === installed ? "upToDate" : "found");
  const known = channels[channel].builds.some((b) => b.firmware === info.firmware_origin_fork);
  const api = `${info.firmware_api_major}.${info.firmware_api_minor}`;
  say(known ? "noBuildApi" : "noBuildFirmware", { firmware: firmwareName(), api }, true);
};

const disconnect = async () => {
  await flipper?.close();
  flipper = undefined;
};

const fail = async (e) => {
  await disconnect();
  if (e.name === "NotFoundError") return say("ready"); // the browser's list was closed
  if (e instanceof FlipperError) return say(e.code, { status: e.status }, true);
  say("unknown", { message: e.message }, true);
};

const connect = async () => {
  busy = "connecting";
  render();
  try {
    const connected = await Flipper.connect();
    try {
      info = await connected.info();
      installed = await connected.installedMd5();
    } catch (e) {
      await connected.close();
      throw e;
    }
    flipper = connected;
    sayFound();
  } catch (e) {
    await fail(e);
  }
  busy = undefined;
  render();
};

const wind = (progress) => {
  $("filament").style.strokeDashoffset = 1 - progress;
  $("percent").textContent = `${Math.round(progress * 100)}%`;
};

const install = async () => {
  const build = buildFor(channel);
  busy = "installing";
  say("transfer");
  render();
  try {
    const response = await fetch(`${build.file}?${build.md5}`).catch(() => undefined);
    if (!response?.ok) throw new FlipperError("loadFailed");
    const data = new Uint8Array(await response.arrayBuffer());
    wind(0);
    $("spool").classList.add("winding");
    await flipper.install(data, build.md5, wind);
    installed = build.md5;
    say("done");
  } catch (e) {
    await fail(e);
  }
  $("spool").classList.remove("winding");
  wind(1);
  busy = undefined;
  render();
};

// The filament: one spiral from the hub to the rim.
const points = [];
for (let turn = 0; turn <= 13; turn += 1 / 48) {
  const r = 73 + turn * 7;
  const a = turn * 2 * Math.PI;
  points.push(`${(200 + r * Math.cos(a)).toFixed(1)} ${(200 + r * Math.sin(a)).toFixed(1)}`);
}
$("filament").setAttribute("d", `M${points.join("L")}`);

$("go").addEventListener("click", () => (flipper ? install() : connect()));
$("disconnect").addEventListener("click", async () => {
  await disconnect();
  say("ready");
  render();
});
$("channels").addEventListener("change", (e) => {
  channel = e.target.value;
  if (flipper) sayFound();
  render();
});
for (const el of document.querySelectorAll("[data-lang]")) {
  el.addEventListener("click", () => {
    lang = el.dataset.lang;
    localStorage.setItem("lang", lang);
    render();
  });
}
navigator.serial?.addEventListener("disconnect", async () => {
  if (!flipper || busy) return; // a running transfer reports it itself
  await disconnect();
  say("unplugged", {}, true);
  render();
});

render();
try {
  const response = await fetch("versions.json", { cache: "no-store" });
  if (!response.ok) throw new Error(response.statusText);
  channels = (await response.json()).channels;
  if (!navigator.serial) say("unsupported", {}, true);
} catch {
  say("noVersions", {}, true);
}
render();
