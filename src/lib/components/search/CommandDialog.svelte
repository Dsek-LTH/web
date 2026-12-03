<script lang="ts">
  import * as Command from "$lib/components/ui/command/index.js";
  import * as m from "$paraglide/messages";
  import type {
    ArticleSearchReturnAttributes,
    CommitteeSearchReturnAttributes,
    EventSearchReturnAttributes,
    GoverningDocumentSearchReturnAttributes,
    MeetingDocumentSearchReturnAttributes,
    MemberSearchReturnAttributes,
    PositionSearchReturnAttributes,
    SearchDataWithType,
    SearchResultsPage,
    SearchableIndex,
    SongSearchReturnAttributes,
  } from "$lib/search/searchTypes";
  import { availableSearchIndexes } from "$lib/search/searchTypes";
  import {
    allocateSearchSlots,
    commandSearchOrder,
    SEARCH_POOL_SIZE,
  } from "$lib/search/allocateSearchSlots";
  import { afterNavigate, goto } from "$app/navigation";
  import { onMount } from "svelte";
  import { isSearchPageData } from "$lib/utils/search";
  import Search from "@lucide/svelte/icons/search";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import MemberSearchResult from "./MemberSearchResult.svelte";
  import CommitteeSearchResult from "./CommitteeSearchResult.svelte";
  import PositionSearchResult from "./PositionSearchResult.svelte";
  import EventSearchResult from "./EventSearchResult.svelte";
  import ArticleSearchResult from "./ArticleSearchResult.svelte";
  import SongSearchResult from "./SongSearchResult.svelte";
  import DocumentSearchResult from "./DocumentSearchResult.svelte";
  import { Spinner } from "$lib/components/ui/spinner";
  import { resolve } from "$app/paths";
  import { debounce } from "$lib/utils/debounce";
  import { page } from "$app/state";

  let { open = $bindable(false) } = $props();

  let inputElement: HTMLInputElement | null = $state(null);

  let input = $state("");
  let isSearching = $state(false);
  let searchError = $state(false);
  let loadingIndex: SearchableIndex | null = $state(null);
  let results: SearchDataWithType[] = $state([]);
  let totals: Partial<Record<SearchableIndex, number>> = $state({});
  let buckets = $state<Record<SearchableIndex, number>>(
    allocateSearchSlots({}),
  );
  let requestController: AbortController | null = null;
  let requestSequence = 0;

  const SEARCH_INDEXES: SearchableIndex[] = [...availableSearchIndexes];
  const LOAD_MORE_PER_INDEX = 24;

  let groupedResults = $derived<{
    members: Array<{ type: "members"; data: MemberSearchReturnAttributes }>;
    events: Array<{ type: "events"; data: EventSearchReturnAttributes }>;
    articles: Array<{ type: "articles"; data: ArticleSearchReturnAttributes }>;
    positions: Array<{
      type: "positions";
      data: PositionSearchReturnAttributes;
    }>;
    committees: Array<{
      type: "committees";
      data: CommitteeSearchReturnAttributes;
    }>;
    governingDocuments: Array<{
      type: "governingDocuments";
      data: GoverningDocumentSearchReturnAttributes;
    }>;
    meetingDocuments: Array<{
      type: "meetingDocuments";
      data: MeetingDocumentSearchReturnAttributes;
    }>;
    songs: Array<{ type: "songs"; data: SongSearchReturnAttributes }>;
  }>({
    members: results.filter((r) => r.type === "members"),
    events: results.filter((r) => r.type === "events"),
    articles: results.filter((r) => r.type === "articles"),
    positions: results.filter((r) => r.type === "positions"),
    committees: results.filter((r) => r.type === "committees"),
    governingDocuments: results.filter((r) => r.type === "governingDocuments"),
    meetingDocuments: results.filter((r) => r.type === "meetingDocuments"),
    songs: results.filter((r) => r.type === "songs"),
  });

  let groupCounts = $derived<Record<SearchableIndex, number>>({
    committees: groupedResults.committees.length,
    positions: groupedResults.positions.length,
    members: groupedResults.members.length,
    events: groupedResults.events.length,
    articles: groupedResults.articles.length,
    songs: groupedResults.songs.length,
    governingDocuments: groupedResults.governingDocuments.length,
    meetingDocuments: groupedResults.meetingDocuments.length,
  });

  let previewCounts = $derived<Record<SearchableIndex, number>>(
    Object.fromEntries(
      commandSearchOrder.map((type) => [
        type,
        Math.min(buckets[type] ?? 0, groupCounts[type] ?? 0),
      ]),
    ) as Record<SearchableIndex, number>,
  );

  let remainingCounts = $derived<Record<SearchableIndex, number>>(
    Object.fromEntries(
      commandSearchOrder.map((type) => [
        type,
        Math.max(0, (totals[type] ?? 0) - previewCounts[type]),
      ]),
    ) as Record<SearchableIndex, number>,
  );

  const debouncedSearch = debounce(() => {
    void runSearch(input.trim());
  }, 300);

  function handleSearch() {
    if (!input.trim()) {
      debouncedSearch.cancel();
      clearSearch();
      return;
    }
    isSearching = true;
    debouncedSearch();
  }

  function clearSearch() {
    requestController?.abort();
    requestController = null;
    requestSequence += 1;
    results = [];
    totals = {};
    buckets = allocateSearchSlots({});
    loadingIndex = null;
    isSearching = false;
    searchError = false;
  }

  function countByType(items: SearchDataWithType[]) {
    const counts: Partial<Record<SearchableIndex, number>> = {};
    for (const item of items) {
      counts[item.type] = (counts[item.type] ?? 0) + 1;
    }
    return counts;
  }

  function beginRequest() {
    requestController?.abort();
    const controller = new AbortController();
    requestController = controller;
    requestSequence += 1;
    return { token: requestSequence, signal: controller.signal };
  }

  async function fetchPage(
    query: string,
    offset: number,
    limit: number,
    indexes: readonly SearchableIndex[],
    signal: AbortSignal,
  ): Promise<SearchResultsPage> {
    const url = new URL("/api/search", page.url.origin);
    url.searchParams.set("query", query);
    url.searchParams.set("indexes", JSON.stringify(indexes));
    url.searchParams.set("perIndexLimit", String(limit));
    url.searchParams.set("perIndexOffset", String(offset));

    const response = await fetch(url, { signal });
    if (!response.ok) {
      throw new Error(`Search failed: ${response.status}`);
    }

    const data: unknown = await response.json();
    if (!isSearchPageData(data)) {
      throw new Error("Invalid search response");
    }
    return data;
  }

  async function runSearch(query: string) {
    if (!query) return;

    const { token, signal } = beginRequest();
    isSearching = true;
    searchError = false;
    loadingIndex = null;
    results = [];
    totals = {};
    buckets = allocateSearchSlots({});

    try {
      const data = await fetchPage(
        query,
        0,
        SEARCH_POOL_SIZE,
        SEARCH_INDEXES,
        signal,
      );
      if (token !== requestSequence) return;

      const counts = countByType(data.results);
      const clampedTotals = { ...data.totals };
      for (const type of SEARCH_INDEXES) {
        const loaded = counts[type] ?? 0;
        // A short first page means this category has no more results.
        if (loaded < SEARCH_POOL_SIZE) {
          clampedTotals[type] = Math.min(clampedTotals[type] ?? loaded, loaded);
        }
      }

      results = data.results;
      totals = clampedTotals;
      buckets = allocateSearchSlots(counts);
    } catch (error) {
      if (signal.aborted || token !== requestSequence) return;
      console.error("Search failed", error);
      searchError = true;
      results = [];
      totals = {};
      buckets = allocateSearchSlots({});
    } finally {
      if (token === requestSequence) isSearching = false;
    }
  }

  async function loadMore(type: SearchableIndex) {
    if (isSearching || loadingIndex !== null) return;

    const bucket = buckets[type] ?? 0;
    const loaded = groupCounts[type] ?? 0;
    const total = totals[type] ?? 0;
    if (bucket >= total) return;

    const newBucket = Math.min(bucket + LOAD_MORE_PER_INDEX, total);
    buckets = { ...buckets, [type]: newBucket };
    // The already-fetched results may cover the new bucket.
    if (loaded >= newBucket) return;

    const { token, signal } = beginRequest();
    const offset = loaded;
    loadingIndex = type;

    try {
      const data = await fetchPage(
        input.trim(),
        offset,
        LOAD_MORE_PER_INDEX,
        [type],
        signal,
      );
      if (token !== requestSequence) return;
      results = [...results, ...data.results];

      const pageCount = countByType(data.results)[type] ?? 0;
      const newLoaded = loaded + pageCount;

      if (pageCount < LOAD_MORE_PER_INDEX) {
        // Short page means the category is exhausted. Clamp the total and
        // bucket to what we actually have so the row can disappear.
        totals = { ...totals, [type]: newLoaded };
        buckets = {
          ...buckets,
          [type]: Math.min(buckets[type] ?? newBucket, newLoaded),
        };
      } else {
        totals = { ...totals, ...data.totals };
      }
    } catch (error) {
      // Keep the current results; the row stays retryable.
      if (token === requestSequence) {
        console.error("Could not load more search results", error);
        buckets = { ...buckets, [type]: bucket };
      }
    } finally {
      if (token === requestSequence) loadingIndex = null;
    }
  }

  // Arrow keys and Enter are handled by the Command component itself, which
  // keeps focus in the input and highlights the selected result
  function handleKeydown(event: KeyboardEvent) {
    // Most probable case first: user just presses a key
    // We should then start searching
    if (
      (open &&
        document.activeElement !== inputElement &&
        event.key.length === 1) ||
      ((event.key === "Backspace" || event.key === "Delete") &&
        input.length > 0)
    ) {
      isSearching = true;
      inputElement?.focus();
      return;
    }

    // User presses ctrl+k or cmd+k
    if (!open && (event.ctrlKey || event.metaKey) && event.key === "k") {
      event.preventDefault();
      open = true;
      return;
    }

    // User presses escape, close the dialog and blur the input
    if (open && event.key === "Escape") {
      inputElement?.blur();
      open = false;
      return;
    }

    // If it already is open and the user presses ctrl+k or cmd+k, focus and prevent default
    if (open && (event.ctrlKey || event.metaKey) && event.key === "k") {
      event.preventDefault();
      inputElement?.focus();
      return;
    }
  }

  onMount(() => {
    document.addEventListener("keydown", handleKeydown);
    return () => {
      document.removeEventListener("keydown", handleKeydown);
    };
  });

  // Close the dialog after navigating from a result; otherwise it stays open
  // over the new page (most noticeable on mobile).
  afterNavigate(() => {
    open = false;
  });

  // Reset input when dialog closes
  $effect(() => {
    if (!open) {
      debouncedSearch.cancel();
      clearSearch();
      input = "";
    }
  });

  export { open };
</script>

{#snippet loadMoreRow(type: SearchableIndex)}
  {#if remainingCounts[type] > 0}
    <Command.Item
      value={`load-more-${type}`}
      onSelect={() => void loadMore(type)}
      disabled={isSearching || loadingIndex !== null}
    >
      {#if loadingIndex === type}
        <Spinner class="size-4" />
      {:else}
        <ChevronDown />
      {/if}
      <span>{m.search_loadMore({ count: remainingCounts[type] })}</span>
    </Command.Item>
  {/if}
{/snippet}

<Command.Dialog
  inset={page.data?.appInfo?.insets?.top ?? 0}
  bind:open
  shouldFilter={false}
>
  <Command.Input
    placeholder={m.search_search()}
    bind:value={input}
    bind:ref={inputElement}
    oninput={handleSearch}
    autofocus
    autocomplete="off"
  />
  <Command.List>
    <Command.Empty>
      {isSearching
        ? m.search_searching()
        : searchError
          ? m.search_error()
          : m.search_noResults()}
    </Command.Empty>

    {#if previewCounts.committees > 0}
      <Command.Group heading={m.search_committees()}>
        {#each groupedResults.committees.slice(0, previewCounts.committees) as result (`committee-${result.data.shortName}`)}
          <CommitteeSearchResult data={result.data} />
        {/each}
        {@render loadMoreRow("committees")}
      </Command.Group>
    {/if}

    {#if previewCounts.positions > 0}
      <Command.Group heading={m.search_positions()}>
        {#each groupedResults.positions.slice(0, previewCounts.positions) as result (`position-${result.data.dsekId}`)}
          <PositionSearchResult data={result.data} />
        {/each}
        {@render loadMoreRow("positions")}
      </Command.Group>
    {/if}

    {#if previewCounts.members > 0}
      <Command.Group heading={m.search_members()}>
        {#each groupedResults.members.slice(0, previewCounts.members) as result (`member-${result.data.studentId}`)}
          <MemberSearchResult data={result.data} />
        {/each}
        {@render loadMoreRow("members")}
      </Command.Group>
    {/if}

    {#if previewCounts.events > 0}
      <Command.Group heading={m.search_events()}>
        {#each groupedResults.events.slice(0, previewCounts.events) as result (`event-${result.data.slug}`)}
          <EventSearchResult data={result.data} />
        {/each}
        {@render loadMoreRow("events")}
      </Command.Group>
    {/if}

    {#if previewCounts.articles > 0}
      <Command.Group heading={m.search_articles()}>
        {#each groupedResults.articles.slice(0, previewCounts.articles) as result (`article-${result.data.slug}`)}
          <ArticleSearchResult data={result.data} />
        {/each}
        {@render loadMoreRow("articles")}
      </Command.Group>
    {/if}

    {#if previewCounts.songs > 0}
      <Command.Group heading={m.search_songs()}>
        {#each groupedResults.songs.slice(0, previewCounts.songs) as result (`song-${result.data.slug}`)}
          <SongSearchResult data={result.data} />
        {/each}
        {@render loadMoreRow("songs")}
      </Command.Group>
    {/if}

    {#if previewCounts.governingDocuments > 0}
      <Command.Group heading={m.search_governing_documents()}>
        {#each groupedResults.governingDocuments.slice(0, previewCounts.governingDocuments) as result (`governing-document-${result.data.url}`)}
          <DocumentSearchResult
            data={result.data}
            value={`governing-document-${result.data.url}`}
          />
        {/each}
        {@render loadMoreRow("governingDocuments")}
      </Command.Group>
    {/if}

    {#if previewCounts.meetingDocuments > 0}
      <Command.Group heading={m.search_meeting_documents()}>
        {#each groupedResults.meetingDocuments.slice(0, previewCounts.meetingDocuments) as result (`meeting-document-${result.data.url}`)}
          <DocumentSearchResult
            data={result.data}
            value={`meeting-document-${result.data.url}`}
          />
        {/each}
        {@render loadMoreRow("meetingDocuments")}
      </Command.Group>
    {/if}

    {#if input && results.length > 0}
      <Command.Separator />
      <Command.Group>
        <Command.Item
          value="advanced-search"
          onSelect={() => {
            open = false;
            // eslint-disable-next-line svelte/no-navigation-without-resolve -- resolve is used, we only add parameters, see sveltejs/kit#14750
            goto(`${resolve("/search")}?q=${encodeURIComponent(input)}`);
          }}
        >
          <Search />
          <span>{m.search_advancedSearch()}</span>
        </Command.Item>
      </Command.Group>
    {/if}
  </Command.List>
</Command.Dialog>
