<script lang="ts">
  import { onMount } from 'svelte';
  import { Events } from '@wailsio/runtime';
  import { PingService } from '../../bindings/github.com/surikata3k/periscope';
  import type { PingReply, PingSummary } from '../../bindings/github.com/surikata3k/periscope/models';
  import Icon from '../lib/Icon.svelte';
  import { errText, fmtMs } from '../lib/util';

  let host = $state('1.1.1.1');
  let count = $state(0);
  let interval = $state(1000);
  let session = $state('');
  let target = $state('');
  let replies = $state<PingReply[]>([]);
  let summary = $state<PingSummary | null>(null);
  let error = $state('');

  const CHART_POINTS = 90;

  // Events can arrive before StartPing returns the session id, so hold them until then.
  let starting = false;
  let early: { replies: PingReply[]; done: PingSummary | null } = { replies: [], done: null };

  onMount(() => {
    const offReply = Events.On('ping:reply', (e: { data: PingReply }) => {
      if (starting) return void early.replies.push(e.data);
      if (e.data.session !== session) return;
      replies = [...replies.slice(-499), e.data];
    });
    const offDone = Events.On('ping:done', (e: { data: PingSummary }) => {
      if (starting) return void (early.done = e.data);
      if (e.data.session !== session) return;
      finish(e.data);
    });
    return () => {
      offReply();
      offDone();
      if (session) PingService.Stop(session);
    };
  });

  async function start(ev?: Event) {
    ev?.preventDefault();
    if (session) return stop();
    error = '';
    summary = null;
    replies = [];
    starting = true;
    early = { replies: [], done: null };
    try {
      const r = await PingService.StartPing({ host, count, intervalMs: interval, timeoutMs: 2000, size: 32 });
      session = r.session;
      target = r.ip;
      replies = early.replies.filter((x) => x.session === r.session);
      if (early.done?.session === r.session) finish(early.done);
    } catch (e) {
      error = errText(e);
    } finally {
      starting = false;
    }
  }

  function finish(s: PingSummary) {
    summary = s;
    if (s.error) error = s.error;
    session = '';
  }

  function stop() {
    if (session) PingService.Stop(session);
  }

  // Live stats while running; the final summary once done.
  let live = $derived.by(() => {
    const ok = replies.filter((r) => r.ok).map((r) => r.rtt);
    const sent = replies.length;
    const avg = ok.length ? ok.reduce((a, b) => a + b, 0) / ok.length : 0;
    return {
      sent,
      received: ok.length,
      loss: sent ? ((sent - ok.length) / sent) * 100 : 0,
      min: ok.length ? Math.min(...ok) : 0,
      max: ok.length ? Math.max(...ok) : 0,
      avg,
      last: replies.at(-1),
    };
  });

  // Chart geometry
  const W = 800, H = 160, PAD = 6;
  let points = $derived(replies.slice(-CHART_POINTS));
  let yMax = $derived(Math.max(10, ...points.filter((p) => p.ok).map((p) => p.rtt)) * 1.2);
  let path = $derived.by(() => {
    let d = '';
    let pen = false;
    points.forEach((p, i) => {
      const x = PAD + (i / (CHART_POINTS - 1)) * (W - 2 * PAD);
      if (!p.ok) { pen = false; return; }
      const y = H - PAD - (p.rtt / yMax) * (H - 2 * PAD);
      d += `${pen ? 'L' : 'M'}${x.toFixed(1)},${y.toFixed(1)} `;
      pen = true;
    });
    return d;
  });
  let gridLines = $derived([0.25, 0.5, 0.75].map((f) => ({ y: H - PAD - f * (H - 2 * PAD), v: f * yMax })));
</script>

<header class="head">
  <h1>Ping</h1>
  <p class="dim">Measure latency and packet loss to a host.</p>
</header>

<form class="toolbar" onsubmit={start}>
  <label class="field grow">Host or IP<input type="text" bind:value={host} placeholder="example.com" disabled={!!session} spellcheck="false" /></label>
  <label class="field">Count
    <select bind:value={count} disabled={!!session}>
      <option value={0}>Continuous</option>
      <option value={4}>4</option>
      <option value={10}>10</option>
      <option value={50}>50</option>
      <option value={100}>100</option>
    </select>
  </label>
  <label class="field">Interval
    <select bind:value={interval} disabled={!!session}>
      <option value={250}>0.25 s</option>
      <option value={500}>0.5 s</option>
      <option value={1000}>1 s</option>
      <option value={2000}>2 s</option>
    </select>
  </label>
  {#if session}
    <button type="submit" class="danger"><Icon name="stop" size={16} /> Stop</button>
  {:else}
    <button type="submit" class="primary"><Icon name="play" size={16} /> Start</button>
  {/if}
</form>

{#if error}<div class="error-box spaced">{error}</div>{/if}

<div class="stats">
  <div class="panel stat"><h2>Last</h2><div class="big">{live.last ? (live.last.ok ? fmtMs(live.last.rtt) : 'timeout') : '—'}</div></div>
  <div class="panel stat"><h2>Average</h2><div class="big">{live.received ? fmtMs(summary?.avg ?? live.avg) : '—'}</div></div>
  <div class="panel stat"><h2>Min / Max</h2><div class="big">{live.received ? `${fmtMs(live.min)} / ${fmtMs(live.max)}` : '—'}</div></div>
  <div class="panel stat"><h2>Jitter</h2><div class="big">{summary && summary.received > 1 ? fmtMs(summary.jitter) : '—'}</div></div>
  <div class="panel stat">
    <h2>Loss</h2>
    <div class={['big', live.loss > 0 && 'bad']}>{live.sent ? `${live.loss.toFixed(live.loss % 1 ? 1 : 0)}%` : '—'}</div>
    <div class="faint small">{live.received}/{live.sent} replies</div>
  </div>
</div>

<div class="panel chart">
  <div class="chart-head">
    <h2>Latency{target ? ` · ${target}` : ''}</h2>
    {#if session}<span class="pill ok"><span class="live"></span>Live</span>{/if}
  </div>
  <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label="Latency over time">
    {#each gridLines as g}
      <line x1="0" x2={W} y1={g.y} y2={g.y} class="grid" />
      <text x={W - 4} y={g.y - 3} class="axis">{Math.round(g.v)} ms</text>
    {/each}
    {#each points as p, i}
      {#if !p.ok}
        <line x1={PAD + (i / (CHART_POINTS - 1)) * (W - 2 * PAD)} x2={PAD + (i / (CHART_POINTS - 1)) * (W - 2 * PAD)} y1={PAD} y2={H - PAD} class="loss" />
      {/if}
    {/each}
    <path d={path} class="line" />
  </svg>
  {#if !replies.length}<div class="chart-empty faint">Start a ping to see latency here.</div>{/if}
</div>

{#if replies.length}
  <div class="table-wrap log">
    <table>
      <thead><tr><th class="num">#</th><th>Reply from</th><th class="num">Time</th><th class="num">TTL</th><th>Status</th></tr></thead>
      <tbody>
        {#each replies.slice(-200).reverse() as r (r.seq)}
          <tr>
            <td class="num faint">{r.seq}</td>
            <td class="mono">{r.ip}</td>
            <td class="num">{r.ok ? fmtMs(r.rtt) : ''}</td>
            <td class="num">{r.ok ? r.ttl : ''}</td>
            <td class={[!r.ok && 'bad']}>{r.status}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}

<style>
  .head { margin-bottom: 18px; }
  .spaced { margin-top: 14px; }
  .stats { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 12px; margin: 20px 0 12px; }
  .stat { padding: 12px 14px; }
  .stat h2 { margin-bottom: 4px; }
  .big { font-size: 19px; font-variant-numeric: tabular-nums; white-space: nowrap; }
  .small { font-size: 11.5px; }
  .bad { color: var(--bad); }
  .chart { position: relative; padding: 14px 16px 10px; }
  .chart-head { display: flex; justify-content: space-between; align-items: center; }
  svg { width: 100%; height: 170px; display: block; }
  .grid { stroke: var(--line); stroke-width: 1; vector-effect: non-scaling-stroke; }
  .axis { fill: var(--text-faint); font-size: 10px; text-anchor: end; }
  .line { fill: none; stroke: var(--accent); stroke-width: 2; vector-effect: non-scaling-stroke; stroke-linejoin: round; }
  .loss { stroke: var(--bad); stroke-width: 2; opacity: 0.55; vector-effect: non-scaling-stroke; }
  .chart-empty { position: absolute; inset: 40px 0 0; display: grid; place-items: center; }
  .live { width: 6px; height: 6px; border-radius: 50%; background: var(--ok); animation: pulse 1.2s infinite; }
  @keyframes pulse { 50% { opacity: 0.3; } }
  .log { margin-top: 12px; max-height: 300px; }
</style>
