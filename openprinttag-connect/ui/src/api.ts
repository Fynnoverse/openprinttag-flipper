// The routes of this module and the few of Materials the page uses, sent
// through the host's transport (session mode: the person's own credential).
import type { Method, Operation, OperationRequest } from '@prusa/connect';
import type { ModuleHost } from '@prusa/connect-ui/slots';

export const MATERIALS = 'com.github.aux.prusa3d.materials';

export type Values = Record<string, unknown>;

export interface FieldItem {
  name: string;
  label?: string;
  description?: string;
  category?: string;
  defaults?: Values;
}
export interface FieldDef {
  name: string;
  type: string;
  unit?: string;
  required?: boolean | string;
  min?: number;
  max?: number;
  max_length?: number;
  category?: string;
  description?: string;
  items?: FieldItem[];
}
export interface Schema {
  main: FieldDef[];
  aux: FieldDef[];
  tag_categories: Record<string, string>;
}
export interface Region {
  size: number;
  used_size: number;
}
export interface Decoded {
  ok: boolean;
  blank?: boolean;
  error?: string;
  main?: Values;
  aux?: Values;
  main_unknown?: Values;
  aux_unknown?: Values;
  regions?: { main?: Region; aux?: Region };
  validation?: { errors?: string[]; warnings?: string[] };
  remaining_weight?: number | null;
}
export interface TagView {
  source: 'tag' | 'file' | 'new' | 'spool';
  uid?: string;
  size?: number;
  block_count: number;
  block_size: number;
  decoded: Decoded;
}
export interface Job {
  kind: string;
  running: boolean;
  error?: string;
  message?: string;
  seq: number;
}
export interface State {
  connected: boolean;
  status: string;
  transport?: string;
  app_version?: number;
  target?: string;
  job: Job;
  tag: TagView | null;
  persistent: boolean;
  /** Counts the tags OpenPrintTag PC put into the editor; a change means a new tag to show. */
  tag_push?: number;
  /** enabled: a bridge key is set; attached: a Flipper of OpenPrintTag PC is the device now. */
  bridge?: { enabled: boolean; attached: boolean };
  can_pair?: boolean;
  pin_wanted?: boolean;
  /** Read or write picked on the Flipper itself; a write was confirmed there. */
  flipper_request?: { id: number; kind: 'read' | 'write' };
}
export interface Port {
  port: string;
  description: string;
  flipper: boolean;
}
export interface BleDevice {
  address: string;
  name: string;
  rssi?: number;
  flipper: boolean;
}
export interface Spool {
  id: number;
  uuid: string;
  source: string;
  material_uuid: string;
  material_name: string;
  brand_name: string;
  class: string;
  type: string;
  color_rgba: string;
  density?: number;
  diameter_um?: number;
  package_uuid?: string;
  full_weight_g?: number;
  empty_weight_g?: number;
  length_mm?: number;
  remaining_weight_g?: number;
  notes?: string;
  archived_at?: string | null;
  // The printer tool the spool is on; device_id is empty for a printer the caller may not see.
  tool?: { device_id: string; tool_id: string; gone: boolean } | null;
}
export interface Printer {
  id: string;
  name: string;
  model: string;
  connected: boolean;
  state: string;
  may_operate: boolean;
}
export interface Tool {
  id: string;
  kind: 'head' | 'slot';
  assignment: { material_name: string; brand_name: string; type: string; abbreviation: string; spool_id?: number } | null;
  reported: { abbreviation: string; type: string } | null;
  // Why an assign is refused, empty when it is allowed.
  assign: string;
  pending?: { state: string };
}
export interface Brand {
  uuid: string;
  slug: string;
  name: string;
}
export interface MaterialRow {
  uuid: string;
  name: string;
  brand_name: string;
  class: string;
  type: string;
  abbreviation?: string;
  color_rgba: string;
  is_custom: boolean;
}
export interface Edit {
  main: Values;
  aux: Values;
}
export interface Link {
  spool_id: number;
  updated: string;
  // The tag's fields, kept so the editor can be filled without the tag.
  tag?: SavedTag;
}
export interface SavedTag extends Edit {
  uid?: string | undefined;
}

const op = (namespace: string, method: Method, path: string, body = false): Operation => ({
  id: `${method} ${path}`,
  method,
  path: `/api/v1/modules/${namespace}${path}`,
  ...(body ? { body: 'application/json' } : {}),
  response: 'json',
  anonymous: false,
});

export const apiOn = (host: ModuleHost) => {
  const t = host.client.transport;
  const own = (method: Method, path: string, request: OperationRequest = {}, signal?: AbortSignal) =>
    t.call<unknown>(op(host.namespace, method, path, request.body !== undefined), request, signal);
  const mat = (method: Method, path: string, request: OperationRequest = {}) =>
    t.call<unknown>(op(MATERIALS, method, path, request.body !== undefined), request, host.signal);

  return {
    state: (signal?: AbortSignal) => own('GET', '/status', {}, signal) as Promise<State>,
    schema: () => own('GET', '/schema') as Promise<Schema>,
    ports: () => own('POST', '/ports', { body: {} }) as Promise<{ ports: Port[] }>,
    scan: () => own('POST', '/ble/devices', { body: {} }) as Promise<{ devices: BleDevice[] }>,
    connect: (body: { type: string; port?: string; address?: string }) =>
      own('POST', '/connect', { body }) as Promise<State>,
    pair: (address: string) => own('POST', '/ble/pair', { body: { address } }) as Promise<State>,
    sendPin: (pin: string) => own('POST', '/ble/pin', { body: { pin } }) as Promise<State>,
    disconnect: () => own('POST', '/disconnect', { body: {} }) as Promise<State>,
    read: () => own('POST', '/read', { body: {} }) as Promise<State>,
    write: (edit: Edit, sameTagOnly: boolean) =>
      own('POST', '/write', { body: { ...edit, same_tag_only: sameTagOnly } }) as Promise<State>,
    cancel: () => own('POST', '/cancel', { body: {} }) as Promise<State>,
    reject: (text: string) => own('POST', '/reject', { body: { text } }) as Promise<State>,
    newData: (uid?: string) => own('POST', '/new', { body: { uid } }) as Promise<State>,
    importFile: (name: string, data: string) =>
      own('POST', '/import', { body: { name, data } }) as Promise<State>,
    encode: (edit: Edit) => own('POST', '/encode', { body: edit }) as Promise<{ image: string; decoded: Decoded }>,
    uuids: (main: Values) => own('POST', '/uuids', { body: { main } }) as Promise<{ uuids: Record<string, string> }>,
    links: () => own('GET', '/links') as Promise<{ links: Record<string, Link> }>,
    putLink: (key: string, spoolId: number, tag?: SavedTag) =>
      own('PUT', '/links/{key}', { path: { key }, body: { spool_id: spoolId, tag } }),
    deleteLink: (key: string) => own('DELETE', '/links/{key}', { path: { key } }),

    // Materials (absent when that module is not installed: every call throws).
    spools: async (): Promise<Spool[]> => {
      const out: Spool[] = [];
      for (let offset = 0; offset < 2000; offset += 100) {
        const page = (await mat('GET', '/spools', { query: { offset, limit: 100 } })) as { spools?: Spool[] } | Spool[];
        const rows = Array.isArray(page) ? page : (page.spools ?? []);
        out.push(...rows);
        if (rows.length < 100) break;
      }
      return out;
    },
    material: (uuid: string) => mat('GET', '/materials/{uuid}', { path: { uuid } }) as Promise<Values>,
    createMaterial: (fields: Values) =>
      mat('POST', '/custom-materials', { body: fields }) as Promise<{ uuid: string }>,
    addSpool: (draft: Values) => mat('POST', '/spools', { body: draft }) as Promise<{ added: number; ids: number[] }>,
    patchSpool: (id: number, patch: Values) => mat('PATCH', '/spools/{id}', { path: { id }, body: patch }) as Promise<Spool>,
    brands: async (): Promise<Brand[]> =>
      ((await mat('GET', '/catalogue/brands')) as { brands?: Brand[] }).brands ?? [],
    // Materials of a brand (by slug) or matching some words, at most 300.
    materialRows: async (query: Values): Promise<MaterialRow[]> => {
      const out: MaterialRow[] = [];
      for (let offset = 0; offset < 300; ) {
        const page = (await mat('GET', '/materials', { query: { ...query, offset, limit: 100 } })) as {
          rows?: MaterialRow[];
          next?: number;
        };
        out.push(...(page.rows ?? []));
        if (page.next === undefined) break;
        offset = page.next;
      }
      return out;
    },
    printers: async (): Promise<Printer[]> =>
      ((await mat('GET', '/printers')) as { printers?: Printer[] }).printers ?? [],
    tools: async (device: string): Promise<Tool[]> =>
      ((await mat('GET', '/printers/{device}/tools', { path: { device } })) as { tools?: Tool[] }).tools ?? [],
    assignTool: (device: string, tool: string, spoolId: number) =>
      mat('PUT', '/printers/{device}/tools/{tool}', { path: { device, tool }, body: { spool_id: spoolId } }),
  };
};

export type Api = ReturnType<typeof apiOn>;
