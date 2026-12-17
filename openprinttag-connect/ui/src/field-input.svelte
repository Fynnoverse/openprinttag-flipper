<script lang="ts">
  // One OpenPrintTag field. `values` is the region's object; the field writes
  // its value under its name and deletes it when the input is emptied.
  import type { FieldDef, Values } from './api';
  import { heldHost } from './host';

  interface Props {
    def: FieldDef;
    values: Values;
    categories: Record<string, string>;
    onchange: (name: string) => void;
    // Suggestions for a text field; anything else typed is kept as it is.
    suggestions?: string[] | undefined;
  }
  let { def, values, categories, onchange, suggestions }: Props = $props();
  const t = heldHost().t;

  const id = $derived(`opt-${def.name}`);
  const value = $derived(values[def.name]);
  const label = $derived.by(() => {
    const key = `openprinttag.field.${def.name}`;
    const text = t(key);
    return text === key ? def.name.replace(/_/g, ' ') : text;
  });
  const unit = $derived(def.unit === 'degree_celsius' || def.unit === 'C' ? '°C' : (def.unit ?? ''));

  const set = (v: unknown) => {
    if (v === undefined || v === '' || (Array.isArray(v) && v.length === 0) || Number.isNaN(v)) {
      delete values[def.name];
    } else {
      values[def.name] = v;
    }
    onchange(def.name);
  };

  const asText = (v: unknown) => (v === undefined || v === null ? '' : String(v));
  const dayOf = (v: unknown) => (typeof v === 'number' ? new Date(v * 1000).toISOString().slice(0, 10) : '');

  let filter = $state('');
  const chosen = $derived(new Set(Array.isArray(value) ? (value as unknown[]).map(String) : []));
  const groupsOf = $derived.by(() => {
    const out: Record<string, NonNullable<FieldDef['items']>> = {};
    for (const it of def.items ?? []) (out[it.category ?? ''] ??= []).push(it);
    return Object.entries(out);
  });
  const toggle = (name: string) => {
    const now = Array.isArray(value) ? [...(value as unknown[])] : [];
    const at = now.findIndex((x) => String(x) === name);
    if (at >= 0) now.splice(at, 1);
    else if (!def.max_length || now.length < def.max_length) now.push(name);
    set(now);
  };

  const hex = $derived(typeof value === 'string' ? value : '');
  const lab = $derived(Array.isArray(value) ? (value as number[]) : []);
  const setLab = (i: number, raw: string) => {
    const next = [0, 1, 2].map((j) => (j === i ? raw : lab[j] === undefined ? '' : String(lab[j])));
    if (next.every((x) => x === '')) set(undefined);
    else set(next.map((x) => Number(x || 0)));
  };
</script>

<div
  class={[
    'flex min-w-0 flex-col gap-1',
    (def.type === 'enum_array' || def.type === 'uuid') && 'col-span-full',
  ]}
>
  <label for={id} class="flex items-baseline justify-between gap-2 text-xs font-medium">
    <span>{label}{#if def.required === true}<span class="text-destructive"> *</span>{/if}</span>
    {#if def.max_length && def.type === 'string'}
      <span class="font-normal text-muted-foreground">{new TextEncoder().encode(asText(value)).length}/{def.max_length}</span>
    {/if}
  </label>

  {#if def.type === 'enum'}
    <select
      {id}
      class="h-9 rounded-md border border-input bg-background px-2 text-sm"
      value={asText(value)}
      onchange={(e) => {
        const v = e.currentTarget.value;
        set(v === '' ? undefined : /^\d+$/.test(v) && !(def.items ?? []).some((i) => i.name === v) ? Number(v) : v);
      }}
    >
      <option value="">–</option>
      {#each def.items ?? [] as it (it.name)}
        <option value={it.name}>{it.label && it.label !== it.name ? `${it.name} – ${it.label}` : it.name}</option>
      {/each}
      {#if value !== undefined && !(def.items ?? []).some((i) => i.name === String(value))}
        <option value={asText(value)}>#{asText(value)}</option>
      {/if}
    </select>
  {:else if def.type === 'enum_array'}
    {#if (def.items?.length ?? 0) > 12}
      <input
        class="h-8 max-w-64 rounded-md border border-input bg-background px-2 text-sm"
        placeholder={t('openprinttag.edit.filter')}
        bind:value={filter}
      />
    {/if}
    {#each groupsOf as [cat, items] (cat)}
      {#if cat}
        <div class="mt-1 text-[11px] uppercase tracking-wide text-muted-foreground">{categories[cat] ?? cat}</div>
      {/if}
      <div class="flex flex-wrap gap-1.5">
        {#each items as it (it.name)}
          {#if !filter || (it.label ?? it.name).toLowerCase().includes(filter.toLowerCase())}
            <button
              type="button"
              title={it.description ?? it.name}
              aria-pressed={chosen.has(it.name)}
              class={[
                'rounded-full border px-2.5 py-0.5 text-xs',
                chosen.has(it.name) ? 'border-primary bg-primary text-primary-foreground' : 'border-input bg-background',
              ]}
              onclick={() => toggle(it.name)}>{it.label ?? it.name}</button
            >
          {/if}
        {/each}
      </div>
    {/each}
  {:else if def.type === 'color_rgba'}
    <div class="flex items-center gap-2">
      <input
        type="color"
        class="h-9 w-12 shrink-0 rounded-md border border-input bg-background p-0.5"
        value={hex ? hex.slice(0, 7) : '#000000'}
        oninput={(e) => set(e.currentTarget.value + (hex.length === 9 ? hex.slice(7) : ''))}
      />
      <input
        {id}
        class="h-9 min-w-0 flex-1 rounded-md border border-input bg-background px-2 font-mono text-sm"
        placeholder="#rrggbb[aa]"
        value={hex}
        onchange={(e) => set(e.currentTarget.value.trim().toLowerCase() || undefined)}
      />
    </div>
  {:else if def.type === 'color_lab'}
    <div class="grid grid-cols-3 gap-1.5">
      {#each ['L*', 'a*', 'b*'] as p, i (p)}
        <input
          id={i === 0 ? id : undefined}
          type="number"
          step="any"
          placeholder={p}
          class="h-9 min-w-0 rounded-md border border-input bg-background px-2 text-sm"
          value={lab[i] ?? ''}
          onchange={(e) => setLab(i, e.currentTarget.value)}
        />
      {/each}
    </div>
  {:else if def.type === 'timestamp'}
    <input
      {id}
      type="date"
      class="h-9 rounded-md border border-input bg-background px-2 text-sm"
      value={dayOf(value)}
      onchange={(e) => {
        const day = e.currentTarget.value;
        if (!day) set(undefined);
        else if (day !== dayOf(value)) set(Math.floor(Date.parse(`${day}T00:00:00Z`) / 1000));
      }}
    />
  {:else}
    <div class="flex items-center gap-2">
      <input
        {id}
        type={def.type === 'int' || def.type === 'number' ? 'number' : 'text'}
        step={def.type === 'int' ? '1' : 'any'}
        min={def.min}
        max={def.max}
        maxlength={def.type === 'string' ? def.max_length : undefined}
        list={suggestions ? `${id}-list` : undefined}
        autocomplete={suggestions ? 'off' : undefined}
        class={[
          'h-9 min-w-0 flex-1 rounded-md border border-input bg-background px-2 text-sm',
          def.type === 'uuid' && 'font-mono',
        ]}
        value={asText(value)}
        onchange={(e) => {
          const raw = e.currentTarget.value.trim();
          if (raw === '') set(undefined);
          else if (def.type === 'int') set(parseInt(raw, 10));
          else if (def.type === 'number') set(parseFloat(raw));
          else set(raw);
        }}
      />
      {#if unit}<span class="text-xs whitespace-nowrap text-muted-foreground">{unit}</span>{/if}
      {#if suggestions}
        <datalist id="{id}-list">
          {#each suggestions as s (s)}<option value={s}></option>{/each}
        </datalist>
      {/if}
    </div>
  {/if}
</div>
