<script lang="ts">
  import { NetInfoService } from '../../bindings/github.com/surikata3k/periscope';
  import type { Overview, PublicIP } from '../../bindings/github.com/surikata3k/periscope/models';
  import CopyButton from '../lib/CopyButton.svelte';
  import Icon from '../lib/Icon.svelte';
  import { errText } from '../lib/util';

  let { active }: { active: boolean } = $props();

  let ov = $state<Overview | null>(null);
  let pub = $state<PublicIP | null>(null);
  let pubLoading = $state(false);
  let pubError = $state('');
  let error = $state('');
  let showInactive = $state(false);
  let loadedOnce = false;

  async function load() {
    error = '';
    try {
      ov = await NetInfoService.GetOverview();
    } catch (e) {
      error = errText(e);
    }
  }

  async function loadPublic() {
    pubLoading = true;
    pubError = '';
    try {
      pub = await NetInfoService.GetPublicIP();
    } catch (e) {
      pubError = errText(e);
    } finally {
      pubLoading = false;
    }
  }

  function refresh() {
    load();
    loadPublic();
  }

  $effect(() => {
    if (active) {
      load();
      if (!loadedOnce) {
        loadedOnce = true;
        loadPublic();
      }
    }
  });

  let adapters = $derived((ov?.adapters ?? []).filter((a) => showInactive || a.up));
  let hiddenCount = $derived((ov?.adapters ?? []).filter((a) => !a.up).length);

  function speed(mbps: number): string {
    if (!mbps) return '';
    return mbps >= 1000 ? `${(mbps / 1000).toFixed(mbps % 1000 ? 1 : 0)} Gbps` : `${mbps} Mbps`;
  }
</script>

<header class="head">
  <div>
    <h1>Overview</h1>
    <p class="dim">{ov?.hostname ?? ''}</p>
  </div>
  <button onclick={refresh}><Icon name="refresh" size={16} /> Refresh</button>
</header>

{#if error}<div class="error-box">{error}</div>{/if}

<div class="stats">
  <div class="panel stat">
    <h2>Local IP</h2>
    <div class="value mono selectable">{ov?.localIp || '—'}<CopyButton text={ov?.localIp ?? ''} /></div>
  </div>
  <div class="panel stat">
    <h2>Public IP</h2>
    {#if pubLoading && !pub}
      <div class="value faint">Checking…</div>
    {:else if pubError}
      <div class="value faint small" title={pubError}>Offline</div>
    {:else}
      <div class="value mono selectable">{pub?.ipv4 || '—'}<CopyButton text={pub?.ipv4 ?? ''} /></div>
      {#if pub?.ipv6}<div class="sub mono selectable" title={pub.ipv6}>{pub.ipv6}</div>{/if}
    {/if}
  </div>
  <div class="panel stat">
    <h2>Gateway</h2>
    <div class="value mono selectable">{ov?.gateway || '—'}<CopyButton text={ov?.gateway ?? ''} /></div>
  </div>
  <div class="panel stat">
    <h2>DNS servers</h2>
    <div class="value mono selectable">{ov?.dns?.[0] || '—'}<CopyButton text={(ov?.dns ?? []).join(', ')} /></div>
    {#if (ov?.dns?.length ?? 0) > 1}<div class="sub mono">{(ov?.dns ?? []).slice(1).join(', ')}</div>{/if}
  </div>
</div>

<div class="adapters-head">
  <h2>Network adapters</h2>
  {#if hiddenCount}
    <button class="ghost small" onclick={() => (showInactive = !showInactive)}>
      {showInactive ? 'Hide' : 'Show'} {hiddenCount} inactive
    </button>
  {/if}
</div>

<div class="adapters">
  {#each adapters as a (a.index)}
    <article class={['panel adapter', a.primary && 'primary']}>
      <div class="a-head">
        <div>
          <div class="a-name">{a.name}</div>
          <div class="faint a-desc">{a.description}</div>
        </div>
        <div class="pills">
          {#if a.primary}<span class="pill accent">Default route</span>{/if}
          <span class={['pill', a.up && 'ok']}>{a.up ? 'Connected' : 'Down'}</span>
        </div>
      </div>
      <dl>
        <dt>Type</dt><dd>{a.type}{a.speedMbps ? ` · ${speed(a.speedMbps)}` : ''}</dd>
        {#each a.ipv4 ?? [] as ip}<dt>IPv4</dt><dd class="mono selectable">{ip}</dd>{/each}
        {#each a.ipv6 ?? [] as ip}<dt>IPv6</dt><dd class="mono selectable">{ip}</dd>{/each}
        {#if a.gateways?.length}<dt>Gateway</dt><dd class="mono selectable">{a.gateways.join(', ')}</dd>{/if}
        {#if a.dns?.length}<dt>DNS</dt><dd class="mono selectable">{a.dns.join(', ')}</dd>{/if}
        {#if a.mac}<dt>MAC</dt><dd class="mono selectable">{a.mac}</dd>{/if}
        <dt>DHCP</dt><dd>{a.dhcp ? 'Enabled' : 'Static'}{a.dnsSuffix ? ` · ${a.dnsSuffix}` : ''}</dd>
        <dt>MTU</dt><dd>{a.mtu}</dd>
      </dl>
    </article>
  {:else}
    {#if ov}<div class="panel empty">No active network adapters.</div>{/if}
  {/each}
</div>

<style>
  .head { display: flex; justify-content: space-between; align-items: flex-start; margin-bottom: 20px; }
  .stats { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; margin-bottom: 28px; }
  .stat h2 { margin-bottom: 6px; }
  .value { font-size: 17px; display: flex; align-items: center; gap: 4px; min-height: 28px; overflow: hidden; text-overflow: ellipsis; }
  .value.small { font-size: 14px; }
  .sub { font-size: 11.5px; color: var(--text-faint); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .adapters-head { display: flex; justify-content: space-between; align-items: center; }
  .adapters-head h2 { margin: 0; }
  .adapters { display: grid; grid-template-columns: repeat(auto-fill, minmax(360px, 1fr)); gap: 12px; margin-top: 10px; }
  .adapter.primary { border-color: rgba(224, 168, 90, 0.4); }
  .a-head { display: flex; justify-content: space-between; gap: 10px; margin-bottom: 12px; }
  .a-name { font-weight: 600; }
  .a-desc { font-size: 12px; }
  .pills { display: flex; gap: 6px; align-items: flex-start; flex-shrink: 0; }
  dl { display: grid; grid-template-columns: 70px 1fr; gap: 4px 10px; margin: 0; font-size: 13px; }
  dt { color: var(--text-faint); }
  dd { margin: 0; word-break: break-all; }
  @media (max-width: 1000px) { .stats { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
