<script lang="ts">
  export let doc: { title: string; html: string; breadcrumb: string } = { title: '', html: '', breadcrumb: '' };
</script>

<section>
  <div class="breadcrumb" {@html doc.breadcrumb}></div>
  {@html doc.html}
</section>

<style>
  section {
    flex: 1;
    padding: 1rem;
    margin: 1rem 0;
    background: rgba(255, 255, 255, 0.05);
    border-radius: 8px;
    box-shadow: 0 0 8px rgba(0, 0, 0, 0.5);
    max-width: 900px;
    overflow-wrap: break-word;
  }
  .breadcrumb {
    font-size: 0.9rem;
    margin-bottom: 0.5rem;
    color: var(--highlight);
  }
  section a {
    color: var(--accent);
    text-decoration: none;
  }
  section a:hover {
    color: var(--magenta);
    text-decoration: underline;
  }
</style>
