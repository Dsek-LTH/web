<script lang="ts">
  import type { components } from "$lib/api/schema";
  import { getFileUrl } from "$lib/files/client";
  import { cn } from "$lib/utils";
  import type { EventHandler } from "svelte/elements";

  let {
    committee,
    useMono,
    class: klass,
    override,
  }: {
    committee:
      | Pick<
          components["schemas"]["Committee"],
          "darkImageUrl" | "lightImageUrl" | "monoImageUrl" | "nameSv"
        >
      | undefined;
    useMono?: boolean;
    class?: string;
    override?: "light" | "dark";
  } = $props();

  const FALLBACK = {
    mono: "https://raw.githubusercontent.com/Dsek-LTH/grafik/refs/heads/main/guild/dsek/bw.svg",
    color:
      "https://raw.githubusercontent.com/Dsek-LTH/grafik/refs/heads/main/guild/dsek/color.svg",
  };

  /**
   * Fall back to the guild logo if the committee icon doesn't load. Only
   * once: if the logo fails too, setting it again would fail again and
   * request it in an endless loop.
   */
  const onError =
    (fallback: string): EventHandler =>
    (event) => {
      if (
        event.target instanceof HTMLImageElement &&
        event.target.src !== fallback
      ) {
        event.target.src = fallback;
      }
    };

  let lightClass = $derived(
    cn(
      override ? "hidden" : "block dark:hidden",
      override == "dark" ? "block" : "",
    ),
  );

  let darkClass = $derived(
    cn(
      override ? "hidden" : "hidden dark:block",
      override == "light" ? "block" : "",
    ),
  );
</script>

<!-- 
  @component
  This component renders an icon for a committee. It will render a colored 
  icon by default (with respect to the user's theme), but can be set to
  render a monochrome icon instead. It fallbacks to the guild logo if
  the committee icon is not available.

  Note that `darkImageUrl` corresponds to the icon used in dark theme, 
  and `lightImageUrl` corresponds to the icon used in light theme.
-->

{#if useMono}
  <img
    src={getFileUrl(committee?.monoImageUrl) ?? FALLBACK.mono}
    alt="{committee?.nameSv} icon"
    onerror={onError(FALLBACK.mono)}
    class={klass}
  />
{:else}
  <!-- dark/light support -->
  <img
    src={getFileUrl(committee?.darkImageUrl) ?? FALLBACK.color}
    alt="{committee?.nameSv} dark theme icon"
    class={cn(darkClass, klass)}
    onerror={onError(FALLBACK.color)}
  />
  <img
    src={getFileUrl(committee?.lightImageUrl) ?? FALLBACK.color}
    alt="{committee?.nameSv} light theme icon"
    class={cn(lightClass, klass)}
    onerror={onError(FALLBACK.color)}
  />
{/if}
