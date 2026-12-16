<script lang="ts">
  import type { Snippet } from "svelte";
  import type { components } from "$lib/api/schema";
  import { api } from "$lib/api/client";
  import { invalidateAll } from "$app/navigation";
  import { toast } from "$lib/stores/toast";
  import * as m from "$paraglide/messages";
  import { Button, buttonVariants } from "$lib/components/ui/button";
  import * as Dialog from "$lib/components/ui/dialog";
  import Label from "$lib/components/ui/label/label.svelte";
  import Input from "$lib/components/ui/input/input.svelte";
  import { optionalText } from "$lib/bookings/bookables";

  let {
    category,
    trigger,
  }: {
    /** The category to edit; creates a new one when unset. */
    category?: components["schemas"]["BookableCategory"];
    trigger: Snippet<[Record<string, unknown>]>;
  } = $props();

  const id = $props.id();
  let open = $state(false);
  let nameSv = $state("");
  let nameEn = $state("");
  let error = $state<string | null>(null);
  let saving = $state(false);

  // Go validates the names; this only shows its answer.
  async function save(event: SubmitEvent) {
    event.preventDefault();
    saving = true;
    error = null;
    const body = { nameSv: nameSv.trim(), nameEn: optionalText(nameEn) };
    const res = category
      ? await api.PUT("/bookable-categories/{id}", {
          params: { path: { id: category.id } },
          body,
        })
      : await api.POST("/bookable-categories", { body });
    saving = false;
    if (res.error) {
      error = res.error.detail ?? m.booking_actionFailed();
      return;
    }
    open = false;
    toast(m.booking_categorySaved(), "success");
    await invalidateAll();
  }
</script>

<Dialog.Root
  bind:open
  onOpenChange={(isOpen) => {
    if (!isOpen) return;
    nameSv = category?.nameSv ?? "";
    nameEn = category?.nameEn ?? "";
    error = null;
  }}
>
  <Dialog.Trigger>
    {#snippet child({ props })}
      {@render trigger(props)}
    {/snippet}
  </Dialog.Trigger>

  <Dialog.Content class="sm:max-w-md">
    <form onsubmit={save} class="flex flex-col">
      <Dialog.Header>
        <Dialog.Title>
          {category ? m.booking_editCategory() : m.booking_newCategory()}
        </Dialog.Title>
      </Dialog.Header>

      <div class="flex flex-col gap-4 px-4 py-4">
        <div class="flex flex-col gap-1.5">
          <Label for="category-sv-{id}">{m.booking_nameSv()}</Label>
          <Input
            id="category-sv-{id}"
            required
            maxlength={255}
            bind:value={nameSv}
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <Label for="category-en-{id}">{m.booking_nameEn()}</Label>
          <Input id="category-en-{id}" maxlength={255} bind:value={nameEn} />
        </div>

        {#if error}
          <p class="text-destructive text-sm">{error}</p>
        {/if}
      </div>

      <Dialog.Footer class="px-4 py-3">
        <Dialog.Close
          type="button"
          class={buttonVariants({ variant: "outline" })}
        >
          {m.cancel()}
        </Dialog.Close>
        <Button type="submit" disabled={saving}>{m.save()}</Button>
      </Dialog.Footer>
    </form>
  </Dialog.Content>
</Dialog.Root>
