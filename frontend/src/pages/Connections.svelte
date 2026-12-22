<script lang="ts">
  import { ConnectionsService } from '../../bindings/github.com/surikata3k/periscope';
  import type { Connection } from '../../bindings/github.com/surikata3k/periscope/models';
  import { Dialogs } from '@wailsio/runtime';
  import Icon from '../lib/Icon.svelte';
  import { errText } from '../lib/util';

  let { active }: { active: boolean } = $props();

  let rows = $state<Connection[]>([]);
  let error = $state('');
  let filter = $state('');
  let view = $state<'listening' | 'established' | 'all'>('listening');
  let proto = $state<'all' | 'tcp' | 'udp'>('all');
  let auto = $state(true);
  let updated = $state<Date | null>(null);

  async function load() {
    try {
      rows = (await ConnectionsService.List()) ?? [];
      updated = new Date();
      error = '';
    } catch (e) {
      error = errText(e);
    }
  }

  $effect(() => {
    if (!active) return;
    load();
    if (!auto) return;
    const t = setInterval(load, 3000);
    return () => clearInterval(t);
  });

  async function endProcess(c: Connection) {
    const answer = await Dialogs.Question({
      Title: 'End process?',
      Message: `End ${c.process || 'process'} (PID ${c.pid})? Unsaved work in that program will be lost.`,
      Buttons: [{ Label: 'End process' }, { Label: 'Cancel', IsCancel: true, IsDefault: true }],
    });
    if (answer !== 'End process') return;
    try {
      await ConnectionsService.EndProcess(c.pid);
      load();
    } catch (e) {
      Dialogs.Error({ Title: 'Could not end process', Message: errText(e) });
    }
  }

  let shown = $derived.by(() => {
    const q = filter.trim().toLowerCase();
    return rows.filter((c) => {
      const isUdp = c.proto.startsWith('UDP');
      if (proto === 'tcp' && isUdp) return false;
      if (proto === 'udp' && !isUdp) return false;
      if (view === 'listening' && !(c.state === 'LISTEN' || isUdp)) return false;
      if (view === 'established' && c.state !== 'ESTABLISHED') return false;
      if (!q) return true;
      return [c.process, c.localAddr, c.remoteAddr, String(c.localPort), String(c.remotePort), String(c.pid), c.serviceHint, c.state]
        .some((v) => v?.toLowerCase().includes(q));
    });
  });

  function addr(a: string, p: number, v6: boolean): string {
    if (!a) return '';
    return v6 ? `[${a}]:${p}` : `${a}:${p}`;
  }
</script>

<header class="head">
  <div>
    <h1>Connections</h1>
    <p class="dim">Open ports and active connections, with the program behind each one.</p>
  </div>
  <div class="right">
    <label class="toggle"><input type="checkbox" bind:checked={auto} /> Auto-refresh</label>
    <button onclick={load}><Icon name="refresh" size={16} /> Refresh</button>
  </div>
</header>

<div class="toolbar">
  <label class="field grow">Filter<input type="text" bind:value={filter} placeholder="Program, address, port or PID" spellcheck="false" /></label>
  <div class="segmented" role="group" aria-label="Show">
    <button class={[view === 'listening' && 'on']} onclick={() => (view = 'listening')}>Listening</button>
    <button class={[view === 'established' && 'on']} onclick={() => (view = 'established')}>Established</button>
    <button class={[view === 'all' && 'on']} onclick={() => (view = 'all')}>All</button>
  </div>
  <div class="segmented" role="group" aria-label="Protocol">
    <button class={[proto === 'all' && 'on']} onclick={() => (proto = 'all')}>Any</button>
    <button class={[proto === 'tcp' && 'on']} onclick={() => (proto = 'tcp')}>TCP</button>
    <button class={[proto === 'udp' && 'on']} onclick={() => (proto = 'udp')}>UDP</button>
  </div>
</div>

{#if error}<div class="error-box spaced">{error}</div>{/if}

<p class="count faint">{shown.length} of {rows.length} endpoints{updated ? ` · updated ${updated.toLocaleTimeString()}` : ''}</p>

<div class="table-wrap list">
  <table>
    <thead>
      <tr><th>Program</th><th class="num">PID</th><th>Proto</th><th>Local</th><th>Remote</th><th>State</th><th></th></tr>
    </thead>
    <tbody>
      {#each shown as c}
        <tr>
          <td class="prog">{c.process || '—'}</td>
          <td class="num faint">{c.pid}</td>
          <td class="dim">{c.proto}</td>
          <td class="mono selectable">{addr(c.localAddr, c.localPort, c.proto.endsWith('6'))}{#if c.serviceHint && (c.state === 'LISTEN' || c.proto.startsWith('UDP'))} <span class="hint">{c.serviceHint}</span>{/if}</td>
          <td class="mono selectable">{addr(c.remoteAddr, c.remotePort, c.proto.endsWith('6'))}{#if c.serviceHint && c.state === 'ESTABLISHED'} <span class="hint">{c.serviceHint}</span>{/if}</td>
          <td><span class={['pill', c.state === 'ESTABLISHED' && 'ok', c.state === 'LISTEN' && 'accent']}>{c.state || 'UDP'}</span></td>
          <td class="act">
            {#if c.pid > 4}<button class="ghost small danger" title="End process" onclick={() => endProcess(c)}>End</button>{/if}
          </td>
        </tr>
      {:else}
        <tr><td colspan="7" class="empty">Nothing matches.</td></tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .head { display: flex; justify-content: space-between; align-items: flex-start; margin-bottom: 18px; }
  .right { display: flex; gap: 12px; align-items: center; }
  .toggle { display: flex; gap: 6px; align-items: center; font-size: 13px; color: var(--text-dim); cursor: pointer; }
  .toggle input { accent-color: var(--accent); }
  .segmented { display: flex; border: 1px solid var(--line-strong); border-radius: var(--radius-sm); overflow: hidden; }
  .segmented button { border: none; border-radius: 0; background: transparent; color: var(--text-dim); }
  .segmented button + button { border-left: 1px solid var(--line-strong); }
  .segmented button.on { background: var(--accent-soft); color: var(--accent); }
  .spaced { margin-top: 14px; }
  .count { font-size: 12px; margin: 14px 0 8px; }
  .list { max-height: calc(100vh - 270px); }
  .prog { font-weight: 500; }
  td { white-space: nowrap; }
  .hint { font-family: inherit; font-size: 11px; color: var(--text-faint); margin-left: 4px; }
  .act { width: 60px; padding: 3px 8px; text-align: right; }
  .act button { visibility: hidden; }
  tr:hover .act button, .act button:focus-visible { visibility: visible; }
</style>
