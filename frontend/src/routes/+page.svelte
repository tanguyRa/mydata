<script lang="ts">
  import { onMount } from 'svelte';

  const apiBase = import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8080';
  let health = 'checking...';

  async function checkHealth() {
    try {
      const res = await fetch(`${apiBase}/healthz`);
      const data = await res.json();
      health = `${data.status} (${data.service})`;
    } catch {
      health = 'unreachable';
    }
  }

  onMount(() => {
    checkHealth();
  });
</script>

<main>
  <h1>mydata</h1>
  <p>Backend health: {health}</p>
</main>

<style>
  main {
    margin: 2rem auto;
    max-width: 42rem;
    font-family: "IBM Plex Sans", "Segoe UI", sans-serif;
    padding: 1rem;
  }

  h1 {
    margin-bottom: 0.5rem;
    font-size: 2rem;
  }
</style>
