<script lang="ts">
  import InfoPageEditor from "$lib/components/info/InfoPageEditor.svelte";
  import type { PageData } from "./$types";

  let { data }: { data: PageData } = $props();
</script>

<!-- Keyed so the editor state is reset when another page is opened. -->
{#key data.page.id}
  <InfoPageEditor page={data.page} />
{/key}
