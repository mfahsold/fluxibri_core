<script lang="ts">
  export let url = '';
</script>

<iframe {url} class="grafana" />

<style>
  .grafana {
    width: 100%;
    height: calc(100vh - 5rem);
    border: none;
  }
</style>
