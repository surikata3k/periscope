<script lang="ts">
  import { onMount } from 'svelte';
  import { PortService } from '../../bindings/github.com/surikata3k/periscope';
  import type { PortReport } from '../../bindings/github.com/surikata3k/periscope/models';
  import Icon from '../lib/Icon.svelte';
  import { errText, fmtMs } from '../lib/util';

  let host = $state('example.com');
  let ports = $state('80,443');
  let timeout = $state(1500);
  let report = $state<PortReport | null>(null);
  let error = $state('');
  let busy = $state(false);
  let showClosed = $state(false);
  let common = '';

  onMount(async () => {
    common = await PortService.CommonPorts();
  });

  const presets = [
    { label: 'Web', ports: '80,443,8080,8443' },
    { label: 'Mail', ports: '25,110,143,465,587,993,995' },
    { label: 'Remote access', ports: '22,23,3389,5900,5985,5986' },
    { label: 'Databases', ports: '1433,1521,3306,5432,6379,9200,27017' },
  ];

  async function check(ev?: Event) {
    ev?.preventDefault();
    busy = true;
    error = '';
    try {
      report = await PortService.Check({ host, ports, timeoutMs: timeout });
    } catch (e) {
      error = errText(e);
      report = null;
    } finally {
      busy = false;
    }
  }

  let open = $derived(report?.results?.filter((r) => r.open) ?? []);
  let shown = $derived(showClosed ? (report?.results ?? []) : open);
</script>

<header class="head">
  <h1>Port check</h1>
  <p class="dim">Check which TCP ports accept connections. Only check hosts you own or are allowed to test.</p>
</header>

<form class="toolbar" onsubmit={check}>
  <label class="field grow">Host or IP<input type="text" bind:value={host} spellcheck="false" /></label>
  <label class="field ports">Ports<input type="text" bind:value={ports} placeholder="22,80,443 or 8000-8100" spellcheck="false" /></label>
  <label class="field">Timeout
    <select bind:value={timeout}>
      <option value={500}>0.5 s</option>
      <option value={1500}>1.5 s</option>
      <option value={3000}>3 s</option>
    </select>
  </label>
  <button type="submit" class="primary" disabled={busy}><Icon name="play" size={16} /> {busy ? 'Checking…' : 'Check'}</button>
</form>

<div class="presets">
  <span class="faint">Presets:</span>
  <button class="small" onclick={() => (ports = common)}>Common</button>
  {#each presets as p}<button class="small" onclick={() => (ports = p.ports)}>{p.label}</button>{/each}
  <button class="small" onclick={() => (ports = '1-1024')}>1-1024</button>
</div>

{#if error}<div class="error-box">{error}</div>{/if}

{#if report}
  <div class="summary">
    <p class="dim">
      <strong class="open-count">{open.length}</strong> of {report.results?.length ?? 0} ports open on
      <span class="mono">{report.host}</span>{report.host !== report.ip ? ` (${report.ip})` : ''} · {(report.elapsed / 1000).toFixed(1)} s
    </p>
    <label class="toggle"><input type="checkbox" bind:checked={showClosed} /> Show closed ports</label>
  </div>

  {#if shown.length}
    <div class="table-wrap">
      <table>
        <thead><tr><th class="num">Port</th><th>Service</th><th>State</th><th class="num">Connect time</th></tr></thead>
        <tbody>
          {#each shown as r (r.port)}
            <tr>
              <td class="num mono">{r.port}</td>
              <td class="dim">{r.service}</td>
              <td><span class={['pill', r.open && 'ok', r.detail === 'closed' && 'bad']}>{r.detail}</span></td>
              <td class="num">{r.open ? fmtMs(r.rtt) : ''}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <div class="panel empty">No open ports found.</div>
  {/if}
  <p class="legend faint">Closed: the host refused the connection. Filtered: no answer, often a firewall.</p>
{/if}

<style>
  .head { margin-bottom: 18px; }
  .ports input { width: 240px; }
  .presets { display: flex; gap: 6px; align-items: center; margin: 12px 0 18px; font-size: 12px; flex-wrap: wrap; }
  .summary { display: flex; justify-content: space-between; align-items: center; margin-bottom: 10px; }
  .open-count { color: var(--ok); font-size: 16px; }
  .toggle { display: flex; gap: 6px; align-items: center; font-size: 13px; color: var(--text-dim); cursor: pointer; }
  .toggle input { accent-color: var(--accent); }
  .legend { font-size: 12px; margin-top: 10px; }
</style>
