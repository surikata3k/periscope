<script lang="ts">
  import { onMount } from 'svelte';
  import { SettingsService, UpdateService } from '../../bindings/github.com/surikata3k/periscope';
  import type { SettingsView, UpdateInfo } from '../../bindings/github.com/surikata3k/periscope/models';
  import Icon from '../lib/Icon.svelte';
  import Logo from '../lib/Logo.svelte';
  import { errText } from '../lib/util';

  let { update }: { update: UpdateInfo | null } = $props();

  let s = $state<SettingsView | null>(null);
  let error = $state('');

  async function load() {
    s = await SettingsService.Get();
  }
  onMount(load);

  async function setAutostart(on: boolean) {
    try {
      await SettingsService.SetStartWithWindows(on);
    } catch (e) {
      error = errText(e);
    }
    load();
  }

  async function setUpdates(on: boolean) {
    await SettingsService.SetCheckUpdates(on);
    load();
  }

  async function checkNow() {
    error = '';
    try {
      await UpdateService.CheckNow();
    } catch (e) {
      error = errText(e);
    }
  }

  const open = (url: string) => SettingsService.OpenURL(url);
</script>

<header class="head">
  <h1>Settings</h1>
</header>

{#if error}<div class="error-box">{error}</div>{/if}

{#if s}
  <section class="panel group">
    <h2>General</h2>
    <label class="row">
      <div>
        <div>Start with Windows</div>
        <div class="faint small">Periscope opens in the tray when you sign in.</div>
      </div>
      <input type="checkbox" class="switch" checked={s.startWithWindows} onchange={(e) => setAutostart(e.currentTarget.checked)} />
    </label>
    <div class="row static">
      <div>
        <div>Close and minimise to tray</div>
        <div class="faint small">Closing or minimising the window keeps Periscope running next to the clock. Use Quit in the tray menu to exit.</div>
      </div>
    </div>
  </section>

  <section class="panel group">
    <h2>Updates</h2>
    <label class="row">
      <div>
        <div>Check for updates automatically</div>
        <div class="faint small">Looks for a new release every few hours. Nothing is installed until you agree.</div>
      </div>
      <input type="checkbox" class="switch" checked={s.checkUpdates} onchange={(e) => setUpdates(e.currentTarget.checked)} />
    </label>
    <div class="row static">
      <div>
        {#if update}
          <div>Version <strong>{update.version}</strong> is available.</div>
          <div class="faint small">You have {s.version}.</div>
        {:else}
          <div>You have version {s.version === 'dev' ? 'dev' : s.version}.</div>
        {/if}
      </div>
      <button class={[!!update && 'primary']} onclick={checkNow} disabled={s.version === 'dev'}>
        <Icon name={update ? 'download' : 'refresh'} size={16} /> {update ? 'Install update' : 'Check now'}
      </button>
    </div>
  </section>

  <section class="panel group about">
    <Logo size={52} />
    <div class="grow">
      <div class="title">Periscope</div>
      <p class="dim">A network toolkit that lives in your system tray. Free software under the GNU GPL v3.</p>
      <div class="links">
        <button class="small" onclick={() => open(s!.homepage)}><Icon name="external" size={14} /> Website</button>
        <button class="small" onclick={() => open(s!.repository)}><Icon name="external" size={14} /> Source code</button>
        <button class="small" onclick={() => open(s!.repository + '/issues/new/choose')}><Icon name="external" size={14} /> Report a problem</button>
      </div>
    </div>
  </section>
{/if}

<style>
  .head { margin-bottom: 18px; }
  .group { max-width: 720px; margin-bottom: 14px; padding: 6px 18px; }
  .group h2 { margin: 12px 0 4px; }
  .row { display: flex; align-items: center; justify-content: space-between; gap: 20px; padding: 12px 0; border-top: 1px solid var(--line); cursor: pointer; }
  .group h2 + .row { border-top: none; }
  .row.static { cursor: default; }
  .small { font-size: 12px; }
  .switch {
    appearance: none; width: 40px; height: 22px; border-radius: 11px; flex-shrink: 0;
    background: var(--line-strong); position: relative; cursor: pointer; transition: background 0.15s;
  }
  .switch::after {
    content: ''; position: absolute; top: 3px; left: 3px; width: 16px; height: 16px; border-radius: 50%;
    background: var(--text); transition: transform 0.15s;
  }
  .switch:checked { background: var(--accent); }
  .switch:checked::after { transform: translateX(18px); background: var(--accent-ink); }
  .switch:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .about { display: flex; gap: 18px; align-items: flex-start; padding: 18px; }
  .grow { flex: 1; }
  .title { font-size: 17px; font-weight: 600; margin-bottom: 2px; }
  .links { display: flex; gap: 8px; margin-top: 12px; flex-wrap: wrap; }
</style>
