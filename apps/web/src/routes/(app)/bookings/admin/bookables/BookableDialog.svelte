<script lang="ts">
  import type { Snippet } from "svelte";
  import type { components } from "$lib/api/schema";
  import { api } from "$lib/api/client";
  import { invalidateAll } from "$app/navigation";
  import { toast } from "$lib/stores/toast";
  import * as m from "$paraglide/messages";
  import { Button, buttonVariants } from "$lib/components/ui/button";
  import * as Dialog from "$lib/components/ui/dialog";
  import * as Select from "$lib/components/ui/select";
  import { Switch } from "$lib/components/ui/switch";
  import Label from "$lib/components/ui/label/label.svelte";
  import Input from "$lib/components/ui/input/input.svelte";
  import { optionalText } from "$lib/bookings/bookables";

  let {
    bookable,
    categories,
    doors,
    trigger,
  }: {
    /** The bookable to edit; creates a new one when unset. */
    bookable?: components["schemas"]["Bookable"];
    categories: Array<components["schemas"]["BookableCategory"]>;
    doors: Array<components["schemas"]["BookingDoor"]>;
    trigger: Snippet<[Record<string, unknown>]>;
  } = $props();

  const id = $props.id();
  let open = $state(false);
  let nameSv = $state("");
  let nameEn = $state("");
  let categoryId = $state("");
  let door = $state("");
  let enabled = $state(true);
  let error = $state<string | null>(null);
  let saving = $state(false);

  // The current door stays selectable even if the door list doesn't have it.
  const doorOptions = $derived(
    bookable?.door && !doors.some(({ name }) => name === bookable.door)
      ? [...doors, { name: bookable.door, verboseName: bookable.door }]
      : doors,
  );
  const categoryLabel = $derived(
    categories.find(({ id }) => id === categoryId)?.name ??
      m.booking_noCategory(),
  );
  const doorLabel = $derived(
    doorOptions.find(({ name }) => name === door)?.verboseName ??
      m.booking_noDoor(),
  );

  function reset() {
    nameSv = bookable?.nameSv ?? "";
    nameEn = bookable?.nameEn ?? "";
    categoryId = bookable?.categoryId ?? "";
    door = bookable?.door ?? "";
    enabled = !(bookable?.isDisabled ?? false);
    error = null;
  }

  // Go validates the names, category and door; this only shows its answer.
  async function save(event: SubmitEvent) {
    event.preventDefault();
    saving = true;
    error = null;
    const body = {
      nameSv: nameSv.trim(),
      nameEn: optionalText(nameEn),
      categoryId: categoryId || undefined,
      door: door || undefined,
      isDisabled: !enabled,
    };
    const res = bookable
      ? await api.PUT("/bookables/{id}", {
          params: { path: { id: bookable.id } },
          body,
        })
      : await api.POST("/bookables", { body });
    saving = false;
    if (res.error) {
      error = res.error.detail ?? m.booking_actionFailed();
      return;
    }
    open = false;
    toast(m.booking_bookableSaved(), "success");
    await invalidateAll();
  }
</script>

<Dialog.Root
  bind:open
  onOpenChange={(isOpen) => {
    if (isOpen) reset();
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
          {bookable ? m.booking_editBookable() : m.booking_newBookable()}
        </Dialog.Title>
      </Dialog.Header>

      <div class="flex flex-col gap-4 px-4 py-4">
        <div class="flex flex-col gap-1.5">
          <Label for="name-sv-{id}">{m.booking_nameSv()}</Label>
          <Input
            id="name-sv-{id}"
            required
            maxlength={255}
            bind:value={nameSv}
          />
        </div>

        <div class="flex flex-col gap-1.5">
          <Label for="name-en-{id}">{m.booking_nameEn()}</Label>
          <Input id="name-en-{id}" maxlength={255} bind:value={nameEn} />
        </div>

        <div class="flex flex-col gap-1.5">
          <Label for="category-{id}">{m.booking_category()}</Label>
          <Select.Root type="single" bind:value={categoryId}>
            <Select.Trigger id="category-{id}" class="w-full">
              {categoryLabel}
            </Select.Trigger>
            <Select.Content>
              <Select.Item value="" label={m.booking_noCategory()} />
              {#each categories as category (category.id)}
                <Select.Item value={category.id} label={category.name} />
              {/each}
            </Select.Content>
          </Select.Root>
        </div>

        <div class="flex flex-col gap-1.5">
          <Label for="door-{id}">{m.booking_door()}</Label>
          <Select.Root type="single" bind:value={door}>
            <Select.Trigger id="door-{id}" class="w-full">
              {doorLabel}
            </Select.Trigger>
            <Select.Content>
              <Select.Item value="" label={m.booking_noDoor()} />
              {#each doorOptions as option (option.name)}
                <Select.Item value={option.name} label={option.verboseName} />
              {/each}
            </Select.Content>
          </Select.Root>
          <p class="text-muted-foreground text-xs">{m.booking_doorHint()}</p>
        </div>

        <div class="flex items-start gap-3">
          <Switch id="enabled-{id}" bind:checked={enabled} />
          <div class="flex flex-col gap-1">
            <Label for="enabled-{id}">{m.booking_canBeBooked()}</Label>
            <p class="text-muted-foreground text-xs">
              {m.booking_disabledHint()}
            </p>
          </div>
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
