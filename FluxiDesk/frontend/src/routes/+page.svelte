<script lang="ts">
import Sidebar from '$lib/components/Sidebar.svelte';
import SearchBox from '$lib/components/SearchBox.svelte';
import DocContent from '$lib/components/DocContent.svelte';
import MonitorFrame from '$lib/components/MonitorFrame.svelte';
import { DocService } from '../bindings/changeme';
import { onMount } from 'svelte';

let nav = '';
let current = '';
let doc = { title: '', html: '', breadcrumb: '' };
let grafanaURL = '';
let tab: 'docs' | 'monitor' = 'docs';

onMount(async () => {
  nav = await DocService.GetNav();
  current = await DocService.FirstDoc();
  doc = await DocService.GetDoc(current);
  grafanaURL = await DocService.GrafanaURL();
});

async function open(slug: string) {
  current = slug;
  doc = await DocService.GetDoc(slug);
}
</script>

<header>
  <span class="title">Fluxibri Docs</span>
  <nav class="tabs">
    <button on:click={() => tab = 'docs'} class:active={tab === 'docs'}>Docs</button>
    <button on:click={() => tab = 'monitor'} class:active={tab === 'monitor'}>Monitor</button>
  </nav>
</header>
<main>
  <Sidebar {nav} select={open} />
  <div class="content">
    {#if tab === 'docs'}
      <SearchBox select={open} />
      <DocContent {doc} />
    {:else}
      <MonitorFrame {url}={grafanaURL} />
    {/if}
  </div>
</main>

<style>
:root {
  --bg-start: #181c29;
  --bg-end: #2c323d;
  --accent: #1BA7A6;
  --magenta: #E600D5;
  --highlight: #FFD447;
  --text: #F5F5F1;
  --code-bg: #0b0d16;
  --nav-bg: rgba(0,0,0,0.2);
}
body {
  margin: 0;
  font-family: 'Inter', Arial, sans-serif;
  color: var(--text);
  background: linear-gradient(180deg,var(--bg-start),var(--bg-end));
  background-size: 400% 400%;
  animation: gradient 30s ease infinite;
}
@keyframes gradient {
  0% { background-position: 0 0; }
  50% { background-position: 100% 100%; }
  100% { background-position: 0 0; }
}
header {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 1rem;
}
header .title {
  font-family: 'Space Grotesk', 'Inter', Arial, sans-serif;
  font-weight: 600;
  background: linear-gradient(90deg, var(--accent), var(--magenta));
  -webkit-background-clip: text;
  color: transparent;
}
main {
  display: flex;
  align-items: flex-start;
  gap: 1rem;
  padding: 0 1rem;
}
.tabs {
  display: flex;
  gap: 0.5rem;
}
.tabs button {
  background: transparent;
  border: 1px solid var(--accent);
  color: var(--accent);
  padding: 0.25rem 0.5rem;
  cursor: pointer;
}
.tabs button.active {
  background: var(--accent);
  color: var(--bg-start);
}
.content {
  flex: 1;
}
</style>
