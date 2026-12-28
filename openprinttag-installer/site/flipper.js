// Talks to the Flipper over Web Serial: the RPC protocol of the firmware
// (length-prefixed protobuf), reduced to what installing a file needs.
// Field numbers: https://github.com/flipperdevices/flipperzero-protobuf

const FOLDERS = ["/ext/apps", "/ext/apps/NFC"];
const APP_PATH = "/ext/apps/NFC/openprinttag.fap";
const TEMP_PATH = "/ext/apps/NFC/openprinttag.fap.new";
const CHUNK = 512;

// PB_Main content fields
const WRITE = 11, DELETE = 12, MKDIR = 13, MD5SUM = 14, STOP_SESSION = 19, RENAME = 30, DEVICE_INFO = 32;
// PB_CommandStatus
const OK = 0, DECODE_ERROR = 2, NOT_READY = 5, EXIST = 6, NOT_EXIST = 7;

/** `code` names the text the page shows. */
export class FlipperError extends Error {
  constructor(code, status) {
    super(status === undefined ? code : `${code} (${status})`);
    this.code = code;
    this.status = status;
  }
}

const encoder = new TextEncoder();
const decoder = new TextDecoder();

const concat = (...parts) => {
  const all = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const p of parts) {
    all.set(p, at);
    at += p.length;
  }
  return all;
};

const varint = (n) => {
  const out = [];
  while (n > 127) {
    out.push((n % 128) | 128);
    n = Math.floor(n / 128);
  }
  return Uint8Array.from([...out, n]);
};
const number = (field, n) => concat(varint(field * 8), varint(n));
const bytes = (field, data) => concat(varint(field * 8 + 2), varint(data.length), data);
const text = (field, s) => bytes(field, encoder.encode(s));

/** Reads a varint at `at`: [value, next position], undefined if it is cut off. */
const readVarint = (data, at) => {
  let value = 0;
  for (let factor = 1; at < data.length; factor *= 128) {
    const b = data[at++];
    value += (b & 127) * factor;
    if (b < 128) return [value, at];
  }
};

/** The fields of a message; the RPC messages read here repeat none. */
const decode = (data) => {
  const fields = {};
  for (let at = 0; at < data.length; ) {
    let tag, value;
    [tag, at] = readVarint(data, at);
    [value, at] = readVarint(data, at);
    if (tag % 8 === 2) {
      const end = at + value;
      value = data.subarray(at, end);
      at = end;
    }
    fields[Math.floor(tag / 8)] = value;
  }
  return fields;
};

export class Flipper {
  #port;
  #reader;
  #writer;
  #loop;
  #buffer = new Uint8Array();
  #wake = () => {};
  #ended = false;
  #id = 0;

  /** Asks for the port and starts the RPC session. */
  static async connect() {
    const port = await navigator.serial.requestPort({ filters: [{ usbVendorId: 0x0483, usbProductId: 0x5740 }] });
    try {
      await port.open({ baudRate: 230400 });
    } catch {
      throw new FlipperError("portBusy");
    }
    const flipper = new Flipper(port);
    try {
      await flipper.#handshake();
    } catch (e) {
      await flipper.close();
      throw e;
    }
    return flipper;
  }

  constructor(port) {
    this.#port = port;
    this.#reader = port.readable.getReader();
    this.#writer = port.writable.getWriter();
    this.#loop = this.#read();
  }

  async #read() {
    try {
      for (;;) {
        const { value, done } = await this.#reader.read();
        if (done) break;
        this.#buffer = concat(this.#buffer, value);
        this.#wake();
      }
    } catch {
      // unplugged
    }
    this.#ended = true;
    this.#wake();
  }

  /** Waits until `take` finds something in the received bytes. */
  async #until(take, ms) {
    const deadline = Date.now() + ms;
    for (;;) {
      const found = take();
      if (found !== undefined) return found;
      if (this.#ended) throw new FlipperError("unplugged");
      const left = deadline - Date.now();
      if (left <= 0) throw new FlipperError("noAnswer");
      await new Promise((resolve) => {
        const timer = setTimeout(resolve, left);
        this.#wake = () => {
          clearTimeout(timer);
          resolve();
        };
      });
    }
  }

  async #send(data) {
    let timer;
    const late = new Promise((_, reject) => {
      timer = setTimeout(() => reject(new FlipperError("noAnswer")), 10000);
    });
    try {
      await Promise.race([this.#writer.write(data), late]);
    } catch (e) {
      throw e instanceof FlipperError ? e : new FlipperError("unplugged");
    } finally {
      clearTimeout(timer);
    }
  }

  async #handshake() {
    await this.#port.setSignals({ dataTerminalReady: true });
    await this.#send(encoder.encode("\r"));
    await new Promise((resolve) => setTimeout(resolve, 300)); // let the prompt arrive
    this.#buffer = new Uint8Array();
    await this.#send(encoder.encode("start_rpc_session\r"));
    const echo = "start_rpc_session\r\n";
    await this.#until(() => {
      const at = Array.from(this.#buffer, (b) => String.fromCharCode(b)).join("").indexOf(echo);
      if (at < 0) return;
      this.#buffer = this.#buffer.slice(at + echo.length);
      return true;
    }, 2000);
  }

  /** The next message in the buffer, if it is complete. */
  #take() {
    const head = readVarint(this.#buffer, 0);
    if (!head || this.#buffer.length < head[0] + head[1]) return;
    const [length, start] = head;
    const message = decode(this.#buffer.slice(start, start + length));
    this.#buffer = this.#buffer.slice(start + length);
    return message;
  }

  #post(id, field, payload, more = false) {
    const main = concat(number(1, id), more ? number(3, 1) : new Uint8Array(), bytes(field, payload));
    return this.#send(concat(varint(main.length), main));
  }

  /** All parts of the answer to command `id`. */
  async #answer(id) {
    const parts = [];
    for (;;) {
      const message = await this.#until(() => this.#take(), 10000);
      const status = message[2] ?? OK;
      if ((message[1] ?? 0) !== id && status !== DECODE_ERROR) continue;
      if (status === NOT_READY) throw new FlipperError("noCard");
      if (status !== OK) throw new FlipperError("refused", status);
      parts.push(message);
      if (!message[3]) return parts;
    }
  }

  async #request(field, payload, allowed) {
    const id = ++this.#id;
    await this.#post(id, field, payload);
    try {
      return await this.#answer(id);
    } catch (e) {
      if (allowed !== undefined && e.status === allowed) return undefined;
      throw e;
    }
  }

  /** Name and firmware, as {hardware_name, firmware_api_major, ...}. */
  async info() {
    const info = {};
    for (const part of await this.#request(DEVICE_INFO, new Uint8Array())) {
      const { 1: key, 2: value } = decode(part[33]);
      info[decoder.decode(key)] = value ? decoder.decode(value) : "";
    }
    return info;
  }

  async #md5(path) {
    const parts = await this.#request(MD5SUM, text(1, path), NOT_EXIST);
    return parts && decoder.decode(decode(parts[0][15])[1]);
  }

  /** MD5 of the installed app, undefined if there is none. */
  installedMd5() {
    return this.#md5(APP_PATH);
  }

  /** Writes the app next to the old one, checks it and only then replaces it. */
  async install(data, md5, onProgress) {
    for (const folder of FOLDERS) await this.#request(MKDIR, text(1, folder), EXIST);

    const id = ++this.#id;
    for (let at = 0; at < data.length; at += CHUNK) {
      const end = Math.min(at + CHUNK, data.length);
      const file = bytes(4, data.subarray(at, end));
      await this.#post(id, WRITE, concat(text(1, TEMP_PATH), bytes(2, file)), end < data.length);
      // During the transfer the Flipper only answers to report an error.
      if (end < data.length && this.#buffer.length) await this.#answer(id);
      onProgress(end / data.length);
    }
    await this.#answer(id);

    if ((await this.#md5(TEMP_PATH)) !== md5) {
      await this.#request(DELETE, text(1, TEMP_PATH));
      throw new FlipperError("checksum");
    }
    await this.#request(DELETE, text(1, APP_PATH));
    await this.#request(RENAME, concat(text(1, TEMP_PATH), text(2, APP_PATH)));
  }

  async close() {
    try {
      if (!this.#ended) await this.#post(++this.#id, STOP_SESSION, new Uint8Array());
    } catch {
      // already gone
    }
    try {
      await this.#reader.cancel();
      await this.#loop;
      this.#reader.releaseLock();
      this.#writer.releaseLock();
      await this.#port.close();
    } catch {
      // already gone
    }
  }
}
