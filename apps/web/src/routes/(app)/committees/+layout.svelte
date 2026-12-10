<script lang="ts">
  import CommitteeIcon from "$lib/components/images/CommitteeIcon.svelte";
  import CommitteePlaceholder from "$lib/components/images/CommitteePlaceholder.svelte";
  import type { Snippet } from "svelte";
  import { onMount } from "svelte";
  import type { CommitteeLoadData } from "./committee";

  import ArrowLeft from "@lucide/svelte/icons/arrow-left";
  import Pen from "@lucide/svelte/icons/pen";

  import { buttonVariants } from "$lib/components/ui/button";
  import * as Dialog from "$lib/components/ui/dialog";
  import { cn } from "$lib/utils";
  import EditDetailForm from "./EditDetailForm.svelte";

  import * as m from "$paraglide/messages";
  import LinksDialog from "./LinksDialog.svelte";
  import DOMPurify from "isomorphic-dompurify";
  import { Marked } from "marked";
  import apiNames from "$lib/utils/apiNames";
  import { page } from "$app/state";
  import { afterNavigate } from "$app/navigation";
  import SetPageTitle from "$lib/components/nav/SetPageTitle.svelte";

  let { data, children }: { data: CommitteeLoadData; children: Snippet } =
    $props();

  let canEdit = $state(
    !!page.data.user?.policies.includes(apiNames.COMMITTEE.UPDATE),
  );

  let committee = $derived(data.committee);
  let failedBannerUrl = $state<string | null>(null);
  const hasBanner = $derived(
    !!committee.bannerUrl && failedBannerUrl !== committee.bannerUrl,
  );

  const renderer = {
    // needed to preserve line breaks
    br(): string {
      return `
            <span><br /></span>`;
    },
  };

  const breakMarked = new Marked();

  breakMarked.use({ renderer });

  const HEADER_OFFSET = 96; // matches `scroll-mt-24`

  let activeSection = $state("about");

  // Highlights the sidebar link for the section at the top of the viewport.
  function updateActiveSection() {
    let active = "about";
    for (const id of ["members", "news"]) {
      const el = document.getElementById(id);
      if (el && el.getBoundingClientRect().top <= HEADER_OFFSET) active = id;
    }
    // A short last section can never reach the top, so at page bottom it's active.
    if (
      document.getElementById("news") &&
      window.innerHeight + window.scrollY >=
        document.documentElement.scrollHeight - 2
    ) {
      active = "news";
    }
    activeSection = active;
  }

  onMount(() => {
    window.addEventListener("scroll", updateActiveSection, { passive: true });
    return () => window.removeEventListener("scroll", updateActiveSection);
  });

  afterNavigate(updateActiveSection);
</script>

<SetPageTitle title={committee.name} />

<div class="sm:layout-container sm:py-0">
  <div class="border-x-[1px] border-t-[1px] border-b-[1px] p-2 sm:border-t-0">
    <header
      class="bg-muted-background relative h-60 overflow-hidden rounded-md"
    >
      <div class="absolute inset-0" aria-hidden="true">
        <CommitteePlaceholder {committee} class="absolute inset-0 size-full" />
      </div>
      {#if hasBanner}
        {@const url = committee.bannerUrl}
        {#key url}
          <img
            src={url}
            alt=""
            class="absolute inset-0 size-full object-cover opacity-0"
            onload={(event) =>
              (event.currentTarget as HTMLImageElement).classList.replace(
                "opacity-0",
                "opacity-100",
              )}
            onerror={(event) =>
              (failedBannerUrl = (
                event.currentTarget as HTMLImageElement
              ).getAttribute("src"))}
          />
        {/key}
      {/if}
      <div
        class="absolute bottom-1 left-4 flex flex-col sm:bottom-4 sm:flex-row sm:gap-4"
      >
        <CommitteeIcon
          override={hasBanner
            ? committee.isBannerTextLight
              ? "light"
              : "dark"
            : undefined}
          class="size-16"
          {committee}
        />
        <h1
          class={cn(
            hasBanner
              ? committee.isBannerTextLight
                ? "text-white"
                : "text-black"
              : "text-foreground",
            "text-3xl sm:text-[48px]",
          )}
        >
          {committee.name}
        </h1>
      </div>
      {#if canEdit}
        <Dialog.Root>
          <Dialog.Trigger
            class={cn(
              "absolute top-4 right-4",
              buttonVariants({ size: "icon-sm", variant: "outline" }),
            )}
          >
            <Pen />
          </Dialog.Trigger>

          <Dialog.Content
            class="z-51 max-h-[80vh] overflow-y-scroll sm:max-w-[425px]"
          >
            <EditDetailForm {data} />
          </Dialog.Content>
        </Dialog.Root>
      {/if}
    </header>
  </div>
  <div class="flex flex-col sm:flex-row">
    <aside
      class="bg-muted-background flex flex-col border-r-[1px] border-b-[1px] border-l-[1px] sm:w-64 sm:border-r-0 sm:border-b-0"
    >
      <!-- Keeps the column background full height while the content sticks. -->
      <div
        class="flex flex-col gap-4 p-8 sm:sticky sm:top-20 sm:max-h-[calc(100vh-6rem)] sm:overflow-y-auto"
      >
        <a
          class="flex flex-row items-center gap-1 font-medium"
          href="/about#committees"
        >
          <ArrowLeft class="size-4" />{m.back()}
        </a>
        <div
          class="[&_a]:text-muted-foreground [&_a]:hover:text-foreground flex flex-col gap-1 leading-normal [&_a]:transition-all [&_strong]:font-medium"
        >
          <span class="font-medium">{committee.name}</span>
          <a
            href="/committees/{committee.shortName}"
            aria-current={activeSection === "about" ? "location" : undefined}
            class="aria-[current=location]:text-foreground"
          >
            {m.committees_about()}
          </a>
          <a
            href="/committees/{committee.shortName}#members"
            aria-current={activeSection === "members" ? "location" : undefined}
            class="aria-[current=location]:text-foreground"
          >
            {m.committees_members()}
          </a>
          <a
            href="/committees/{committee.shortName}#news"
            aria-current={activeSection === "news" ? "location" : undefined}
            class="aria-[current=location]:text-foreground"
          >
            {m.committees_news()}
          </a>
          <!-- eslint-disable-next-line svelte/no-at-html-tags -- Sanitized right here -->
          {@html DOMPurify.sanitize(
            breakMarked.parseInline(data.links?.markdown ?? "", {
              async: false,
            }),
          )}
        </div>
        {#if canEdit}
          <LinksDialog {data} />
        {/if}
      </div>
    </aside>
    <main class="w-full min-w-0 flex-1 border-x-[1px] p-8">
      {@render children?.()}
    </main>
  </div>
</div>
