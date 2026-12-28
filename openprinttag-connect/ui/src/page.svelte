<script lang="ts">
  import { describeFault, type FaultText } from '@prusa/connect-ui/i18n';
  import {
    Alert,
    AlertDescription,
    Badge,
    Button,
    Card,
    CardContent,
    CardHeader,
    CardTitle,
    FaultAlert,
    Input,
    PageHeader,
  } from '@prusa/connect-ui/primitives';

  import {
    apiOn,
    type BleDevice,
    type Brand,
    type Decoded,
    type FieldDef,
    type Link,
    type MaterialRow,
    type Port,
    type Printer,
    type Schema,
    type Spool,
    type State,
    type Tool,
    type Values,
  } from './api';
  import FieldInput from './field-input.svelte';
  import { heldHost } from './host';

  const host = heldHost();
  const t = host.t;
  const api = apiOn(host);
  const moduleAddress = `${window.location.origin}/api/v1/modules/${host.namespace}`;
  let addressCopied = $state(false);
  async function copyAddress() {
    try {
      await navigator.clipboard.writeText(moduleAddress);
      addressCopied = true;
      setTimeout(() => (addressCopied = false), 2000);
    } catch {
      // No clipboard access (plain http): the field can still be selected by hand.
    }
  }

  // The library's buttons keep one line at a fixed height; long labels here must wrap.
  const WRAP = 'h-auto! max-w-full shrink! py-2 text-center whitespace-normal!';

  const GROUPS: [string, string[]][] = [
    ['material', ['material_class', 'material_type', 'material_name', 'brand_name', 'material_abbreviation']],
    ['color', ['primary_color', 'primary_color_ral', 'primary_color_lab', 'transmission_distance',
      'secondary_color_0', 'secondary_color_1', 'secondary_color_2', 'secondary_color_3', 'secondary_color_4']],
    ['tags', ['tags']],
    ['weight', ['nominal_netto_full_weight', 'actual_netto_full_weight', 'empty_container_weight',
      'nominal_full_length', 'actual_full_length', 'density', 'filament_diameter', 'min_nozzle_diameter']],
    ['temps', ['min_print_temperature', 'max_print_temperature', 'preheat_temperature', 'min_bed_temperature',
      'max_bed_temperature', 'min_chamber_temperature', 'max_chamber_temperature', 'chamber_temperature',
      'drying_temperature', 'drying_time', 'hardness_shore_a', 'hardness_shore_d']],
    ['spool', ['container_width', 'container_outer_diameter', 'container_inner_diameter', 'container_hole_diameter']],
    ['origin', ['manufactured_date', 'expiration_date', 'gtin', 'country_of_origin', 'certifications', 'write_protection']],
    ['ids', ['brand_specific_instance_id', 'brand_specific_package_id', 'brand_specific_material_id',
      'brand_uuid', 'material_uuid', 'package_uuid', 'instance_uuid']],
    ['resin', ['viscosity_18c', 'viscosity_25c', 'viscosity_40c', 'viscosity_60c', 'container_volumetric_capacity', 'cure_wavelength']],
  ];

  let schema = $state<Schema | undefined>();
  let st = $state<State | undefined>();
  let fault = $state<FaultText | undefined>();
  let notice = $state<{ text: string; bad?: boolean } | undefined>();

  let mode = $state<'usb' | 'ble'>('usb');
  let ports = $state<Port[]>([]);
  let port = $state('');
  let bles = $state<BleDevice[]>([]);
  let bleAddr = $state('');
  let scanning = $state(false);
  let sameTag = $state(true);

  let main = $state<Values>({});
  let aux = $state<Values>({});
  let preview = $state<Decoded | undefined>();
  let loaded = false;

  let spools = $state<Spool[] | undefined>();
  let materialsMissing = $state(false);
  let links = $state<Record<string, Link>>({});
  let pickSpool = $state('');
  let printers = $state<Printer[]>([]);
  // Also the printers the caller may only watch, to name where a spool is.
  let allPrinters = $state<Printer[]>([]);
  let printerId = $state(localStorage.getItem('openprinttag.printer') ?? '');
  let tools = $state<Tool[]>([]);
  let slot = $state('');
  let brands = $state<Brand[]>([]);
  let nameRows = $state<MaterialRow[]>([]);

  const say = (text: string, bad = false) => {
    notice = { text, bad };
    window.scrollTo({ top: 0, behavior: 'smooth' });
  };
  const failed = (thrown: unknown) => {
    if (!host.signal.aborted) fault = describeFault(thrown);
  };

  // ------------------------------------------------------------ loading --
  const loadTag = (s: State) => {
    const d = s.tag?.decoded;
    // $state.snapshot, not structuredClone: s may be the reactive st, which cannot be cloned.
    main = d?.ok ? $state.snapshot(d.main ?? {}) : { material_class: 'FFF' };
    aux = d?.ok ? $state.snapshot(d.aux ?? {}) : {};
    preview = d;
    showLinked();
  };

  // The spool list shows the spool the tag in the editor belongs to.
  const showLinked = () => (pickSpool = linked ? String(linked.spool_id) : '');

  // The server reports its state in English words; show them in the page's language.
  const statusKeys: Record<string, string> = {
    connecting: 'status.connecting',
    connected: 'status.connected',
    disconnected: 'status.disconnected',
    'not connected': 'status.notConnected',
    pairing: 'status.pairing',
    'enter the PIN shown on the Flipper': 'status.pin',
    'closing the app that is still open on the Flipper': 'status.closingApp',
    'waiting for tag': 'status.waitingTag',
    cancelled: 'status.cancelled',
  };
  const statusText = (raw: string) => (statusKeys[raw] ? t(`openprinttag.${statusKeys[raw]}`) : raw);
  const kindText = (kind: string) =>
    ['read', 'write', 'connect', 'pair'].includes(kind) ? t(`openprinttag.kind.${kind}`) : kind;

  // "Read tag" / "Write tag" picked on the Flipper itself (a write was already
  // confirmed there). Each request is handled once.
  let lastRequest = 0;
  let lastPush: number | undefined;
  const handleFlipperRequest = async (s: State) => {
    const req = s.flipper_request;
    if (!req || req.id === lastRequest) return;
    lastRequest = req.id;
    const reject = (key: string) => api.reject(t(key)).catch(() => undefined);
    if (s.job.running) return reject('openprinttag.flipper.busy');
    if (req.kind === 'read') return act(api.read);
    if (!s.tag) return reject('openprinttag.flipper.noData');
    return writeTag();
  };

  const refresh = async () => {
    try {
      const s = await api.state(host.signal);
      const prev = st;
      const finished = !!prev?.job.running && !s.job.running && s.job.seq === prev.job.seq;
      st = s;
      void handleFlipperRequest(s);
      // A tag OpenPrintTag PC sends replaces what the editor shows, also when its UID is the same.
      if (s.tag_push !== undefined) {
        if (lastPush !== undefined && s.tag_push !== lastPush && s.tag) {
          loadTag(s);
          loaded = true;
          say(t('openprinttag.tag.fromPc'));
          if (s.tag.source === 'tag') void keepTag();
        }
        lastPush = s.tag_push;
      }
      // The editor takes the tag once at the start and after every good read;
      // after a write it keeps what the person typed.
      if (s.tag && (!loaded || (finished && s.job.kind === 'read' && !s.job.error))) {
        loadTag(s);
        loaded = true;
      }
      if (finished && !s.job.error && (s.job.kind === 'read' || s.job.kind === 'write')) void keepTag();
      if (finished) {
        if (s.job.error) say(t('openprinttag.tag.failed', { kind: kindText(s.job.kind), error: statusText(s.job.error) }), true);
        else if (s.job.kind === 'read') say(t(s.tag?.decoded.ok ? 'openprinttag.tag.readOk' : 'openprinttag.tag.blank'));
        else if (s.job.kind === 'pair') say(t('openprinttag.conn.paired'));
        else if (s.job.message) say(s.job.message);
      }
    } catch (thrown) {
      failed(thrown);
    }
  };

  $effect(() => {
    api.schema().then((s) => (schema = s), failed);
    api.ports().then((r) => {
      ports = r.ports;
      port = r.ports.find((p) => p.flipper)?.port ?? r.ports[0]?.port ?? '';
    }, failed);
    loadMaterials();
    void refresh();
    const timer = setInterval(() => void refresh(), 1000);
    host.signal.addEventListener('abort', () => clearInterval(timer), { once: true });
    return () => clearInterval(timer);
  });

  const loadMaterials = () => {
    api.spools().then(
      (list) => {
        spools = list.filter((s) => !s.archived_at);
        materialsMissing = false;
      },
      () => (materialsMissing = true),
    );
    api.links().then((r) => (links = r.links), failed);
    api.brands().then((b) => (brands = b), () => (brands = []));
    api.printers().then(
      (list) => {
        allPrinters = list;
        printers = list.filter((p) => p.may_operate);
        if (!printers.some((p) => p.id === printerId)) printerId = printers[0]?.id ?? '';
      },
      () => (allPrinters = printers = []),
    );
  };

  // The tools (MMU slots) of the chosen printer; reloaded when it changes.
  const loadTools = async (id: string) => {
    try {
      const list = await api.tools(id);
      if (id === printerId) tools = list;
    } catch {
      if (id === printerId) tools = [];
    }
  };
  $effect(() => {
    const id = printerId;
    if (id) localStorage.setItem('openprinttag.printer', id);
    slot = '';
    if (id) void loadTools(id);
    else tools = [];
  });

  // --------------------------------------------------------- connection --
  const scan = async () => {
    scanning = true;
    try {
      bles = (await api.scan()).devices;
      bleAddr = bles.find((d) => d.flipper)?.address ?? bles[0]?.address ?? '';
    } catch (thrown) {
      failed(thrown);
    }
    scanning = false;
  };
  const act = async (fn: () => Promise<State>) => {
    fault = undefined;
    notice = undefined;
    try {
      st = await fn();
    } catch (thrown) {
      failed(thrown);
    }
  };
  let pin = $state('');
  const pair = () => {
    pin = '';
    act(() => api.pair(bleAddr));
  };
  const sendPin = () => act(() => api.sendPin(pin));
  const connect = () =>
    act(() => api.connect(mode === 'usb' ? { type: 'usb', port } : { type: 'ble', address: bleAddr }));

  // The module keeps the target of the last successful connect ("usb:<port>", "ble:<address>").
  const lastDevice = $derived(st?.target?.replace(/^(usb|ble):/, '') ?? '');
  const reconnect = () => {
    const [, type, id] = /^(usb|ble):(.+)$/.exec(st?.target ?? '') ?? [];
    if (type) act(() => api.connect(type === 'usb' ? { type, port: id! } : { type, address: id! }));
  };

  // --------------------------------------------------------------- editor --
  let timer: ReturnType<typeof setTimeout> | undefined;
  const changed = () => {
    clearTimeout(timer);
    timer = setTimeout(() => {
      api.encode({ main, aux }).then(
        (r) => {
          preview = r.decoded;
          fault = undefined;
        },
        failed,
      );
    }, 350);
  };

  const byName = $derived(Object.fromEntries((schema?.main ?? []).map((f) => [f.name, f])));
  const grouped = $derived.by(() => {
    if (!schema) return [] as [string, FieldDef[]][];
    const used = new Set<string>();
    const out: [string, FieldDef[]][] = [];
    const sla = main.material_class === 'SLA';
    const visible = (f: FieldDef) =>
      main[f.name] !== undefined || !((f.category === 'sla' && !sla) || (f.category === 'fff' && sla));
    for (const [key, names] of GROUPS) {
      const defs = names.map((n) => byName[n]).filter((f): f is FieldDef => !!f);
      defs.forEach((f) => used.add(f.name));
      const shown = defs.filter(visible);
      if (shown.length) out.push([key, shown]);
    }
    const rest = schema.main.filter((f) => !used.has(f.name) && visible(f));
    if (rest.length) out.push(['more', rest]);
    return out;
  });

  // Fills what is still empty from the material type: temperatures, density,
  // drying, and 1.75 mm for filament.
  const fillDefaults = (announce: boolean) => {
    const type = byName.material_type?.items?.find((i) => i.name === main.material_type);
    let n = 0;
    for (const [k, v] of Object.entries(type?.defaults ?? {})) {
      if (main[k] === undefined && byName[k]) {
        main[k] = v;
        n++;
      }
    }
    if (main.material_class !== 'SLA' && main.filament_diameter === undefined && byName.filament_diameter) {
      main.filament_diameter = 1.75;
      n++;
    }
    if (announce) say(t('openprinttag.edit.defaultsDone', { n }));
    changed();
  };
  const applyDefaults = () => fillDefaults(true);

  // ----------------------------------------- brand and material suggestions --
  // Brands and materials come from the Materials catalogue; anything else
  // typed in is kept, so a new brand or material needs no extra step.
  const brandOptions = $derived(
    [...new Set([...brands.map((b) => b.name), ...(spools ?? []).map((s) => s.brand_name)].filter(Boolean))].sort((a, b) =>
      a.localeCompare(b),
    ),
  );
  const nameOptions = $derived([...new Set(nameRows.map((r) => r.name))]);

  let namesFor = '';
  const loadNames = async (brand: string) => {
    namesFor = brand;
    if (!brand) {
      nameRows = [];
      return;
    }
    try {
      const known = brands.find((b) => b.name.toLowerCase() === brand.toLowerCase());
      const rows = await api.materialRows(known ? { brand: known.slug } : { q: brand });
      if (namesFor === brand) nameRows = rows.filter((r) => r.brand_name.toLowerCase() === brand.toLowerCase());
    } catch {
      if (namesFor === brand) nameRows = [];
    }
  };
  $effect(() => {
    const brand = typeof main.brand_name === 'string' ? main.brand_name.trim() : '';
    void loadNames(brand);
  });

  // uuids set by picking a catalogue entry; dropped again when the pick no longer fits.
  const autoUuids: Values = {};
  const setAuto = (k: string, v: string) => {
    if (!byName[k]) return;
    main[k] = v;
    autoUuids[k] = v;
  };
  const dropAuto = (k: string) => {
    if (main[k] !== undefined && main[k] === autoUuids[k]) delete main[k];
    delete autoUuids[k];
  };

  // Material (key in Materials) → tag field.
  const FROM_MATERIAL: [string, string][] = [
    ['material_class', 'class'],
    ['material_type', 'type'],
    ['material_abbreviation', 'abbreviation'],
    ['primary_color', 'color_rgba'],
    ['density', 'density'],
    ['min_print_temperature', 'min_print_temp'],
    ['max_print_temperature', 'max_print_temp'],
    ['preheat_temperature', 'preheat_temp'],
    ['min_bed_temperature', 'min_bed_temp'],
    ['max_bed_temperature', 'max_bed_temp'],
    ['chamber_temperature', 'chamber_temp'],
    ['min_chamber_temperature', 'min_chamber_temp'],
    ['max_chamber_temperature', 'max_chamber_temp'],
    ['drying_temperature', 'drying_temp'],
    ['drying_time', 'drying_time_min'],
    ['hardness_shore_a', 'hardness_shore_a'],
    ['hardness_shore_d', 'hardness_shore_d'],
    ['transmission_distance', 'transmission_distance'],
    ['min_nozzle_diameter', 'min_nozzle_diameter'],
  ];

  const pickBrand = () => {
    const name = typeof main.brand_name === 'string' ? main.brand_name.trim().toLowerCase() : '';
    const known = brands.find((b) => b.name.toLowerCase() === name);
    dropAuto('brand_uuid');
    dropAuto('material_uuid');
    if (known && main.brand_uuid === undefined) setAuto('brand_uuid', known.uuid);
  };

  // A name from Materials fills the material with what Materials knows of it,
  // and the rest from the type's defaults.
  const pickMaterial = async () => {
    const name = typeof main.material_name === 'string' ? main.material_name.trim().toLowerCase() : '';
    const row = nameRows.find((r) => r.name.toLowerCase() === name);
    dropAuto('material_uuid');
    if (!row) return;
    try {
      const detail = (await api.material(row.uuid)) as { material?: Values; custom?: Values };
      const m: Values = detail.material ?? detail.custom ?? {};
      for (const [field, key] of FROM_MATERIAL) {
        let v = m[key] ?? (key === 'class' ? row.class : undefined);
        if (v === undefined || v === null || v === '' || !byName[field]) continue;
        if (field === 'primary_color' && typeof v === 'string') v = v.toLowerCase();
        const items = byName[field].items;
        if (byName[field].type === 'enum' && !items?.some((i) => i.name === v)) continue;
        main[field] = v;
      }
      if (typeof m.diameter_um === 'number' && byName.filament_diameter) main.filament_diameter = m.diameter_um / 1000;
      if (!row.is_custom) setAuto('material_uuid', row.uuid);
      fillDefaults(false);
      say(t('openprinttag.edit.pickedMaterial', { name: row.name }));
    } catch (thrown) {
      failed(thrown);
    }
  };

  const edited = (name: string) => {
    if (name === 'material_type' || name === 'material_class') fillDefaults(false);
    else if (name === 'brand_name') pickBrand();
    else if (name === 'material_name') void pickMaterial();
    changed();
  };

  const deriveUuids = async () => {
    try {
      const { uuids } = await api.uuids(main);
      let n = 0;
      for (const [k, v] of Object.entries(uuids)) {
        if (main[k] === undefined && byName[k]) {
          main[k] = v;
          n++;
        }
      }
      say(t('openprinttag.edit.uuidsDone', { n }));
      changed();
    } catch (thrown) {
      failed(thrown);
    }
  };

  const importFile = async (file: File) => {
    const bytes = new Uint8Array(await file.arrayBuffer());
    let bin = '';
    bytes.forEach((b) => (bin += String.fromCharCode(b)));
    await act(() => api.importFile(file.name, btoa(bin)));
    if (st?.tag) {
      loadTag(st);
    }
  };

  const exportBin = async () => {
    try {
      const { image } = await api.encode({ main, aux });
      const a = document.createElement('a');
      a.href = `data:application/octet-stream;base64,${image}`;
      a.download = `${String(main.material_name ?? 'openprinttag').replace(/[^\w.-]+/g, '_')}.bin`;
      a.click();
    } catch (thrown) {
      failed(thrown);
    }
  };

  const startNew = async () => {
    await act(() => api.newData());
    if (st?.tag) {
      loadTag(st);
    }
  };

  // ------------------------------------------------------------ summary --
  const remaining = $derived.by(() => {
    const full = (main.actual_netto_full_weight ?? main.nominal_netto_full_weight) as number | undefined;
    if (full === undefined) return undefined;
    return Math.round((full - Number(aux.consumed_weight ?? 0)) * 10) / 10;
  });
  // Used as a CSS background: anything but a hex colour, such as url(...), must not get there.
  const swatch = $derived(
    typeof main.primary_color === 'string' && /^#[0-9a-f]{6}([0-9a-f]{2})?$/i.test(main.primary_color) ? main.primary_color : 'transparent',
  );
  const missing = $derived(
    (preview?.validation?.warnings ?? [])
      .filter((w) => w.includes('recommended'))
      .map((w) => /'(.+?)'/.exec(w)?.[1])
      .filter((n): n is string => !!n),
  );
  const pct = (r?: { size: number; used_size: number }) => (r ? Math.min(100, Math.round((100 * r.used_size) / r.size)) : 0);

  // ----------------------------------------------------------- materials --
  const linkKey = $derived.by(() => {
    if (typeof main.instance_uuid === 'string' && main.instance_uuid) return main.instance_uuid.toLowerCase();
    if (st?.tag?.uid && (st.tag.source === 'tag' || st.tag.source === 'spool')) return `uid-${st.tag.uid.toLowerCase()}`;
    return undefined;
  });
  const linked = $derived(linkKey ? links[linkKey] : undefined);
  const linkedSpool = $derived(linked ? spools?.find((s) => s.id === linked.spool_id) : undefined);

  // The tag's fields in the shape Materials keeps a custom material in.
  const customMaterial = (): Values => {
    const out: Values = {
      name: String(main.material_name ?? main.material_type ?? 'OpenPrintTag'),
      class: String(main.material_class ?? 'FFF'),
    };
    const num = (k: string) => (typeof main[k] === 'number' ? (main[k] as number) : undefined);
    const put = (k: string, v: unknown) => {
      if (v !== undefined && v !== null && v !== '') out[k] = v;
    };
    const int = (v?: number) => (v === undefined ? undefined : Math.round(v));
    put('brand_name', main.brand_name);
    put('type', main.material_type);
    put('abbreviation', main.material_abbreviation);
    put('color_rgba', main.primary_color);
    put('diameter_um', int(num('filament_diameter') !== undefined ? num('filament_diameter')! * 1000 : undefined));
    put('density', num('density'));
    put('min_print_temp', int(num('min_print_temperature')));
    put('max_print_temp', int(num('max_print_temperature')));
    put('preheat_temp', int(num('preheat_temperature')));
    put('min_bed_temp', int(num('min_bed_temperature')));
    put('max_bed_temp', int(num('max_bed_temperature')));
    put('chamber_temp', int(num('chamber_temperature')));
    put('min_chamber_temp', int(num('min_chamber_temperature')));
    put('max_chamber_temp', int(num('max_chamber_temperature')));
    put('drying_temp', int(num('drying_temperature')));
    put('drying_time_min', int(num('drying_time')));
    put('min_nozzle_diameter', num('min_nozzle_diameter'));
    put('transmission_distance', num('transmission_distance'));
    put('hardness_shore_a', num('hardness_shore_a'));
    put('hardness_shore_d', num('hardness_shore_d'));
    put('ral_code', main.primary_color_ral);
    const second = [0, 1, 2, 3, 4].map((i) => main[`secondary_color_${i}`]).filter((c) => typeof c === 'string');
    if (second.length) out.secondary_colors = second;
    const strs = (v: unknown) => (Array.isArray(v) ? v.filter((x) => typeof x === 'string') : []);
    if (strs(main.certifications).length) out.certifications = strs(main.certifications);
    if (strs(main.tags).length) out.tags = strs(main.tags);
    return out;
  };

  // The UID of the chip the editor stands for; a loaded file names none.
  const chipUid = () => (st?.tag && st.tag.source !== 'file' ? st.tag.uid : undefined);

  // The line a spool's notes name its tag by.
  const tagNote = (key: string) => {
    const uid = chipUid();
    const uuid = key.startsWith('uid-') ? undefined : key;
    return `NFC-Tag: ${[uid ?? (uuid ? undefined : key.slice(4)), uuid].filter(Boolean).join(' · ')}`;
  };

  // The fields to keep with a link; a blank tag must not replace saved ones.
  const tagData = () => (main.material_type || main.material_name ? { main, aux, uid: chipUid() } : undefined);

  // Keeps what a linked tag holds, so the editor can be filled without it.
  const keepTag = async () => {
    if (!linkKey || !linked) return;
    try {
      await api.putLink(linkKey, linked.spool_id, tagData());
      loadMaterials();
    } catch (thrown) {
      failed(thrown);
    }
  };

  const addSpool = async (): Promise<number | undefined> => {
    if (!linkKey) {
      say(t('openprinttag.mat.noKey'), true);
      return undefined;
    }
    try {
      let uuid = typeof main.material_uuid === 'string' ? main.material_uuid : '';
      if (!uuid) uuid = (await api.uuids(main)).uuids.material_uuid ?? '';
      let custom = false;
      try {
        if (!uuid) throw new Error('no uuid');
        await api.material(uuid);
      } catch {
        // Not in the catalogue: keep the tag's material as a custom material.
        uuid = (await api.createMaterial(customMaterial())).uuid;
        custom = true;
      }
      const full = (main.actual_netto_full_weight ?? main.nominal_netto_full_weight) as number | undefined;
      const draft: Values = { material_uuid: uuid, quantity: 1, notes: tagNote(linkKey) };
      if (!custom && typeof main.package_uuid === 'string') draft.package_uuid = main.package_uuid;
      if (full !== undefined) draft.full_weight_g = full;
      if (typeof main.empty_container_weight === 'number') draft.empty_weight_g = main.empty_container_weight;
      if (typeof main.actual_full_length === 'number') draft.length_mm = Math.round(main.actual_full_length);
      if (remaining !== undefined) draft.remaining_weight_g = Math.max(0, remaining);
      const added = await api.addSpool(draft);
      const id = added.ids[0];
      if (id === undefined) return undefined;
      await api.putLink(linkKey, id, tagData());
      say(t('openprinttag.mat.added', { id }));
      loadMaterials();
      return id;
    } catch (thrown) {
      failed(thrown);
      return undefined;
    }
  };

  // ---------------------------------------------------------- printer slot --
  const toolLabel = (tool: Tool) => {
    const n = Number(tool.id.split('.')[1] ?? tool.id.split('.')[0]) + 1;
    const what = tool.assignment?.material_name || tool.assignment?.abbreviation || tool.reported?.abbreviation;
    return `${tool.kind === 'slot' ? t('openprinttag.slot.slot') : t('openprinttag.slot.tool')} ${n}${what ? ` · ${what}` : ''}`;
  };
  // "Printer · Slot 1" for a spool on a printer, "" for one that is not.
  const placeOf = (spool: Spool) => {
    const on = spool.tool;
    if (!on || on.gone) return '';
    const [head, sub] = on.tool_id.split('.');
    const where = `${t(sub === undefined ? 'openprinttag.slot.tool' : 'openprinttag.slot.slot')} ${String(Number(sub ?? head) + 1)}`;
    const name = allPrinters.find((p) => p.id === on.device_id)?.name;
    return name ? `${name} · ${where}` : where;
  };
  const grams = (g: number | undefined) => (g === undefined ? '?' : Math.round(g));
  const spoolOption = (s: Spool) => {
    const left = s.remaining_weight_g === undefined ? '' : `, ${String(grams(s.remaining_weight_g))} g`;
    const place = placeOf(s);
    return `#${s.id} ${s.brand_name} ${s.material_name} (${s.type}${left})${place ? ` · ${place}` : ''}`;
  };
  const reasonText = (reason: string) => {
    const k = `openprinttag.slot.reason.${reason}`;
    const v = t(k);
    return v === k ? reason : v;
  };
  const slotTool = $derived(tools.find((x) => x.id === slot));
  const target = $derived(linked?.spool_id ?? (pickSpool ? Number(pickSpool) : undefined));

  // Puts the spool on the chosen slot, then moves on to the next free one.
  const assignTo = async (spoolId: number | undefined) => {
    if (spoolId === undefined || !printerId || !slot) return;
    try {
      await api.assignTool(printerId, slot, spoolId);
      const printer = printers.find((p) => p.id === printerId);
      say(t('openprinttag.slot.done', { id: spoolId, slot: toolLabel(slotTool ?? { id: slot, kind: 'slot', assignment: null, reported: null, assign: '' }), printer: printer?.name ?? '' }));
      const at = tools.findIndex((x) => x.id === slot);
      const next = tools.slice(at + 1).find((x) => !x.assign);
      await loadTools(printerId);
      slot = next?.id ?? '';
      loadMaterials();
    } catch (thrown) {
      failed(thrown);
    }
  };
  const addAndAssign = async () => assignTo(await addSpool());

  const linkTo = async () => {
    if (!linkKey || !pickSpool) return say(t('openprinttag.mat.noKey'), true);
    try {
      const id = Number(pickSpool);
      await api.putLink(linkKey, id, tagData());
      const s = spools?.find((x) => x.id === id);
      // Materials refuses a change to a spool on a printer; the link holds anyway.
      if (s && !s.tool && !s.notes?.includes(linkKey)) {
        const notes = [s.notes, tagNote(linkKey)].filter(Boolean).join('\n');
        await api.patchSpool(id, { notes }).catch(() => undefined);
      }
      loadMaterials();
    } catch (thrown) {
      failed(thrown);
    }
  };

  const unlink = async () => {
    if (!linkKey) return;
    try {
      await api.deleteLink(linkKey);
      loadMaterials();
    } catch (thrown) {
      failed(thrown);
    }
  };

  // Materials counts the filament a spool on a printer slot uses. This takes
  // that weight left over to the tag: consumed = full weight - weight left.
  const pullRemaining = async (write: boolean) => {
    const full = (main.actual_netto_full_weight ?? main.nominal_netto_full_weight ?? linkedSpool?.full_weight_g) as
      | number
      | undefined;
    const left = linkedSpool?.remaining_weight_g;
    if (full === undefined || left === undefined) return say(t('openprinttag.mat.pullNone'), true);
    aux = { ...aux, consumed_weight: Math.max(0, Math.round((full - left) * 10) / 10) };
    changed();
    if (write) await writeTag();
    else say(t('openprinttag.mat.pulled', { weight: grams(left) }));
  };

  const syncRemaining = async () => {
    if (!linked || remaining === undefined) return;
    try {
      await api.patchSpool(linked.spool_id, { remaining_weight_g: Math.max(0, remaining) });
      say(t('openprinttag.mat.synced'));
      loadMaterials();
    } catch (thrown) {
      failed(thrown);
    }
  };

  // The weight left is what Materials counts, not what the tag held.
  const takeWeight = (s: Spool) => {
    const full = (main.actual_netto_full_weight ?? main.nominal_netto_full_weight ?? s.full_weight_g) as number | undefined;
    if (full !== undefined && s.remaining_weight_g !== undefined) {
      aux = { ...aux, consumed_weight: Math.max(0, Math.round((full - s.remaining_weight_g) * 10) / 10) };
    }
  };

  // Loads a spool picked in the list: its saved tag, or else what Materials
  // knows of it, ready to write. Works without a tag.
  const fillFromSpool = async (id: number) => {
    const s = spools?.find((x) => x.id === id);
    if (!s || busy) return;
    const [key, saved] =
      Object.entries(links)
        .filter(([, l]) => l.spool_id === s.id)
        .sort(([, x], [, y]) => y.updated.localeCompare(x.updated))[0] ?? [];
    const keyUid = key?.startsWith('uid-') ? key.slice(4).toUpperCase() : undefined;
    // A tag just read and linked to no spool yet stays the one to write and
    // link; otherwise the editor moves to the spool's own tag.
    const inHand = st?.tag?.source === 'tag' && !linked;
    const instance = inHand ? main.instance_uuid : (saved?.tag?.main.instance_uuid ?? (keyUid ? undefined : key));
    if (!inHand) {
      await act(() => api.newData(saved?.tag?.uid ?? keyUid));
      if (fault || !st?.tag) return;
    }
    loaded = true;
    const done = () => {
      if (instance) main.instance_uuid = instance;
      else delete main.instance_uuid;
      takeWeight(s);
      say(t('openprinttag.mat.filled', { id: s.id }));
      changed();
    };
    if (saved?.tag) {
      const tag = $state.snapshot(saved.tag);
      main = tag.main;
      aux = tag.aux;
      done();
      return;
    }
    const next: Values = { material_class: 'FFF' };
    const put = (k: string, v: unknown) => {
      if (v !== undefined && v !== null && v !== '' && byName[k]) next[k] = v;
    };
    put('material_class', s.class || 'FFF');
    put('material_type', s.type);
    put('material_name', s.material_name);
    put('brand_name', s.brand_name);
    if (s.color_rgba) {
      const c = s.color_rgba.replace(/^#?/, '#').toLowerCase();
      put('primary_color', c.length === 7 ? `${c}ff` : c);
    }
    put('density', s.density);
    if (s.diameter_um) put('filament_diameter', s.diameter_um / 1000);
    put('actual_netto_full_weight', s.full_weight_g);
    put('empty_container_weight', s.empty_weight_g);
    put('actual_full_length', s.length_mm);
    if (/^[0-9a-f-]{36}$/i.test(s.material_uuid)) put('material_uuid', s.material_uuid);
    if (s.package_uuid && /^[0-9a-f-]{36}$/i.test(s.package_uuid)) put('package_uuid', s.package_uuid);
    main = next;
    aux = {};
    done();
  };

  const writeTag = async () => {
    await act(() => api.write({ main, aux }, sameTag));
  };

  // After a write the editor keeps its data; link the written tag when a
  // spool was picked and the tag had no link yet.
  const busy = $derived(!!st?.job.running);
  const holdText = $derived(st?.job.running && (st.job.kind === 'read' || st.job.kind === 'write'));
</script>

<div class="flex flex-col gap-4">
  <PageHeader title={t('openprinttag.page.title')} />

  {#if fault}<FaultAlert {fault} />{/if}
  {#if notice}
    <Alert variant={notice.bad ? 'destructive' : 'success'}><AlertDescription>{notice.text}</AlertDescription></Alert>
  {/if}

  <div class="grid gap-4 lg:grid-cols-[320px_1fr]">
    <div class="flex min-w-0 flex-col gap-4">
      <!-- connection -->
      <Card>
        <CardHeader>
          <CardTitle class="flex flex-wrap items-center justify-between gap-2">
            {t('openprinttag.conn.title')}
            {#if st?.connected}
              <Badge variant="success" class="max-w-full min-w-0" title={t('openprinttag.conn.connected', { transport: st.transport ?? '' })}>
                <span class="min-w-0 truncate">{t('openprinttag.conn.connected', { transport: st.transport ?? '' })}</span>
              </Badge>
            {:else}
              <Badge variant="outline">{t('openprinttag.conn.disconnected')}</Badge>
            {/if}
          </CardTitle>
        </CardHeader>
        <CardContent class="flex flex-col gap-3">
          <div class="grid grid-cols-2 gap-1 rounded-md border p-1">
            <Button class={WRAP} size="sm" variant={mode === 'usb' ? 'default' : 'ghost'} onclick={() => (mode = 'usb')}>{t('openprinttag.conn.usb')}</Button>
            <Button class={WRAP} size="sm" variant={mode === 'ble' ? 'default' : 'ghost'} onclick={() => (mode = 'ble')}>{t('openprinttag.conn.ble')}</Button>
          </div>
          {#if mode === 'usb'}
            <label class="text-xs text-muted-foreground" for="opt-port">{t('openprinttag.conn.port')}</label>
            <div class="flex gap-2">
              <select id="opt-port" class="h-9 min-w-0 flex-1 rounded-md border border-input bg-background px-2 text-sm" bind:value={port}>
                {#each ports as p (p.port)}
                  <option value={p.port}>{p.port}{p.flipper ? ' · Flipper' : ` · ${p.description}`}</option>
                {:else}
                  <option value="">{t('openprinttag.conn.none')}</option>
                {/each}
              </select>
              <Button class={WRAP} size="sm" variant="secondary" onclick={() => api.ports().then((r) => (ports = r.ports), failed)}>{t('openprinttag.conn.refresh')}</Button>
            </div>
          {:else}
            <label class="text-xs text-muted-foreground" for="opt-ble">{t('openprinttag.conn.device')}</label>
            <div class="flex gap-2">
              <select id="opt-ble" class="h-9 min-w-0 flex-1 rounded-md border border-input bg-background px-2 text-sm" bind:value={bleAddr}>
                {#each bles as d (d.address)}
                  <option value={d.address}>{d.name}{d.flipper ? ' ★' : ''} [{d.address}] ({d.rssi ?? '?'} dBm)</option>
                {:else}
                  <option value="">{t('openprinttag.conn.none')}</option>
                {/each}
              </select>
              <Button class={WRAP} size="sm" variant="secondary" pending={scanning} onclick={scan}>{scanning ? t('openprinttag.conn.scanning') : t('openprinttag.conn.scan')}</Button>
            </div>
            {#if st?.can_pair}
              <p class="text-xs text-muted-foreground">{t('openprinttag.conn.bleHintPair')}</p>
              {#if st.pin_wanted}
                <p class="text-xs font-medium">{t('openprinttag.conn.pin')}</p>
                <form class="flex gap-2" onsubmit={(e) => { e.preventDefault(); sendPin(); }}>
                  <input
                    class="h-9 min-w-0 flex-1 rounded-md border border-input bg-background px-2 text-lg tracking-widest"
                    inputmode="numeric" autocomplete="one-time-code" maxlength="6" placeholder="000000"
                    aria-label={t('openprinttag.conn.pin')} bind:value={pin} />
                  <Button type="submit" disabled={pin.length === 0}>{t('openprinttag.conn.pinSend')}</Button>
                </form>
              {:else if busy && st.job.kind === 'pair'}
                <p class="text-xs">{t('openprinttag.conn.pairing')}</p>
              {/if}
            {:else}
              <p class="text-xs text-muted-foreground">{t('openprinttag.conn.bleHint')}</p>
            {/if}
          {/if}
          {#if lastDevice && !st?.connected}
            <Button class={WRAP} variant="secondary" disabled={busy} onclick={reconnect}>{t('openprinttag.conn.reconnect', { device: lastDevice })}</Button>
          {/if}
          <div class="flex flex-wrap gap-2">
            <Button pending={busy && st?.job.kind === 'connect'} disabled={busy} onclick={connect}>{t('openprinttag.conn.connect')}</Button>
            {#if mode === 'ble' && st?.can_pair}
              <Button variant="secondary" pending={busy && st?.job.kind === 'pair'} disabled={busy || !bleAddr} onclick={pair}>{t('openprinttag.conn.pair')}</Button>
            {/if}
            <Button variant="secondary" disabled={!st?.connected} onclick={() => act(api.disconnect)}>{t('openprinttag.conn.disconnect')}</Button>
          </div>
          {#if st?.status && !st.connected}<p class="text-xs text-muted-foreground">{statusText(st.status)}</p>{/if}
          {#if !st?.connected}
            <p class="text-xs text-muted-foreground">
              {t('openprinttag.conn.appHint')}
              <a class="underline" href="https://fynnoverse.github.io/openprinttag-flipper/" target="_blank" rel="noreferrer">{t('openprinttag.conn.appLink')}</a>
            </p>
          {/if}
          {#if st?.bridge}
            <div class="flex flex-wrap items-center gap-2 text-xs">
              {#if st.bridge.attached}
                <Badge variant="success">{t('openprinttag.bridge.active')}</Badge>
                <span class="min-w-0 text-muted-foreground">{t('openprinttag.bridge.activeText', { name: (st.transport ?? '').replace(/^bridge:/, '') })}</span>
              {:else if st.bridge.enabled}
                <Badge variant="outline">{t('openprinttag.bridge.ready')}</Badge>
                <span class="min-w-0 text-muted-foreground">{t('openprinttag.bridge.readyText')}</span>
              {:else}
                <Badge variant="outline">{t('openprinttag.bridge.off')}</Badge>
                <span class="min-w-0 text-muted-foreground">{t('openprinttag.bridge.offText')}</span>
              {/if}
            </div>
          {/if}
          <p class="text-xs text-muted-foreground">{t('openprinttag.conn.bridgeHint')}</p>
          <p class="text-xs font-medium">{t('openprinttag.conn.bridgeAddress')}</p>
          <div class="flex gap-2">
            <Input
              class="flex-1 font-mono"
              readonly value={moduleAddress} aria-label={t('openprinttag.conn.bridgeAddress')}
              onfocus={(e: FocusEvent) => (e.currentTarget as HTMLInputElement).select()} />
            <Button variant="secondary" onclick={copyAddress}>{addressCopied ? t('openprinttag.conn.copied') : t('openprinttag.conn.copy')}</Button>
          </div>
        </CardContent>
      </Card>

      <!-- tag actions -->
      <Card>
        <CardHeader><CardTitle>{t('openprinttag.tag.title')}</CardTitle></CardHeader>
        <CardContent class="flex flex-col gap-2">
          {#if holdText}
            <Alert variant="info"><AlertDescription>{st?.status && st.status !== 'connected' ? statusText(st.status) : t('openprinttag.tag.hold')}</AlertDescription></Alert>
            <Button variant="secondary" onclick={() => act(api.cancel)}>{t('openprinttag.tag.cancel')}</Button>
          {:else}
            <Button disabled={!st?.connected || busy} onclick={() => act(api.read)}>{t('openprinttag.tag.read')}</Button>
            <Button disabled={!st?.connected || busy || !st?.tag} onclick={writeTag}>{t('openprinttag.tag.write')}</Button>
          {/if}
          <label class="flex items-start gap-2 text-xs text-muted-foreground">
            <input type="checkbox" bind:checked={sameTag} />
            {t('openprinttag.tag.same')}
          </label>
          <hr class="my-1" />
          <Button variant="secondary" onclick={startNew}>{t('openprinttag.tag.new')}</Button>
          <label class="cursor-pointer rounded-md border px-3 py-2 text-center text-sm font-medium">
            {t('openprinttag.tag.import')}
            <input
              type="file"
              accept=".bin,.nfc"
              class="hidden"
              onchange={(e) => {
                const f = e.currentTarget.files?.[0];
                if (f) void importFile(f);
                e.currentTarget.value = '';
              }}
            />
          </label>
          <Button variant="secondary" disabled={!st?.tag} onclick={exportBin}>{t('openprinttag.tag.export')}</Button>

          {#if st?.tag}
            <dl class="mt-2 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-xs">
              <dt class="text-muted-foreground">{t('openprinttag.tag.source')}</dt>
              <dd>{t(`openprinttag.tag.src.${st.tag.source}`)}</dd>
              <dt class="text-muted-foreground">{t('openprinttag.tag.uid')}</dt>
              <dd class="min-w-0 font-mono break-all">{st.tag.uid ?? '–'}</dd>
              <dt class="text-muted-foreground">{t('openprinttag.tag.size')}</dt>
              <dd>{st.tag.size ? `${st.tag.size} B (${st.tag.block_count} × ${st.tag.block_size})` : '320 B (SLIX2)'}</dd>
            </dl>
            {#each [['main', preview?.regions?.main], ['aux', preview?.regions?.aux]] as const as [n, r] (n)}
              <div class="text-xs">
                <div class="text-muted-foreground">{t(`openprinttag.tag.${n}`)}</div>
                <div class="my-0.5 h-2 overflow-hidden rounded-full border bg-muted">
                  <div class={['h-full', pct(r) >= 100 ? 'bg-destructive' : 'bg-primary']} style:width="{pct(r)}%"></div>
                </div>
                <div>{r ? `${r.used_size} / ${r.size} B` : '–'}</div>
              </div>
            {/each}
          {/if}
        </CardContent>
      </Card>

      <!-- materials -->
      <Card>
        <CardHeader><CardTitle>{t('openprinttag.mat.title')}</CardTitle></CardHeader>
        <CardContent class="flex flex-col gap-2 text-sm">
          {#if materialsMissing}
            <p class="text-xs text-muted-foreground">{t('openprinttag.mat.missing')}</p>
          {:else}
            {#if st?.tag}
              {#if linked}
                <p>{t('openprinttag.mat.linked', { id: linked.spool_id })}
                  {#if linkedSpool}<span class="text-muted-foreground"> · {linkedSpool.brand_name} {linkedSpool.material_name} · {grams(linkedSpool.remaining_weight_g)} g</span>{/if}
                </p>
                {#if linkedSpool}
                  {#if placeOf(linkedSpool)}
                    <p class="text-xs font-medium">{t('openprinttag.mat.place', { place: placeOf(linkedSpool) })}</p>
                  {/if}
                  <p class="text-xs text-muted-foreground">
                    {t('openprinttag.mat.compare', { tag: remaining ?? '?', materials: grams(linkedSpool.remaining_weight_g) })}
                  </p>
                {/if}
                <Button class={WRAP} size="sm" disabled={remaining === undefined} onclick={syncRemaining}>{t('openprinttag.mat.sync')}</Button>
                <Button class={WRAP} size="sm" disabled={linkedSpool?.remaining_weight_g === undefined} onclick={() => pullRemaining(false)}>{t('openprinttag.mat.pull')}</Button>
                <Button class={WRAP} size="sm" variant="secondary" disabled={linkedSpool?.remaining_weight_g === undefined || busy} onclick={() => pullRemaining(true)}>{t('openprinttag.mat.pullWrite')}</Button>
                <Button class={WRAP} size="sm" variant="secondary" onclick={unlink}>{t('openprinttag.mat.unlink')}</Button>
              {:else}
                <p class="text-xs text-muted-foreground">{t('openprinttag.mat.notLinked')}</p>
                <Button class={WRAP} size="sm" disabled={!linkKey} onclick={addSpool}>{t('openprinttag.mat.add')}</Button>
              {/if}
            {/if}
            <select class="h-9 w-full min-w-0 rounded-md border border-input bg-background px-2 text-sm"
              bind:value={pickSpool}
              disabled={busy}
              onchange={(e) => void fillFromSpool(Number(e.currentTarget.value))}>
              <option value="">{t('openprinttag.mat.pick')}</option>
              {#each spools ?? [] as s (s.id)}
                <option value={String(s.id)}>{spoolOption(s)}</option>
              {/each}
            </select>
            <div class="flex flex-wrap gap-2">
              {#if st?.tag && !linked}
                <Button class={WRAP} size="sm" variant="secondary" disabled={!pickSpool || !linkKey} onclick={linkTo}>{t('openprinttag.mat.link')}</Button>
              {/if}
            </div>

            {#if printers.length}
              <div class="mt-2 flex flex-col gap-2 border-t pt-3">
                <div class="text-xs font-medium text-muted-foreground">{t('openprinttag.slot.title')}</div>
                <select class="h-9 w-full min-w-0 rounded-md border border-input bg-background px-2 text-sm" bind:value={printerId}>
                  {#each printers as p (p.id)}
                    <option value={p.id}>{p.name}{p.state ? ` (${p.state})` : ''}</option>
                  {/each}
                </select>
                <select class="h-9 w-full min-w-0 rounded-md border border-input bg-background px-2 text-sm" bind:value={slot}>
                  <option value="">{t('openprinttag.slot.pick')}</option>
                  {#each tools as tool (tool.id)}
                    <option value={tool.id} disabled={!!tool.assign}>{toolLabel(tool)}{tool.assign ? ` – ${reasonText(tool.assign)}` : ''}</option>
                  {/each}
                </select>
                <Button class={WRAP} size="sm" disabled={target === undefined || !slot || !!slotTool?.assign} onclick={() => assignTo(target)}>
                  {t('openprinttag.slot.assign')}
                </Button>
                {#if st?.tag && !linked}
                  <Button class={WRAP} size="sm" variant="secondary" disabled={!linkKey || !slot || !!slotTool?.assign} onclick={addAndAssign}>
                    {t('openprinttag.slot.addAssign')}
                  </Button>
                {/if}
              </div>
            {/if}
          {/if}
        </CardContent>
      </Card>
    </div>

    <!-- editor -->
    <div class="flex min-w-0 flex-col gap-4">
      {#if !st?.tag || !schema}
        <Card>
          <CardHeader><CardTitle>{t('openprinttag.empty.title')}</CardTitle></CardHeader>
          <CardContent><p class="text-sm text-muted-foreground">{t('openprinttag.empty.body')}</p></CardContent>
        </Card>
      {:else}
        <Card>
          <CardContent class="flex items-center gap-4">
            <div class="size-14 shrink-0 rounded-full border" style:background={swatch}></div>
            <div class="min-w-0 flex-1">
              <div class="truncate text-lg font-semibold">{main.material_name ?? t('openprinttag.tag.unnamed')}</div>
              <div class="text-sm text-muted-foreground">{[main.brand_name, main.material_type, main.material_class].filter(Boolean).join(' · ')}</div>
            </div>
            <div class="text-right">
              <div class="text-2xl font-bold">{remaining !== undefined ? `${remaining} g` : '–'}</div>
              <div class="text-xs text-muted-foreground">{t('openprinttag.tag.remaining')}</div>
            </div>
          </CardContent>
        </Card>

        {#each preview?.validation?.errors ?? [] as e (e)}
          <Alert variant="destructive"><AlertDescription>{e}</AlertDescription></Alert>
        {/each}
        {#if missing.length}
          <Alert variant="warning">
            <AlertDescription>{t('openprinttag.edit.recommended', { list: missing.map((n) => { const k = `openprinttag.field.${n}`; const v = t(k); return v === k ? n : v; }).join(', ') })}</AlertDescription>
          </Alert>
        {/if}

        {#each grouped as [key, defs] (key)}
          <Card>
            <CardHeader>
              <CardTitle class="flex flex-wrap items-center justify-between gap-2">
                {t(`openprinttag.group.${key}`)}
                {#if key === 'material'}
                  <Button class={WRAP} size="sm" variant="secondary" onclick={applyDefaults}>{t('openprinttag.edit.defaults')}</Button>
                {:else if key === 'ids'}
                  <Button class={WRAP} size="sm" variant="secondary" onclick={deriveUuids}>{t('openprinttag.edit.uuids')}</Button>
                {/if}
              </CardTitle>
            </CardHeader>
            <CardContent class="grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-x-4 gap-y-3">
              {#each defs as def (def.name)}
                <FieldInput
                  {def}
                  values={main}
                  categories={schema.tag_categories}
                  onchange={edited}
                  suggestions={def.name === 'brand_name' ? brandOptions : def.name === 'material_name' ? nameOptions : undefined}
                />
              {/each}
            </CardContent>
          </Card>
        {/each}

        <Card>
          <CardHeader><CardTitle>{t('openprinttag.group.aux')}</CardTitle></CardHeader>
          <CardContent class="grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-x-4 gap-y-3">
            {#each schema.aux as def (def.name)}
              <FieldInput {def} values={aux} categories={schema.tag_categories} onchange={changed} />
            {/each}
          </CardContent>
        </Card>

        {#if Object.keys(preview?.main_unknown ?? {}).length || Object.keys(preview?.aux_unknown ?? {}).length}
          <Card>
            <CardHeader><CardTitle>{t('openprinttag.edit.unknown')}</CardTitle></CardHeader>
            <CardContent class="overflow-x-auto font-mono text-xs whitespace-pre">
              {Object.entries({ ...preview?.main_unknown, ...preview?.aux_unknown }).map(([k, v]) => `CBOR ${k} → ${JSON.stringify(v)}`).join('\n')}
            </CardContent>
          </Card>
        {/if}
      {/if}
    </div>
  </div>
</div>
