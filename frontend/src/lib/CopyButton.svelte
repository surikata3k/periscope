<script lang="ts">
  import { Clipboard } from '@wailsio/runtime';
  import Icon from './Icon.svelte';

  let { text, label = 'Copy' }: { text: string; label?: string } = $props();
  let copied = $state(false);

  async function copy() {
    if (!text) return;
    await Clipboard.SetText(text);
    copied = true;
    setTimeout(() => (copied = false), 1200);
  }
</script>

<button class="ghost small copy" title={label} aria-label={label} onclick={copy} disabled={!text}>
  <Icon name={copied ? 'check' : 'copy'} size={14} />
</button>

<style>
  .copy { width: 28px; padding: 0; justify-content: center; }
</style>
