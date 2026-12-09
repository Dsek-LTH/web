<script lang="ts">
  import MarkdownBody from "$lib/components/MarkdownBody.svelte";
  import MemberAvatar from "$lib/components/member/MemberAvatar.svelte";
  import { cn } from "$lib/utils";
  import { getFullName } from "$lib/utils/client/member";
  import { getPositionLink } from "$lib/utils/positions";
  import dayjs from "dayjs";
  import type { components } from "$lib/api/schema";
  import * as Accordion from "$lib/components/ui/accordion/";
  import * as m from "$paraglide/messages";

  // Used only by the committee members page, so it takes the API's types.
  let {
    position,
    mandates,
    class: klass,
    index,
  }: {
    position: components["schemas"]["Position"];
    // member is always populated for position-context mandates at runtime
    // (see internal/committees.Service.mandatesForPosition) even though
    // the generated schema type marks it optional.
    mandates: Array<components["schemas"]["Mandate"]>;
    class: string;
    index?: number;
  } = $props();
</script>

<div
  class={cn(
    "rounded-md border-[1px] p-4",
    klass,
    "animate-in fade-in fill-mode-backwards slide-in-from-bottom-[2rem] duration-300",
  )}
  style="animation-delay:{(index ? index + 1 : 0) * 50}ms"
>
  <a
    href={getPositionLink(position.id)}
    class="hover:text-muted-foreground flex flex-row items-baseline gap-1 transition-all"
  >
    <h4>{position.name}</h4>
    {#if mandates.length > 1}<span class="font-medium">
        ({mandates.length}&nbsp;st)
      </span>{/if}
  </a>
  <a
    class="text-muted-foreground transition-all hover:opacity-80"
    href="mailto:{position.email}"
  >
    {position.email}
  </a>
  {#if position.description}
    <p class="mt-1">{position.description}</p>
  {/if}
  {#if position.longDescription}
    <Accordion.Root type="single">
      <Accordion.Item>
        <Accordion.Trigger class="pt-1">
          {m.positions_showExtended()}
        </Accordion.Trigger>
        <Accordion.Content>
          <MarkdownBody class="pt-0" body={position.longDescription} />
        </Accordion.Content>
      </Accordion.Item>
    </Accordion.Root>
  {/if}
  <div class="mt-2 flex flex-col gap-1">
    {#each mandates as mandate (mandate.id)}
      <a
        href="/members/{mandate.member!.studentId}"
        class="flex flex-row items-center gap-2 p-1 transition-opacity hover:opacity-80 focus:opacity-80"
      >
        <MemberAvatar member={mandate.member!} lazy class="relative" />

        <div class="flex flex-col gap-0">
          <h6 class="mb-0 line-clamp-3 leading-4.5 break-words">
            {getFullName(mandate.member!)}
          </h6>

          <div>
            <span
              class={dayjs(mandate.startDate).year() == new Date().getFullYear()
                ? ""
                : "italic"}
            >
              {dayjs(mandate.startDate).format("YYYY-MM-DD")}
            </span>
            -
            <span
              class={dayjs(mandate.endDate).year() == new Date().getFullYear()
                ? ""
                : "italic"}
            >
              {dayjs(mandate.endDate).format("YYYY-MM-DD")}
            </span>
          </div>
        </div>
      </a>
    {/each}
  </div>
</div>
