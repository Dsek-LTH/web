<script lang="ts">
  import type { components } from "$lib/api/schema";
  import { api } from "$lib/api/client";
  import { invalidateAll } from "$app/navigation";
  import { toast } from "$lib/stores/toast";
  import * as m from "$paraglide/messages";
  import { Button } from "$lib/components/ui/button";
  import { Badge } from "$lib/components/ui/badge";
  import { Switch } from "$lib/components/ui/switch";
  import SetPageTitle from "$lib/components/nav/SetPageTitle.svelte";
  import {
    ArrowLeftIcon,
    DoorOpenIcon,
    PencilIcon,
    PlusIcon,
  } from "@lucide/svelte";
  import {
    bookablesPerCategory,
    toBookableInput,
  } from "$lib/bookings/bookables";
  import BookableDialog from "./BookableDialog.svelte";
  import CategoryDialog from "./CategoryDialog.svelte";
  import type { PageData } from "./$types";

  let { data }: { data: PageData } = $props();

  const groups = $derived(
    bookablesPerCategory(data.categories, data.bookables),
  );
  const doorNames = $derived(
    new Map(data.doors.map(({ name, verboseName }) => [name, verboseName])),
  );

  // Ids of bookables whose enabled switch is waiting on Go.
  let saving = $state<string[]>([]);

  async function setEnabled(
    bookable: components["schemas"]["Bookable"],
    enabled: boolean,
  ) {
    saving = [...saving, bookable.id];
    const res = await api.PUT("/bookables/{id}", {
      params: { path: { id: bookable.id } },
      body: toBookableInput(bookable, { isDisabled: !enabled }),
    });
    if (res.error) toast(res.error.detail ?? m.booking_actionFailed(), "error");
    await invalidateAll();
    saving = saving.filter((id) => id !== bookable.id);
  }
</script>

<SetPageTitle title={m.booking_manageBookables()} />

<div class="layout-container max-w-3xl">
  <div
    class="mb-6 flex flex-col gap-4 sm:mb-8 sm:flex-row sm:items-center sm:justify-between"
  >
    <h2>{m.booking_manageBookables()}</h2>
    <div class="flex flex-wrap gap-2 *:flex-1 sm:*:flex-none">
      <Button variant="outline" href="/bookings/admin">
        <ArrowLeftIcon class="size-4" />
        {m.booking_goBack()}
      </Button>
      {#if data.canCreate}
        <CategoryDialog>
          {#snippet trigger(props)}
            <Button {...props} variant="outline">
              <PlusIcon class="size-4" />
              {m.booking_newCategory()}
            </Button>
          {/snippet}
        </CategoryDialog>
        <BookableDialog categories={data.categories} doors={data.doors}>
          {#snippet trigger(props)}
            <Button {...props}>
              <PlusIcon class="size-4" />
              {m.booking_newBookable()}
            </Button>
          {/snippet}
        </BookableDialog>
      {/if}
    </div>
  </div>

  <p class="text-muted-foreground mb-6 text-sm">{m.booking_disabledHint()}</p>

  <div class="space-y-8">
    {#each groups as group (group.category?.id ?? "")}
      <section class="space-y-2">
        <div class="flex items-center gap-2">
          <h4 class="m-0">{group.category?.name ?? m.booking_other()}</h4>
          {#if group.category && data.canUpdate}
            <CategoryDialog category={group.category}>
              {#snippet trigger(props)}
                <Button
                  {...props}
                  variant="ghost"
                  size="icon-sm"
                  aria-label={m.booking_editCategory()}
                >
                  <PencilIcon class="size-4" />
                </Button>
              {/snippet}
            </CategoryDialog>
          {/if}
        </div>

        {#if group.items.length === 0}
          <p class="text-muted-foreground text-sm">{m.booking_noBookables()}</p>
        {:else}
          <ul class="ml-0 list-none divide-y rounded-lg border">
            {#each group.items as bookable (bookable.id)}
              <li class="flex items-center gap-3 px-4 py-3">
                <div class="min-w-0 flex-1">
                  <p class="flex flex-wrap items-center gap-2 font-medium">
                    <span class="break-words">{bookable.name}</span>
                    {#if bookable.isDisabled}
                      <Badge variant="outline">{m.booking_disabled()}</Badge>
                    {/if}
                  </p>
                  {#if bookable.door}
                    <p
                      class="text-muted-foreground flex items-center gap-1 text-sm"
                    >
                      <DoorOpenIcon class="size-3.5" />
                      {doorNames.get(bookable.door) ?? bookable.door}
                    </p>
                  {/if}
                </div>
                {#if data.canUpdate}
                  <Switch
                    checked={!bookable.isDisabled}
                    disabled={saving.includes(bookable.id)}
                    onCheckedChange={(checked) => setEnabled(bookable, checked)}
                    aria-label={m.booking_canBeBooked()}
                  />
                  <BookableDialog
                    {bookable}
                    categories={data.categories}
                    doors={data.doors}
                  >
                    {#snippet trigger(props)}
                      <Button
                        {...props}
                        variant="outline"
                        size="icon-sm"
                        aria-label={m.booking_editBookable()}
                      >
                        <PencilIcon class="size-4" />
                      </Button>
                    {/snippet}
                  </BookableDialog>
                {/if}
              </li>
            {/each}
          </ul>
        {/if}
      </section>
    {/each}
  </div>
</div>
