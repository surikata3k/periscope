<script lang="ts">
  import { onMount } from 'svelte';
  import { Events } from '@wailsio/runtime';
  import Icon from './lib/Icon.svelte';
  import Logo from './lib/Logo.svelte';
  import Overview from './pages/Overview.svelte';
  import Ping from './pages/Ping.svelte';
  import Trace from './pages/Trace.svelte';
  import Dns from './pages/Dns.svelte';
  import Ports from './pages/Ports.svelte';
  import Connections from './pages/Connections.svelte';
  import Wifi from './pages/Wifi.svelte';
  import Settings from './pages/Settings.svelte';
  import { UpdateService } from '../bindings/github.com/surikata3k/periscope';
  import type { UpdateInfo } from '../bindings/github.com/surikata3k/periscope/models';

  const pages = [
    { id: 'overview', label: 'Overview', icon: 'overview' },
    { id: 'ping', label: 'Ping', icon: 'ping' },
    { id: 'trace', label: 'Traceroute', icon: 'trace' },
    { id: 'dns', label: 'DNS lookup', icon: 'dns' },
    { id: 'ports', label: 'Port check', icon: 'ports' },
    { id: 'connections', label: 'Connections', icon: 'connections' },
    { id: 'wifi', label: 'Wi-Fi', icon: 'wifi' },
  ];

  let page = $state('overview');
  let update = $state<UpdateInfo | null>(null);
  let dismissed = $state(false);
  let appVersion = $state('');

  onMount(() => {
    const offNav = Events.On('nav', (e: { data: string }) => (page = e.data));
    const offUpd = Events.On('update:available', (e: { data: UpdateInfo }) => {
      update = e.data;
      dismissed = false;
    });
    UpdateService.Available().then((u) => (update = u));
    UpdateService.CurrentVersion().then((v) => (appVersion = v));

    // Ctrl+1..7 jumps between tools.
    const onKey = (ev: KeyboardEvent) => {
      if (ev.ctrlKey && ev.key >= '1' && ev.key <= String(pages.length)) {
        page = pages[Number(ev.key) - 1].id;
        ev.preventDefault();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => {
      offNav();
      offUpd();
      window.removeEventListener('keydown', onKey);
    };
  });
</script>

<div class="shell">
  <nav class="sidebar" aria-label="Tools">
    <div class="brand">
      <Logo size={30} />
      <div>
        <div class="name">Periscope</div>
        <div class="tag">network toolkit</div>
      </div>
    </div>

    <ul>
      {#each pages as p, i}
        <li>
          <button
            class={['nav', page === p.id && 'active']}
            aria-current={page === p.id ? 'page' : undefined}
            title={`${p.label} (Ctrl+${i + 1})`}
            onclick={() => (page = p.id)}
          >
            <Icon name={p.icon} />
            <span>{p.label}</span>
          </button>
        </li>
      {/each}
    </ul>

    <div class="bottom">
      <button
        class={['nav', page === 'settings' && 'active']}
        aria-current={page === 'settings' ? 'page' : undefined}
        onclick={() => (page = 'settings')}
      >
        <Icon name="settings" />
        <span>Settings</span>
        {#if update}<span class="dot" title="Update available"></span>{/if}
      </button>
      <div class="version faint">{appVersion === 'dev' ? 'development build' : `v${appVersion}`}</div>
    </div>
  </nav>

  <main>
    {#if update && !dismissed}
      <div class="banner" role="status">
        <Icon name="download" />
        <span><strong>Periscope {update.version}</strong> is available.</span>
        <button class="primary small" onclick={() => UpdateService.Install()}>See what's new</button>
        <button class="ghost small" aria-label="Dismiss" onclick={() => (dismissed = true)}>
          <Icon name="x" size={14} />
        </button>
      </div>
    {/if}

    <!-- Pages stay mounted so a running ping keeps going while you look elsewhere. -->
    <section class="page" hidden={page !== 'overview'}><Overview active={page === 'overview'} /></section>
    <section class="page" hidden={page !== 'ping'}><Ping /></section>
    <section class="page" hidden={page !== 'trace'}><Trace /></section>
    <section class="page" hidden={page !== 'dns'}><Dns /></section>
    <section class="page" hidden={page !== 'ports'}><Ports /></section>
    <section class="page" hidden={page !== 'connections'}><Connections active={page === 'connections'} /></section>
    <section class="page" hidden={page !== 'wifi'}><Wifi active={page === 'wifi'} /></section>
    <section class="page" hidden={page !== 'settings'}><Settings {update} /></section>
  </main>
</div>

<style>
  .shell { display: grid; grid-template-columns: 216px 1fr; height: 100vh; }

  .sidebar {
    background: var(--bg-sunken);
    border-right: 1px solid var(--line);
    display: flex;
    flex-direction: column;
    padding: 18px 12px 14px;
  }
  .brand { display: flex; align-items: center; gap: 10px; padding: 0 8px 22px; }
  .name { font-weight: 650; font-size: 15px; letter-spacing: -0.01em; }
  .tag { font-size: 11px; color: var(--text-faint); }

  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 2px; }

  .nav {
    width: 100%;
    height: 36px;
    border: none;
    background: transparent;
    color: var(--text-dim);
    justify-content: flex-start;
    gap: 11px;
    padding: 0 10px;
    position: relative;
  }
  .nav:hover:not(.active) { background: var(--bg-hover); color: var(--text); }
  .nav.active { background: var(--accent-soft); color: var(--accent); font-weight: 600; }

  .bottom { margin-top: auto; display: flex; flex-direction: column; gap: 8px; }
  .version { font-size: 11px; padding: 0 10px; }
  .dot { width: 7px; height: 7px; border-radius: 50%; background: var(--accent); margin-left: auto; }

  main { overflow: auto; position: relative; }
  .page { padding: 26px 30px 30px; max-width: 1200px; }
  .page[hidden] { display: none; }

  .banner {
    display: flex; align-items: center; gap: 12px;
    margin: 16px 30px 0;
    padding: 8px 8px 8px 14px;
    border: 1px solid rgba(224, 168, 90, 0.35);
    background: var(--accent-soft);
    border-radius: var(--radius);
    color: var(--accent-strong);
    max-width: 1140px;
  }
  .banner span { flex: 1; color: var(--text); }
</style>
