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
  info: { title: "openprinttag", version: "0.1.4", description: "Routes of the OpenPrintTag module. Paths are relative to the module's mount." },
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
    "/reject": { post: op("reject-request", "Refuse a read or write picked on the Flipper", "The state.", "text, shown on the Flipper.") },
    "/new": { post: op("new-data", "Start from empty data", "The state.", "Optionally uid: the UID, in hex, of the tag the data stands for; a same_tag_only write then goes to that tag only.") },
    "/import": { post: op("import-file", "Load a .bin or Flipper .nfc dump", "The state.", "name and data in base64; the image may have at most 4 KiB.") },
    "/encode": { post: op("encode", "Encode the editor's fields", "The image in base64, region usage and validation.", "main and aux fields.") },
    "/uuids": { post: op("derive-uuids", "Derive the OpenPrintTag UUIDs", "brand, material, package and instance uuids.", "main fields.") },
    "/bridge/check": { post: op("bridge-check", "Check the caller and the bridge key", "Nothing.", "key, the bridge key.") },
    "/bridge/attach": { post: op("bridge-attach", "Attach a Flipper on another computer", "The session and the poll time.", "key, the bridge key; name and app_version of the Flipper app.") },
    "/bridge/next": { post: op("bridge-next", "Wait for the next command for the attached Flipper", "A command or none.", "key, the bridge key; session.") },
    "/bridge/result": { post: op("bridge-result", "Answer a read or write command", "Nothing.", "key, the bridge key; session, id, ok, error, memory, uid, block_count, block_size, written, message.") },
    "/bridge/event": { post: op("bridge-event", "Report what the attached Flipper said", "Nothing.", "key, the bridge key; session, status, request.") },
    "/bridge/detach": { post: op("bridge-detach", "Let go of the bridge", "Nothing.", "session.") },
    "/bridge/tag": { post: op("bridge-tag-put", "Put a tag into the editor", "The state.", "key, data, uid, block_count, block_size; source \"tag\" for a tag read or written on the PC.") },
    "/bridge/pull": { post: op("bridge-tag-get", "Take the editor's tag", "data, uid and the layout.", "key, the bridge key.") },
    "/links": { get: op("list-links", "Tags linked to Materials spools", "Every link by tag key.") },
    "/links/{key}": {
      put: { ...op("put-link", "Link a tag to a spool", "The link.", "spool_id, and optionally tag: main, aux and uid of the tag, at most 16 KiB of JSON, kept so the editor can be filled without it. main.primary_color must be #rrggbb or #rrggbbaa. What a later call leaves out stays for the same spool."), parameters: keyParam },
      delete: { ...op("delete-link", "Remove a link", "Nothing of note."), parameters: keyParam },
    },
  },
};
require("fs").writeFileSync(__dirname + "/../openapi.json", JSON.stringify(doc, null, 2) + "\n");
