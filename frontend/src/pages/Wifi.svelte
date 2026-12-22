<script lang="ts">
  import { WifiService } from '../../bindings/github.com/surikata3k/periscope';
  import type { WifiStatus, WifiNetwork } from '../../bindings/github.com/surikata3k/periscope/models';
  import Icon from '../lib/Icon.svelte';
  import { errText, signalClass } from '../lib/util';

  let { active }: { active: boolean } = $props();

  let status = $state<WifiStatus | null>(null);
  let networks = $state<WifiNetwork[]>([]);
  let scanning = $state(false);
  let locationRequired = $state(false);
  let error = $state('');

  async function loadStatus() {
    try {
      status = await WifiService.Status();
      locationRequired = status.locationRequired;
    } catch (e) {
      error = errText(e);
    }
  }

  async function scan(rescan: boolean) {
    scanning = true;
    try {
      networks = (await WifiService.Scan(rescan)) ?? [];
      error = '';
    } catch (e) {
      const msg = errText(e);
      if (msg.includes('location-required')) locationRequired = true;
      else error = msg;
    } finally {
      scanning = false;
    }
  }

  $effect(() => {
    if (!active) return;
    loadStatus();
    scan(false);
    const t = setInterval(loadStatus, 3000);
    return () => clearInterval(t);
  });

  let connected = $derived(status?.interfaces?.filter((i) => i.connected) ?? []);
  let bands = $derived(
    networks.reduce((acc, n) => ((acc[n.band || 'Other'] = (acc[n.band || 'Other'] ?? 0) + 1), acc), {} as Record<string, number>),
  );
</script>

<header class="head">
  <div>
    <h1>Wi-Fi</h1>
    <p class="dim">Your current connection and the networks around you.</p>
  </div>
  {#if status?.available}
    <button onclick={() => scan(true)} disabled={scanning}><Icon name="refresh" size={16} /> {scanning ? 'Scanning…' : 'Rescan'}</button>
  {/if}
</header>

{#if status && !status.available}
  <div class="panel empty">No Wi-Fi adapter found on this computer.</div>
{:else}
  {#if locationRequired}
    <div class="notice">
      <Icon name="lock" />
      <div>
        <strong>Windows hides Wi-Fi names until location access is on.</strong>
        <p class="dim">Turn on <em>Location services</em> and <em>Let desktop apps access your location</em>, then come back.</p>
      </div>
      <button class="small" onclick={() => WifiService.OpenLocationSettings()}><Icon name="external" size={14} /> Open settings</button>
    </div>
  {/if}

  {#if error}<div class="error-box">{error}</div>{/if}

  {#each connected as w (w.guid)}
    <section class="panel current">
      <div class="signal">
        <svg viewBox="0 0 100 100" class={signalClass(w.signal)} aria-hidden="true">
          <circle cx="50" cy="50" r="42" class="track" />
          <circle cx="50" cy="50" r="42" class="arc" style={`stroke-dasharray:${(w.signal / 100) * 264} 264`} />
        </svg>
        <div class="pct"><strong>{w.signal}%</strong>{#if w.rssi}<span class="faint">{w.rssi} dBm</span>{/if}</div>
      </div>
      <div class="details">
        <div class="ssid">{w.ssid || w.profile || 'Hidden network'}</div>
        <div class="faint small">{w.description}</div>
        <dl>
          <dt>Band</dt><dd>{w.band || '—'}{w.channel ? ` · channel ${w.channel}` : ''}</dd>
          <dt>Standard</dt><dd>{w.phy || '—'}</dd>
          <dt>Link speed</dt><dd>{w.rxMbps ? `${w.rxMbps} / ${w.txMbps} Mbps` : '—'} <span class="faint">(down / up)</span></dd>
          <dt>Security</dt><dd>{w.security || '—'}{w.cipher ? ` · ${w.cipher}` : ''}</dd>
          <dt>BSSID</dt><dd class="mono selectable">{w.bssid || '—'}</dd>
        </dl>
      </div>
    </section>
  {:else}
    {#if status}
      <div class="panel empty">Not connected to a Wi-Fi network{status.interfaces?.[0] ? ` (${status.interfaces[0].state.toLowerCase()})` : ''}.</div>
    {/if}
  {/each}

  <div class="nearby-head">
    <h2>Nearby networks</h2>
    <span class="faint small">{networks.length} access points{Object.keys(bands).length ? ' · ' + Object.entries(bands).map(([b, n]) => `${n} on ${b}`).join(', ') : ''}</span>
  </div>

  {#if networks.length}
    <div class="table-wrap">
      <table>
        <thead><tr><th>Network</th><th>Signal</th><th class="num">RSSI</th><th>Band</th><th class="num">Channel</th><th>Standard</th><th>Security</th><th>BSSID</th></tr></thead>
        <tbody>
          {#each networks as n}
            <tr class={[n.connected && 'me']}>
              <td class="net">{n.ssid}{#if n.connected} <span class="pill ok">Connected</span>{/if}</td>
              <td>
                <div class="bar"><div class={`fill ${signalClass(n.signal)}`} style={`width:${n.signal}%`}></div></div>
              </td>
              <td class="num">{n.rssi} dBm</td>
              <td class="dim">{n.band}</td>
              <td class="num">{n.channel || ''}</td>
              <td class="dim">{n.phy}</td>
              <td class="dim">{n.security || '—'}</td>
              <td class="mono faint selectable">{n.bssid}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else if !scanning && !locationRequired}
    <div class="panel empty">No networks found yet. Press Rescan.</div>
  {/if}
{/if}

<style>
  .head { display: flex; justify-content: space-between; align-items: flex-start; margin-bottom: 18px; }
  .small { font-size: 12px; }
  .notice {
    display: flex; gap: 14px; align-items: center;
    border: 1px solid rgba(224, 168, 90, 0.35); background: var(--accent-soft);
    border-radius: var(--radius); padding: 12px 14px; margin-bottom: 14px; color: var(--accent);
  }
  .notice > div { flex: 1; color: var(--text); }
  .current { display: flex; gap: 28px; align-items: center; margin-bottom: 26px; padding: 20px 24px; }
  .signal { position: relative; width: 130px; height: 130px; flex-shrink: 0; }
  .signal svg { width: 100%; height: 100%; transform: rotate(-90deg); }
  .track { fill: none; stroke: var(--line); stroke-width: 9; }
  .arc { fill: none; stroke-width: 9; stroke-linecap: round; transition: stroke-dasharray 0.4s; }
  .ok .arc { stroke: var(--ok); }
  .accent .arc { stroke: var(--accent); }
  .bad .arc { stroke: var(--bad); }
  .pct { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; font-size: 12px; }
  .pct strong { font-size: 24px; font-weight: 600; }
  .ssid { font-size: 20px; font-weight: 600; }
  dl { display: grid; grid-template-columns: 90px 1fr; gap: 5px 12px; margin: 14px 0 0; font-size: 13px; }
  dt { color: var(--text-faint); }
  dd { margin: 0; }
  .nearby-head { display: flex; align-items: baseline; gap: 12px; margin-bottom: 10px; }
  .nearby-head h2 { margin: 0; }
  .net { font-weight: 500; }
  td { white-space: nowrap; }
  tr.me td { background: rgba(92, 201, 138, 0.05); }
  .bar { width: 90px; height: 6px; border-radius: 4px; background: var(--line); margin-top: 7px; overflow: hidden; }
  .fill { height: 100%; border-radius: 4px; }
  .fill.ok { background: var(--ok); }
  .fill.accent { background: var(--accent); }
  .fill.bad { background: var(--bad); }
</style>
