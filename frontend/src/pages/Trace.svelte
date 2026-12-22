<script lang="ts">
  import { onMount } from 'svelte';
  import { Events } from '@wailsio/runtime';
  import { PingService } from '../../bindings/github.com/surikata3k/periscope';
  import type { TraceHop, TraceDone } from '../../bindings/github.com/surikata3k/periscope/models';
  import Icon from '../lib/Icon.svelte';
  import { errText, fmtMs } from '../lib/util';

  let host = $state('one.one.one.one');
  let maxHops = $state(30);
  let session = $state('');
  let target = $state('');
  let hops = $state<Record<number, TraceHop>>({});
  let done = $state<TraceDone | null>(null);
  let error = $state('');

  // Events can arrive before StartTrace returns the session id.
  let starting = false;
  let early: { hops: TraceHop[]; done: TraceDone | null } = { hops: [], done: null };

  function addHop(h: TraceHop) {
    hops = { ...hops, [h.ttl]: { ...hops[h.ttl], ...h, hostname: h.hostname || hops[h.ttl]?.hostname || '' } };
  }

  onMount(() => {
    const offHop = Events.On('trace:hop', (e: { data: TraceHop }) => {
      if (starting) return void early.hops.push(e.data);
      if (e.data.session === session) addHop(e.data);
    });
    const offDone = Events.On('trace:done', (e: { data: TraceDone }) => {
      if (starting) return void (early.done = e.data);
      if (e.data.session === session) finish(e.data);
    });
    return () => {
      offHop();
      offDone();
      if (session) PingService.Stop(session);
    };
  });

  function finish(d: TraceDone) {
    done = d;
    if (d.error) error = d.error;
    session = '';
  }

  async function start(ev?: Event) {
    ev?.preventDefault();
    if (session) return PingService.Stop(session);
    error = '';
    done = null;
    hops = {};
    starting = true;
    early = { hops: [], done: null };
    try {
      const r = await PingService.StartTrace(host, maxHops);
      session = r.session;
      target = r.ip;
      early.hops.filter((h) => h.session === r.session).forEach(addHop);
      if (early.done?.session === r.session) finish(early.done);
    } catch (e) {
      error = errText(e);
    } finally {
      starting = false;
    }
  }

  let rows = $derived(Object.values(hops).sort((a, b) => a.ttl - b.ttl));
</script>

<header class="head">
  <h1>Traceroute</h1>
  <p class="dim">See every router between you and a host.</p>
</header>

<form class="toolbar" onsubmit={start}>
  <label class="field grow">Host or IP<input type="text" bind:value={host} disabled={!!session} spellcheck="false" /></label>
  <label class="field">Max hops<input type="number" min="1" max="64" bind:value={maxHops} disabled={!!session} /></label>
  {#if session}
    <button type="submit" class="danger"><Icon name="stop" size={16} /> Stop</button>
  {:else}
    <button type="submit" class="primary"><Icon name="play" size={16} /> Trace</button>
  {/if}
</form>

{#if error}<div class="error-box spaced">{error}</div>{/if}

{#if target}
  <p class="status dim">
    {#if session}
      Tracing route to <span class="mono">{target}</span>…
    {:else if done?.reached}
      Reached <span class="mono">{target}</span> in {rows.length} hops.
    {:else if done}
      Stopped before reaching <span class="mono">{target}</span>.
    {/if}
  </p>
{/if}

{#if rows.length}
  <div class="table-wrap">
    <table>
      <thead>
        <tr><th class="num">Hop</th><th>Address</th><th>Hostname</th><th class="num">Probe 1</th><th class="num">Probe 2</th><th class="num">Probe 3</th></tr>
      </thead>
      <tbody>
        {#each rows as h (h.ttl)}
          <tr class={[h.reached && 'reached']}>
            <td class="num faint">{h.ttl}</td>
            <td class="mono selectable">{h.ip || '*'}</td>
            <td class="selectable dim">{h.hostname || (h.ip ? '' : 'No reply')}</td>
            {#each [0, 1, 2] as i}
              <td class={['num', ((h.rtts?.[i] ?? -1) < 0) && 'faint']}>{h.rtts?.[i] !== undefined ? fmtMs(h.rtts[i]) : ''}</td>
            {/each}
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{:else if !session && !error}
  <div class="panel empty">Enter a host and press Trace. Routers that don't answer show as *.</div>
{/if}

<style>
  .head { margin-bottom: 18px; }
  .spaced { margin-top: 14px; }
  .status { margin: 18px 0 10px; }
  .empty { margin-top: 20px; }
  tr.reached td { color: var(--ok); }
</style>
