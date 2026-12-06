<script lang="ts">
  import { enhance } from "$app/forms";
  import { invalidateAll } from "$app/navigation";
  import { onMount } from "svelte";
  import type { SubmitFunction } from "@sveltejs/kit";
  import { Button } from "$lib/components/ui/button/index.js";
  import { Badge } from "$lib/components/ui/badge/index.js";
  import { Input } from "$lib/components/ui/input/index.js";
  import * as Table from "$lib/components/ui/table/index.js";
  import MemberAvatar from "$lib/components/member/MemberAvatar.svelte";
  import { getFullName } from "$lib/utils/client/member";
  import * as m from "$paraglide/messages";
  import ArrowLeft from "@lucide/svelte/icons/arrow-left";
  import DoorOpen from "@lucide/svelte/icons/door-open";
  import Download from "@lucide/svelte/icons/download";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Check from "@lucide/svelte/icons/check";
  import Undo2 from "@lucide/svelte/icons/undo-2";
  import Search from "@lucide/svelte/icons/search";
  import ArrowUpDown from "@lucide/svelte/icons/arrow-up-down";
  import {
    releaseStatusLabel,
    releaseStatusBadgeVariant,
    formatTicketDate,
  } from "$lib/utils/ticketRelease";

  let { data, form } = $props();

  const POLL_INTERVAL_MS = 5000;

  let search = $state("");
  let sortAscending = $state(true);
  // Which row has a check-in request in flight, so only its button is
  // disabled and polling doesn't race with the request.
  let pendingMemberId = $state<string | null>(null);

  type RosterEntry = (typeof data.roster)[number];

  const nameOf = (entry: RosterEntry) =>
    entry.member ? getFullName(entry.member) : entry.memberId;

  const visibleRoster = $derived.by(() => {
    const query = search.trim().toLowerCase();
    const direction = sortAscending ? 1 : -1;
    return data.roster
      .filter(
        (entry) =>
          !query ||
          nameOf(entry).toLowerCase().includes(query) ||
          entry.memberId.toLowerCase().includes(query),
      )
      .sort((a, b) => direction * nameOf(a).localeCompare(nameOf(b), "sv"));
  });

  const checkedInCount = $derived(
    data.roster.filter((entry) => entry.checkedInAt).length,
  );

  const submitAction =
    (memberId: string): SubmitFunction =>
    () => {
      pendingMemberId = memberId;
      return async ({ update }) => {
        pendingMemberId = null;
        // Keep the search box as is - staff check in many people in a row.
        await update({ reset: false });
      };
    };

  // Other staff check people in at the same time, so refresh the roster
  // regularly while the tab is visible.
  onMount(() => {
    const poll = setInterval(() => {
      if (pendingMemberId !== null || document.visibilityState !== "visible")
        return;
      invalidateAll();
    }, POLL_INTERVAL_MS);
    return () => clearInterval(poll);
  });
</script>

<div class="mx-auto w-full max-w-3xl px-4 py-8">
  <Button
    variant="ghost"
    href="/admin/tickets"
    class="mb-6 flex items-center gap-2"
  >
    <ArrowLeft class="h-4 w-4" />
    {m.ticketRelease_back()}
  </Button>

  <div class="mb-6 flex items-start justify-between gap-4">
    <div>
      <div class="flex items-center gap-3">
        <h1 class="text-3xl font-bold">{data.release.title}</h1>
        <Badge variant={releaseStatusBadgeVariant(data.release.status)}>
          {releaseStatusLabel(data.release.status)}
        </Badge>
      </div>
      {#if data.release.location}
        <p class="text-muted-foreground mt-1 flex items-center gap-1.5">
          <DoorOpen class="h-4 w-4" />
          {data.release.location}
        </p>
      {/if}
    </div>
    <div class="flex shrink-0 items-center gap-2">
      <Button variant="outline" href="/admin/tickets/{data.release.id}/edit">
        <Pencil class="h-4 w-4" />
        {m.ticketRelease_admin_edit()}
      </Button>
      <Button variant="outline" href="/tickets/{data.release.id}">
        {m.ticketRelease_admin_viewPublic()}
      </Button>
    </div>
  </div>

  <div class="mb-3 flex items-center justify-between">
    <div class="flex items-baseline gap-3">
      <h2 class="text-xl font-semibold">
        {m.ticketRelease_admin_roster_title()}
      </h2>
      {#if data.roster.length > 0}
        <span class="text-muted-foreground text-sm">
          {m.ticketRelease_admin_roster_arrived({
            checkedIn: checkedInCount,
            total: data.roster.length,
          })}
        </span>
      {/if}
    </div>
    {#if data.roster.length > 0}
      <Button
        variant="outline"
        href="/admin/tickets/{data.release.id}/csv"
        class="flex items-center gap-2"
      >
        <Download class="h-4 w-4" />
        {m.ticketRelease_admin_roster_downloadCsv()}
      </Button>
    {/if}
  </div>

  {#if form?.message}
    <p class="text-destructive mb-3 text-sm">
      {m.ticketRelease_admin_roster_checkInError({ error: form.message })}
    </p>
  {/if}

  {#if data.roster.length === 0}
    <p class="text-muted-foreground">
      {m.ticketRelease_admin_roster_empty()}
    </p>
  {:else}
    <div class="relative mb-3">
      <Search
        class="text-muted-foreground absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2"
      />
      <Input
        type="search"
        bind:value={search}
        placeholder={m.ticketRelease_admin_roster_search_placeholder()}
        class="pl-9"
      />
    </div>
    <div class="overflow-x-auto">
      <Table.Root>
        <Table.Header>
          <Table.Row>
            <Table.Head>
              <button
                type="button"
                class="flex items-center gap-1.5"
                title={m.ticketRelease_admin_roster_sortByName()}
                onclick={() => (sortAscending = !sortAscending)}
              >
                {m.ticketRelease_admin_roster_col_name()}
                <ArrowUpDown class="h-3.5 w-3.5" />
              </button>
            </Table.Head>
            <Table.Head
              >{m.ticketRelease_admin_roster_col_foodPreference()}</Table.Head
            >
            <Table.Head
              >{m.ticketRelease_admin_roster_col_requestedAt()}</Table.Head
            >
            <Table.Head class="text-right"
              >{m.ticketRelease_admin_roster_col_checkIn()}</Table.Head
            >
          </Table.Row>
        </Table.Header>
        <Table.Body>
          {#each visibleRoster as entry (entry.memberId)}
            <Table.Row>
              <Table.Cell>
                <div class="flex items-center gap-3">
                  <MemberAvatar
                    class="h-8 w-8"
                    member={entry.member ?? {
                      picturePath: null,
                      firstName: null,
                      lastName: null,
                    }}
                  />
                  <span class="font-medium">
                    {entry.member ? getFullName(entry.member) : entry.memberId}
                  </span>
                </div>
              </Table.Cell>
              <Table.Cell>{entry.member?.foodPreference ?? ""}</Table.Cell>
              <Table.Cell>
                {formatTicketDate(entry.requestedAt)}
              </Table.Cell>
              <Table.Cell>
                <div class="flex items-center justify-end gap-3">
                  {#if entry.checkedInAt}
                    <span class="text-muted-foreground text-xs">
                      {m.ticketRelease_admin_roster_checkedInAt({
                        time: formatTicketDate(entry.checkedInAt),
                      })}
                    </span>
                  {/if}
                  <form
                    method="POST"
                    action={entry.checkedInAt ? "?/undoCheckIn" : "?/checkIn"}
                    use:enhance={submitAction(entry.memberId)}
                  >
                    <input
                      type="hidden"
                      name="memberId"
                      value={entry.memberId}
                    />
                    <Button
                      type="submit"
                      size="sm"
                      variant={entry.checkedInAt ? "outline" : undefined}
                      disabled={pendingMemberId === entry.memberId}
                    >
                      {#if entry.checkedInAt}
                        <Undo2 class="h-4 w-4" />
                        {m.ticketRelease_admin_roster_undoCheckIn()}
                      {:else}
                        <Check class="h-4 w-4" />
                        {m.ticketRelease_admin_roster_checkIn()}
                      {/if}
                    </Button>
                  </form>
                </div>
              </Table.Cell>
            </Table.Row>
          {:else}
            <Table.Row>
              <Table.Cell colspan={4} class="text-muted-foreground text-center">
                {m.ticketRelease_admin_roster_noMatches()}
              </Table.Cell>
            </Table.Row>
          {/each}
        </Table.Body>
      </Table.Root>
    </div>
  {/if}
</div>
