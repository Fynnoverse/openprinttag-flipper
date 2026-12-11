// Writes ui/src/locales/{en,de}.json: UI texts plus field labels (field.<name>)
// and group titles (group.<key>). Run: node scripts/gen_locales.js
const fs = require("fs");
const path = require("path");
const src = fs.readFileSync(path.join(__dirname, "../../openprinttag-pc/opt_pc/static/app.js"), "utf8");
const DE = eval("(" + src.match(/const DE = (\{[\s\S]*?\n\});/)[1] + ")");
const human = (n) => n.replace(/_/g, " ").replace(/^./, (c) => c.toUpperCase());
const fieldNames = Object.keys(DE);
const groups = {
  material: ["Material", "Material"], color: ["Colour", "Farbe"], tags: ["Properties", "Eigenschaften"],
  weight: ["Weight & length", "Gewicht & Länge"], temps: ["Temperatures", "Temperaturen"], spool: ["Spool", "Spule"],
  origin: ["Origin & dates", "Herkunft & Daten"], ids: ["Identifiers", "Kennungen"], resin: ["Resin (SLA)", "Resin (SLA)"],
  more: ["More", "Weitere"], aux: ["Usage & storage (aux)", "Verbrauch & Lager (aux)"],
};
const ui = {
  "page.title": ["OpenPrintTag", "OpenPrintTag"],
  "conn.title": ["Flipper Zero", "Flipper Zero"],
  "conn.usb": ["USB", "USB"], "conn.ble": ["Bluetooth", "Bluetooth"],
  "conn.port": ["Serial port", "Serieller Port"], "conn.device": ["Device", "Gerät"],
  "conn.refresh": ["Reload", "Neu laden"], "conn.scan": ["Scan", "Suchen"], "conn.scanning": ["Scanning…", "Suche…"],
  "conn.none": ["– nothing found –", "– nichts gefunden –"],
  "conn.connect": ["Connect", "Verbinden"], "conn.disconnect": ["Disconnect", "Trennen"],
  "conn.connected": ["Connected via {transport}", "Verbunden über {transport}"],
  "conn.disconnected": ["Not connected", "Nicht verbunden"],
  "conn.bleHint": ["The Flipper is plugged into or near the Connect server. Pair it once on the server: bluetoothctl → pair <address> (type the PIN the Flipper shows) → trust <address>.",
    "Der Flipper hängt am Connect-Server bzw. ist in dessen Funkreichweite. Einmalig auf dem Server koppeln: bluetoothctl → pair <Adresse> (PIN eingeben, die der Flipper zeigt) → trust <Adresse>."],
  "conn.bleHintPair": ["First time? Press Pair, then type the PIN the Flipper shows. Bluetooth must be on on the Flipper and it must not be connected to a phone.",
    "Zum ersten Mal? Auf Koppeln drücken und die PIN eingeben, die der Flipper zeigt. Bluetooth am Flipper muss an sein, und er darf nicht mit dem Handy verbunden sein."],
  "conn.pair": ["Pair", "Koppeln"],
  "conn.pairing": ["Searching for the Flipper and pairing… keep it close.", "Suche den Flipper und kopple… Flipper in der Nähe halten."],
  "conn.pin": ["PIN shown on the Flipper", "PIN, die der Flipper zeigt"],
  "conn.pinSend": ["Send PIN", "PIN senden"],
  "conn.paired": ["Paired and connected", "Gekoppelt und verbunden"],
  "status.connecting": ["Connecting…", "Verbinde…"],
  "status.connected": ["Connected", "Verbunden"],
  "status.disconnected": ["Disconnected", "Getrennt"],
  "status.notConnected": ["Not connected", "Nicht verbunden"],
  "status.pairing": ["Pairing…", "Kopple…"],
  "status.pin": ["Type the PIN shown on the Flipper", "PIN eingeben, die der Flipper zeigt"],
  "status.closingApp": ["Closing the app that is still open on the Flipper…", "Beende die noch offene App auf dem Flipper…"],
  "status.waitingTag": ["Waiting for the tag…", "Warte auf den Tag…"],
  "status.cancelled": ["Cancelled", "Abgebrochen"],
  "kind.read": ["Reading", "Lesen"], "kind.write": ["Writing", "Schreiben"],
  "kind.connect": ["Connecting", "Verbinden"], "kind.pair": ["Pairing", "Koppeln"],
  "tag.title": ["Tag", "Tag"], "tag.read": ["Read tag", "Tag lesen"], "tag.write": ["Write to tag", "Auf Tag schreiben"],
  "tag.same": ["Only write to the same tag (UID check)", "Nur auf denselben Tag schreiben (UID-Prüfung)"],
  "tag.new": ["New empty data", "Neue leere Daten"], "tag.import": ["Load file (.bin / .nfc)", "Datei laden (.bin / .nfc)"],
  "tag.export": ["Export .bin", "Export .bin"],
  "tag.hold": ["Hold the tag flat against the back of the Flipper…", "Tag flach an die Rückseite des Flippers halten…"],
  "tag.cancel": ["Cancel", "Abbrechen"],
  "tag.readOk": ["Tag read", "Tag gelesen"], "tag.blank": ["Tag read – no OpenPrintTag data (blank?). Writing formats it.", "Tag gelesen – keine OpenPrintTag-Daten (leer?). Beim Schreiben wird er formatiert."],
  "tag.failed": ["{kind} failed: {error}", "{kind} fehlgeschlagen: {error}"],
  "tag.source": ["Source", "Quelle"], "tag.uid": ["UID", "UID"], "tag.size": ["Size", "Größe"],
  "tag.src.tag": ["Tag (read)", "Tag (gelesen)"], "tag.src.file": ["File", "Datei"], "tag.src.new": ["New", "Neu"],
  "tag.main": ["Material (main)", "Material (main)"], "tag.aux": ["Usage (aux)", "Verbrauch (aux)"],
  "tag.remaining": ["left", "Rest"], "tag.unnamed": ["(no name)", "(ohne Namen)"],
  "empty.title": ["No data loaded", "Keine Daten geladen"],
  "empty.body": ["Connect the Flipper and read a tag, load a file, or start with new empty data.", "Verbinde den Flipper und lies einen Tag, lade eine Datei oder starte mit neuen leeren Daten."],
  "edit.defaults": ["Apply type defaults", "Standardwerte des Typs übernehmen"],
  "edit.uuids": ["Derive UUIDs", "UUIDs berechnen"], "edit.filter": ["Filter…", "Filtern…"],
  "edit.recommended": ["Recommended but empty: {list}", "Empfohlen, aber leer: {list}"],
  "edit.unknown": ["Unknown fields (kept)", "Unbekannte Felder (bleiben erhalten)"],
  "edit.defaultsDone": ["{n} defaults applied", "{n} Standardwerte übernommen"],
  "edit.uuidsDone": ["{n} UUID(s) filled in", "{n} UUID(s) eingetragen"],
  "mat.title": ["Materials", "Materials"],
  "mat.missing": ["The Materials module is not available. Install or enable it to link tags to spools.", "Das Materials-Modul ist nicht verfügbar. Installiere oder aktiviere es, um Tags mit Spulen zu verknüpfen."],
  "mat.linked": ["Linked to spool #{id}", "Verknüpft mit Spule #{id}"],
  "mat.notLinked": ["This tag is not linked to a spool.", "Dieser Tag ist mit keiner Spule verknüpft."],
  "mat.add": ["Add as spool", "Als Spule anlegen"], "mat.link": ["Link", "Verknüpfen"], "mat.unlink": ["Unlink", "Verknüpfung lösen"],
  "mat.sync": ["Update remaining weight in Materials", "Restgewicht in Materials aktualisieren"],
  "mat.fromSpool": ["Fill editor from spool", "Editor aus Spule füllen"],
  "mat.pick": ["Choose a spool…", "Spule wählen…"],
  "mat.notInCatalogue": ["The tag's material is not in the Materials catalogue ({uuid}). Link it to an existing spool instead.", "Das Material des Tags steht nicht im Materials-Katalog ({uuid}). Verknüpfe den Tag stattdessen mit einer vorhandenen Spule."],
  "mat.added": ["Spool #{id} added and linked", "Spule #{id} angelegt und verknüpft"],
  "mat.synced": ["Remaining weight updated", "Restgewicht aktualisiert"],
  "mat.filled": ["Editor filled from spool #{id}. Write it to a tag.", "Editor aus Spule #{id} gefüllt. Jetzt auf einen Tag schreiben."],
  "mat.noKey": ["Read or write a tag first to link it.", "Erst einen Tag lesen oder schreiben, um ihn zu verknüpfen."],
};
for (const [i, lang] of ["en", "de"].entries()) {
  const out = { "_meta.language": lang === "en" ? "English" : "Deutsch" };
  for (const [k, v] of Object.entries(ui)) out["openprinttag." + k] = v[i];
  for (const [k, v] of Object.entries(groups)) out["openprinttag.group." + k] = v[i];
  for (const n of fieldNames) out["openprinttag.field." + n] = lang === "en" ? human(n) : DE[n];
  fs.writeFileSync(path.join(__dirname, `../ui/src/locales/${lang}.json`), JSON.stringify(out, null, 2) + "\n");
}
