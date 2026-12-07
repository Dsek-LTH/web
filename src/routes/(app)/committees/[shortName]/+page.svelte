<script lang="ts">
  import MarkdownBody from "$lib/components/MarkdownBody.svelte";
  import { Separator } from "$lib/components/ui/separator";
  import BodyContent from "../BodyContent.svelte";
  import type { PageData } from "./$types";
  import CommitteeNewsPage from "../CommitteeNewsPage.svelte";
  import MemberPage from "../MemberPage.svelte";

  let { data }: { data: PageData } = $props();
</script>

<BodyContent {data} />

<MarkdownBody
  class="text-foreground flex max-w-full flex-col gap-2 text-sm"
  body={data.markdown?.markdown ?? ""}
/>

<Separator id="members" class="my-8 scroll-mt-24" />

<MemberPage {data} />

<Separator id="news" class="my-8 scroll-mt-24" />

<CommitteeNewsPage {data} />
