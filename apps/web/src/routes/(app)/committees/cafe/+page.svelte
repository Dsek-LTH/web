<script lang="ts">
  import BodyContent from "../BodyContent.svelte";
  import MarkdownBody from "$lib/components/MarkdownBody.svelte";
  import CafeTimes from "./CafeTimes.svelte";
  import type { LayoutData, PageData } from "./$types";
  import { Separator } from "$lib/components/ui/separator";
  import MemberPage from "../MemberPage.svelte";
  import CommitteeNewsPage from "../CommitteeNewsPage.svelte";

  let { data }: { data: PageData & LayoutData } = $props();

  let openingHours = $derived(data.openingHours);
</script>

<BodyContent {data} />

<div class="mb-4 flex flex-col-reverse gap-4 lg:flex-row lg:gap-0">
  <MarkdownBody
    class="text-foreground flex max-w-full flex-col gap-2 text-sm"
    body={data.markdown?.markdown ?? ""}
  />
  <CafeTimes {openingHours} />
</div>

<Separator id="members" class="my-8 scroll-mt-24" />

<MemberPage {data} />

<Separator id="news" class="my-8 scroll-mt-24" />

<CommitteeNewsPage {data} />
