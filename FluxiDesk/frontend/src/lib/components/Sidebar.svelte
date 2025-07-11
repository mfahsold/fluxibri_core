<script lang="ts">
  export let nav = '';
  export let select: (slug: string) => void = () => {};

  function handle(e: MouseEvent) {
    const a = (e.target as HTMLElement).closest('a');
    if (a) {
      e.preventDefault();
      const href = a.getAttribute('href') || '';
      select(href.split('/').pop() || '');
    }
  }
</script>

<nav on:click={handle}>
  {@html nav}
</nav>

<style>
  nav {
    background: var(--nav-bg);
    padding: 0.5rem 1rem;
    border-right: 1px solid var(--highlight);
    box-shadow: 0 2px 4px rgba(0, 0, 0, 0.5);
    max-height: calc(100vh - 5rem);
    overflow-y: auto;
    width: 250px;
  }
  nav a {
    color: var(--accent);
    text-decoration: none;
  }
  nav a:hover {
    color: var(--magenta);
  }
  nav a.active {
    color: var(--text);
    font-weight: 600;
  }
</style>
