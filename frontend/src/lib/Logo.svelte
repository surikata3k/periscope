<script lang="ts">
  let { size = 28 }: { size?: number } = $props();
</script>

<!-- Periscope mark: a periscope tube rising from the ground and looking out, with signal arcs. -->
<svg width={size} height={size} viewBox="0 0 64 64" aria-hidden="true">
  <rect width="64" height="64" rx="15" fill="#1c222b" />
  <path d="M22 54V26a9 9 0 0 1 9-9h7" fill="none" stroke="#e0a85a" stroke-width="7" stroke-linecap="round" />
  <rect x="35" y="10" width="13" height="14" rx="3.5" fill="#e0a85a" />
  <path d="M52.5 12.5a7 7 0 0 1 0 9" fill="none" stroke="#f0bd74" stroke-width="2.6" stroke-linecap="round" />
  <path d="M56.5 9a12 12 0 0 1 0 16" fill="none" stroke="#f0bd74" stroke-width="2.6" stroke-linecap="round" opacity="0.55" />
  <path d="M12 54h20" stroke="#677182" stroke-width="3" stroke-linecap="round" />
</svg>
