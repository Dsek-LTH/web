<script lang="ts">
  import { Label } from "$lib/components/ui/label";
  import * as Select from "$lib/components/ui/select";
  import * as m from "$paraglide/messages";
  import Eye from "@lucide/svelte/icons/eye";
  import type { Audience } from "@prisma/client";

  let {
    value = $bindable(),
    audiences,
    name,
    error,
    id = "audience",
    class: className = "",
  }: {
    value: Audience;
    /** The audiences to offer, see `selectableAudiences`. */
    audiences: Audience[];
    /** Set to post the value as a regular form field. */
    name?: string;
    /** Validation error to show under the select. */
    error?: string;
    id?: string;
    class?: string;
  } = $props();

  const labels = {
    PUBLIC: m.audience_PUBLIC,
    NOLLNING: m.audience_NOLLNING,
    BOARD: m.audience_BOARD,
    DCHIP: m.audience_DCHIP,
  } satisfies Record<Audience, () => string>;
</script>

<div class="flex flex-col gap-1.5 {className}">
  <Label for={id}>{m.audience_label()}</Label>
  <Select.Root
    type="single"
    {name}
    bind:value={() => value, (selected) => (value = selected as Audience)}
  >
    <Select.Trigger {id} class="w-full">
      <Eye />
      <div class="overflow-hidden text-ellipsis">{labels[value]()}</div>
    </Select.Trigger>
    <Select.Content>
      {#each audiences as audience (audience)}
        <Select.Item value={audience}>{labels[audience]()}</Select.Item>
      {/each}
    </Select.Content>
  </Select.Root>
  {#if error}
    <p class="text-destructive text-sm">{error}</p>
  {/if}
</div>
