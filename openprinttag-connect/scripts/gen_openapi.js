// Generates openapi.json (run: node scripts/gen_openapi.js). Bodies and answers are
// described loosely as objects; the page and the process share these shapes.
const obj = (description) => ({ type: "object", description, additionalProperties: true });
const json = (d) => ({ content: { "application/json": { schema: obj(d) } } });
const op = (id, summary, answer, body) => {
  const o = { operationId: id, summary, description: `${summary}. ${answer}`, responses: { 200: { description: answer, ...json(answer) } } };
  if (body) o.requestBody = { required: true, ...json(body) };
  return o;
};
const keyParam = [{ name: "key", in: "path", required: true, description: "The tag's instance UUID in lowercase (8-4-4-4-12 hex digits), or uid- and its UID in lowercase hex (2 to 32 digits) when it has none. At most 5000 tags are linked.", schema: { type: "string" } }];
const doc = {
  openapi: "3.1.0",
  info: { title: "openprinttag", version: "0.1.3", description: "Routes of the OpenPrintTag module. Paths are relative to the module's mount." },
  paths: {
    "/status": { get: op("read-status", "Connection, running job and the tag in the editor", "The module's state.") },
    "/schema": { get: op("read-schema", "The OpenPrintTag fields", "Every field of the main and aux regions, with types, units and enum items.") },
    "/ports": { post: op("list-ports", "Serial ports of the server", "The serial ports, the Flipper ones (USB 0483:5740) marked.") },
    "/ble/devices": { post: op("scan-ble", "Search for Bluetooth devices near the server", "What a five second search found; only a Flipper it marks can be paired.") },
    "/connect": { post: op("connect", "Connect to a Flipper", "The state after connecting.", "type usb or ble, and port or address. A Bluetooth address must be one the last search marked as a Flipper, or the Flipper connected before.") },
    "/ble/pair": { post: op("pair-ble", "Pair a Flipper over Bluetooth", "The state with the pair job running; it asks for the PIN in pin_wanted.", "address of the Flipper.") },
    "/ble/pin": { post: op("send-ble-pin", "Give the PIN the Flipper shows", "The state.", "pin, the six digits the Flipper shows.") },
    "/disconnect": { post: op("disconnect", "Disconnect the Flipper", "The state.") },
    "/read": { post: op("read-tag", "Start reading a tag", "The state with the read job running.") },
    "/write": { post: op("write-tag", "Start writing a tag", "The state with the write job running.", "main and aux fields, and same_tag_only.") },
    "/cancel": { post: op("cancel", "Cancel the running job", "The state.") },
    "/new": { post: op("new-data", "Start from empty data", "The state.") },
    "/import": { post: op("import-file", "Load a .bin or Flipper .nfc dump", "The state.", "name and data in base64; the image may have at most 4 KiB.") },
    "/encode": { post: op("encode", "Encode the editor's fields", "The image in base64, region usage and validation.", "main and aux fields.") },
    "/uuids": { post: op("derive-uuids", "Derive the OpenPrintTag UUIDs", "brand, material, package and instance uuids.", "main fields.") },
    "/links": { get: op("list-links", "Tags linked to Materials spools", "Every link by tag key.") },
    "/links/{key}": {
      put: { ...op("put-link", "Link a tag to a spool", "The link.", "spool_id."), parameters: keyParam },
      delete: { ...op("delete-link", "Remove a link", "Nothing of note."), parameters: keyParam },
    },
  },
};
require("fs").writeFileSync(__dirname + "/../openapi.json", JSON.stringify(doc, null, 2) + "\n");
