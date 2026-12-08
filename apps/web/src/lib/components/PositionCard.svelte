<script lang="ts">
  import CommitteeSymbol from "$lib/components/images/CommitteeSymbol.svelte";
  import { getPositionLink } from "$lib/utils/positions";
  import type { components } from "$lib/api/schema";
  import { isElectus } from "$lib/utils/mandates";
  import * as m from "$paraglide/messages";

  let {
    mandate,
    compact = false,
  }: {
    // Only `.id`, `.phadderIn`, `.position` and `.startDate` are read -
    // `startDate` is a Date or the schema's string, since the caller may
    // hold real `Date` objects for its own grouping logic.
    mandate: Pick<components["schemas"]["Mandate"], "id" | "phadderIn"> & {
      position: components["schemas"]["Position"];
      startDate?: Date | string;
    };
    compact?: boolean;
  } = $props();

  const positionName = $derived(
    mandate.phadderIn
      ? `${mandate.position?.name} i ${mandate.phadderIn.name}`
      : mandate.position?.name,
  );
  // A mandate that hasn't started yet: elected, not in office.
  const title = $derived(
    positionName && isElectus(mandate.startDate)
      ? `${positionName} ${m.electus()}`
      : positionName,
  );
</script>

<div
  class="{compact
    ? 'gap-2'
    : 'w-84 gap-4 border-[1px] p-3'} inline-flex flex-row items-center rounded-md"
>
  {#if mandate.position && mandate.position.committee}<a
      href="/committees/{mandate.position.committee.shortName}"
    >
      {#if mandate.phadderIn?.imageUrl}
        <img
          src={mandate.phadderIn.imageUrl}
          alt="{mandate.phadderIn.name} logo"
          class="size-6 rounded-sm object-contain"
        />
      {:else}
        <CommitteeSymbol size="sm" committee={mandate.position.committee} />
      {/if}
    </a>{/if}
  <div class="flex flex-col justify-center">
    <a href={getPositionLink(mandate.position.id)}>
      {#if compact}
        <h5 class="hover:text-muted-foreground transition-all">
          {title}
        </h5>
      {:else}<h6 class="hover:text-muted-foreground transition-all">
          {title}
        </h6>{/if}
    </a>
    {#if !compact}
      <a
        class="hover:text-muted-foreground transition-all"
        href="/committees/{mandate?.position?.committee?.shortName}"
      >
        <p class="mt-0">{mandate.position?.committee?.name}</p>
      </a>
    {/if}
  </div>
</div>
