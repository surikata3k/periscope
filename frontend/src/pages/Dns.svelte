<script lang="ts">
  import { onMount } from 'svelte';
  import { DNSService } from '../../bindings/github.com/surikata3k/periscope';
  import type { DNSResult, DNSServerChoice } from '../../bindings/github.com/surikata3k/periscope/models';
  import Icon from '../lib/Icon.svelte';
  import CopyButton from '../lib/CopyButton.svelte';
  import { errText, fmtMs } from '../lib/util';

  let name = $state('example.com');
  let type = $state('A');
  let server = $state('');
  let types = $state<string[]>(['A']);
  let servers = $state<DNSServerChoice[]>([{ label: 'System default', address: '' }]);
  let result = $state<DNSResult | null>(null);
  let error = $state('');
  let busy = $state(false);

  onMount(async () => {
    types = (await DNSService.RecordTypes()) ?? [];
    servers = (await DNSService.Servers()) ?? [];
  });

  async function lookup(ev?: Event) {
    ev?.preventDefault();
    busy = true;
    error = '';
    try {
      result = await DNSService.Lookup({ name, type, server });
    } catch (e) {
      error = errText(e);
      result = null;
    } finally {
      busy = false;
    }
  }

  function quick(t: string) {
    type = t;
    lookup();
  }

  let answers = $derived(result?.records?.filter((r) => r.section === 'answer') ?? []);
  let authority = $derived(result?.records?.filter((r) => r.section === 'authority') ?? []);
</script>

<header class="head">
  <h1>DNS lookup</h1>
  <p class="dim">Query any record type, against your DNS or a public resolver. Enter an IP for a reverse lookup.</p>
</header>

<form class="toolbar" onsubmit={lookup}>
  <label class="field grow">Name or IP<input type="text" bind:value={name} spellcheck="false" /></label>
  <label class="field">Type
    <select bind:value={type}>{#each types as t}<option>{t}</option>{/each}</select>
  </label>
  <label class="field">Server
    <select bind:value={server}>{#each servers as s}<option value={s.address}>{s.label}</option>{/each}</select>
  </label>
  <button type="submit" class="primary" disabled={busy}><Icon name="play" size={16} /> {busy ? 'Looking up…' : 'Look up'}</button>
</form>

<div class="quick">
  {#each ['A', 'AAAA', 'MX', 'TXT', 'NS', 'CNAME'] as t}
    <button class={['small', type === t && 'on']} onclick={() => quick(t)}>{t}</button>
  {/each}
</div>

{#if error}<div class="error-box">{error}</div>{/if}

{#if result}
  <p class="meta dim">
    <span class={['pill', result.rcode === 'NOERROR' && 'ok', result.rcode !== 'NOERROR' && 'bad']}>{result.rcode}</span>
    <span class="mono">{result.type} {result.query}</span> via <span class="mono">{result.server}</span> in {fmtMs(result.rtt)}
  </p>

  {#if answers.length}
    <div class="table-wrap">
      <table>
        <thead><tr><th>Name</th><th>Type</th><th class="num">TTL</th><th>Value</th><th></th></tr></thead>
        <tbody>
          {#each answers as r}
            <tr>
              <td class="mono selectable">{r.name}</td>
              <td><span class="pill accent">{r.type}</span></td>
              <td class="num dim">{r.ttl}s</td>
              <td class="mono selectable value">{r.value}</td>
              <td class="copy"><CopyButton text={r.value} /></td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <div class="panel empty">No {result.type} records found.</div>
  {/if}

  {#if authority.length}
    <h2 class="auth-title">Authority</h2>
    <div class="table-wrap">
      <table>
        <tbody>
          {#each authority as r}
            <tr><td class="mono">{r.name}</td><td>{r.type}</td><td class="num dim">{r.ttl}s</td><td class="mono selectable value">{r.value}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
{/if}

<style>
  .head { margin-bottom: 18px; }
  .quick { display: flex; gap: 6px; margin: 12px 0 18px; }
  .quick .on { border-color: var(--accent); color: var(--accent); }
  .meta { display: flex; gap: 8px; align-items: center; margin: 0 0 10px; flex-wrap: wrap; }
  .value { word-break: break-all; }
  .copy { width: 40px; padding: 3px 6px; }
  .auth-title { margin-top: 22px; }
</style>
