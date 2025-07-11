<script lang="ts">
  import { DocService } from '../../bindings/changeme';
  export let select: (slug: string) => void = () => {};
  let query = '';
  let results: {slug: string; title: string}[] = [];

  async function run() {
    if (!query.trim()) {
      results = [];
      return;
    }
    results = await DocService.Search(query);
  }
</script>

<div class="search">
  <input type="text" bind:value={query} placeholder="Search docs" on:input={run} />
  <ul>
    {#each results as r}
      <li><a href="#" on:click|preventDefault={() => select(r.slug)}>{r.title}</a></li>
    {/each}
  </ul>
</div>

<style>
  .search input {
    width: 100%;
    padding: 0.25rem;
    margin-bottom: 0.5rem;
  }
  .search ul {
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .search a {
    color: var(--accent);
    text-decoration: none;
  }
  .search a:hover {
    color: var(--magenta);
  }
</style>
