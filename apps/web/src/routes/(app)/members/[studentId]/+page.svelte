<script lang="ts">
  import * as Tabs from "$lib/components/ui/tabs/index";
  import { Button, buttonVariants } from "$lib/components/ui/button";
  import * as Dialog from "$lib/components/ui/dialog";

  import CommitteeIcon from "$lib/components/images/CommitteeIcon.svelte";
  import ArticleCard from "$lib/components/ArticleCard.svelte";
  import MemberAvatar from "$lib/components/member/MemberAvatar.svelte";
  import PositionCard from "$lib/components/PositionCard.svelte";
  import ProgrammeBadge from "$lib/components/member/ProgrammeBadge.svelte";
  import SetPageTitle from "$lib/components/nav/SetPageTitle.svelte";
  import ParticleRain from "$lib/components/ParticleRain.svelte";

  import PhadderGroupModal from "./PhadderGroupModal.svelte";
  import MemberBio from "./MemberBio.svelte";
  import MemberForm from "./MemberForm.svelte";
  import BirthdayWishButton from "./BirthdayWishButton.svelte";

  import Pen from "@lucide/svelte/icons/pen";
  import DoorOpen from "@lucide/svelte/icons/door-open";
  import DoorClosed from "@lucide/svelte/icons/door-closed";
  import Copy from "@lucide/svelte/icons/copy";
  import Cake from "@lucide/svelte/icons/cake";

  import { cn } from "$lib/utils";
  import { BIRTHDAY_COLORS } from "$lib/utils/birthdays";
  import { getFullName } from "$lib/utils/client/member";
  import SEO from "$lib/seo/SEO.svelte";
  import apiNames from "$lib/utils/apiNames";
  import { page } from "$app/state";
  import * as m from "$paraglide/messages";
  import CommitteePlaceholder from "$lib/components/images/CommitteePlaceholder.svelte";

  let { data } = $props();

  const member = $derived(data.viewedMember);

  const mandatesByYear = $derived.by(() => {
    const res = Object.groupBy(member.mandates, ({ startDate, endDate }) => {
      // If the mandate spans only one year, show that year, e.g. "2020"
      if (startDate.getFullYear() === endDate.getFullYear()) {
        return startDate.getFullYear().toString();
      }
      // Otherwise, show both years, e.g. "2020-2021"
      return `${startDate.getFullYear()}-${endDate.getFullYear()}`;
    });

    if (member.nollaIn) {
      res[member.nollaIn.year] ??= [];
    }

    return res;
  });

  const medals = $derived(data.medals);
  const getMedalLink = (semester: string) =>
    `/medals?semester=${encodeURIComponent(semester)}`;

  let doorAccess = $derived(data.doorAccess);

  let canEdit = $derived(
    page.data.user?.studentId === member.studentId ||
      !!page.data.user?.policies.includes(apiNames.MEMBER.UPDATE),
  );

  // Go checks the rest (only on their birthday); this just hides the button
  // from those who can't send one.
  const canSendBirthdayWish = $derived(
    data.birthdayToday &&
      !!page.data.user?.memberId &&
      page.data.user.memberId !== member.id &&
      !!page.data.user.policies.includes(apiNames.MEMBER.PING),
  );

  const logoUrl = { D: "datateknik", C: "infocom", "VR/AR": "vr_ar" } as const;
</script>

<SetPageTitle title={getFullName(member)} />
<SEO
  data={{
    type: "profile",
    member: {
      firstName: member.firstName ?? null,
      lastName: member.lastName ?? null,
      studentId: member.studentId ?? null,
      picturePath: member.picturePath ?? null,
      bio: member.bio ?? null,
    },
  }}
/>

{#if data.birthdayToday && !data.isBirthday}
  <ParticleRain colors={BIRTHDAY_COLORS} count={30} />
{/if}

{#snippet birthdayInfo()}
  {#if data.birthday}
    <div class="mt-1 flex flex-wrap items-center gap-2">
      <span class="text-muted-foreground flex items-center gap-1 text-sm">
        <Cake class="size-4" />
        {m.members_birthday()}: {data.birthday}
      </span>
      {#if data.birthdayToday}
        <span
          class="bg-rosa-100 text-rosa-700 dark:bg-rosa-950 dark:text-rosa-200 animate-pulse rounded-full px-2 py-0.5 text-xs font-medium"
        >
          {m.members_birthdayToday()}
        </span>
        {#if canSendBirthdayWish && member.studentId}
          <BirthdayWishButton studentId={member.studentId} />
        {/if}
      {/if}
    </div>
  {/if}
{/snippet}

<PhadderGroupModal
  isEditing={true}
  data={data.phadderGroupForm}
  phadderGroups={data.phadderGroups}
  currentSeasonId={data.currentSeasonId}
  viewedMember={member}
  showModal={data.showPhadderGroupModal}
/>

{@render mobile("md:hidden")}

<div class="layout-container hidden min-h-0 flex-1 flex-row py-0 md:flex">
  {@render desktop()}
</div>

{#snippet mobile(klass: string)}
  <div class={klass}>
    <CommitteePlaceholder
      committee={undefined}
      class="h-44"
      imageOverride="https://raw.githubusercontent.com/Dsek-LTH/grafik/refs/heads/main/guild/{logoUrl[
        member.classProgramme as keyof typeof logoUrl
      ]}/color.svg"
    />
    <section
      class="layout-container bg-muted-background relative flex flex-col border-l-[1px] py-0 pb-4"
    >
      {#if canEdit}
        <a href={member.studentId + "/edit"}>
          <Button variant="outline" class="absolute top-2 right-2" size="sm">
            <Pen />
            {m.member_edit_profile()}
          </Button>
        </a>{/if}
      <div class="field-sizing-content h-24">
        <MemberAvatar
          {member}
          class="border-background relative top-[-50%] size-24 border-4 *:text-xl"
        />
      </div>
      <span class="-mt-12 flex flex-row items-center gap-0 text-xs">
        <code class="text-xs">{member.email}</code><Button
          onclick={() => navigator.clipboard.writeText(member.email ?? "")}
          variant="ghost"
          size="icon-sm"
          class="ml-1.5 size-4"
        >
          <Copy />
        </Button>
      </span>
      <div class="flex flex-row items-center gap-2">
        <h3>{member.firstName} {member.lastName}</h3>
        <a
          href={member.classYear && member.classProgramme
            ? `/members?year=${member.classYear}&programme=${member.classProgramme}`
            : "/members"}
        >
          <ProgrammeBadge {member} />
        </a>
      </div>
      {@render birthdayInfo()}
      {#if member.nickname}<p class="text-rosa-500 mt-0">
          "{member.nickname}"
        </p>{/if}
      {#if member.bio}
        <h6 class="mt-1">Bio</h6>
        <MemberBio bio={member.bio ?? null} />
      {/if}
    </section>
    <section class="layout-container flex flex-col gap-8 py-4">
      <div class="flex flex-col items-baseline">
        {#if Object.keys(mandatesByYear).length > 0}
          <h3 class="self-center">{m.positions()}</h3>
          {#each Object.entries(mandatesByYear)
            .toSorted()
            .toReversed() as [year, mandates] (year)}
            <div
              class="animate-in slide-in-from-bottom-[0.5rem] pl-6 duration-400"
              style="animation-delay: {(new Date().getFullYear() -
                parseInt(year)) *
                50}ms"
            >
              <h5 class="my-2">{year}</h5>
              <!-- This if-statement is just to make TypeScript happy. -->
              {#if mandates}
                <div class="flex flex-col gap-2">
                  {#each mandates as mandate (mandate.id)}
                    <PositionCard
                      compact
                      mandate={{
                        id: mandate.id,
                        phadderIn: mandate.phadderIn,
                        position: mandate.position!,
                        startDate: mandate.startDate,
                      }}
                    />
                  {/each}
                </div>
              {/if}

              {#if member.nollaIn?.year.toString() === year}
                <div class="inline-flex flex-row items-center gap-2 rounded-md">
                  <a href="/committees/nollu/groups?year={member.nollaIn.year}">
                    {#if member.nollaIn.imageUrl}
                      <figure class="size-7 overflow-hidden rounded-sm">
                        <img src={member.nollaIn.imageUrl} alt="Group logo" />
                      </figure>
                    {:else}
                      <CommitteeIcon
                        class="size-7"
                        committee={{
                          nameSv: "nollu",
                          darkImageUrl:
                            "https://raw.githubusercontent.com/Dsek-LTH/grafik/refs/heads/main/committee_logos/nollu/SVG/symbol/dark.svg",
                          lightImageUrl:
                            "https://raw.githubusercontent.com/Dsek-LTH/grafik/refs/heads/main/committee_logos/nollu/SVG/symbol/light.svg",
                          monoImageUrl:
                            "https://raw.githubusercontent.com/Dsek-LTH/grafik/refs/heads/main/committee_logos/nollu/SVG/symbol/bw.svg",
                        }}
                      />
                    {/if}
                  </a>
                  <div class="flex flex-col justify-center">
                    <h5>
                      Nolla i {member.nollaIn.name}
                    </h5>
                  </div>
                </div>
              {/if}
            </div>
          {/each}
        {/if}
      </div>
      {#if medals.length > 0}
        <div class="flex flex-col items-center">
          <h3 class="my-4 self-center">{m.medals()}</h3>
          {#each medals as medal (medal.medal)}
            <div class="inline-flex flex-col items-center gap-2">
              <CommitteeIcon class="size-32" committee={undefined} />
              <div class="flex flex-col items-center justify-center">
                <a href={getMedalLink(medal.after)}>
                  <h6 class="hover:text-muted-foreground transition-all">
                    {medal.medal}
                  </h6>
                </a>
                <p class="text-muted-foreground mt-0">
                  {m.medals_since() + " " + medal.after}
                </p>
              </div>
            </div>
          {/each}
        </div>
      {/if}
      {#if doorAccess && doorAccess.length > 0}
        <div class="flex flex-col items-baseline pl-6">
          <h3 class="my-4 self-center">{m.doors()}</h3>
          <!-- eslint-disable-next-line svelte/require-each-key -->
          {#each doorAccess as door}
            <details class="group">
              <summary class="flex cursor-pointer flex-row items-center gap-1">
                <DoorClosed class="text-rosa-400 group-open:hidden" />
                <DoorOpen class="text-rosa-400 hidden group-open:inline" />
                <span class="hover:text-muted-foreground transition-all">
                  {door?.verboseName ?? ""}
                </span>
              </summary>
              {#each door.roles as role (role)}
                <span class="text-muted-foreground">{role}</span>
              {/each}
            </details>
          {/each}
        </div>
      {/if}
    </section>
  </div>
{/snippet}

{#snippet desktop()}
  <aside
    class="bg-muted-background border-border flex w-5/12 flex-col gap-4 border-x-[1px] pt-8 pr-6 pb-4 pl-6 lg:w-3/12"
  >
    <div class="flex flex-col items-center gap-4">
      <MemberAvatar class="relative size-44! *:text-4xl" {member} />
      <span class="flex flex-row items-center gap-0">
        <code class="text-xs">{member.email}</code>{#if member.email}<Button
            onclick={() => navigator.clipboard.writeText(member.email ?? "")}
            variant="ghost"
            size="icon-sm"
          >
            <Copy />
          </Button>{/if}
      </span>
    </div>
    {#if member.bio}
      <div class="flex flex-col">
        <h6>Bio</h6>
        <MemberBio bio={member.bio ?? null} />
      </div>
    {/if}
    {#if medals.length > 0}
      <div class="inline-flex flex-col items-start gap-1">
        <h6>{m.medals()}</h6>

        <section class="inline-flex w-full flex-col gap-2">
          {#each medals as medal (medal.medal)}
            <div
              class="inline-flex min-w-10/12 flex-row items-center gap-4 rounded-md border-[1px] p-3 pr-4"
            >
              <CommitteeIcon class="size-8" committee={undefined} />
              <div class="flex flex-col justify-center">
                <a href={getMedalLink(medal.after)}>
                  <h6 class="hover:text-muted-foreground transition-all">
                    {medal.medal}
                  </h6>
                </a>
                <p class="text-muted-foreground mt-0">
                  {m.medals_since() + " " + medal.after}
                </p>
              </div>
            </div>
          {/each}
        </section>
      </div>
    {/if}
    {#if doorAccess && doorAccess.length > 0}
      <div class="flex flex-col">
        <h6 class="mb-1">{m.doors()}</h6>
        <!-- eslint-disable-next-line svelte/require-each-key -->
        {#each doorAccess as door}
          <details class="group">
            <summary class="flex cursor-pointer flex-row items-center gap-1">
              <DoorClosed class="text-rosa-400 size-5 group-open:hidden" />
              <DoorOpen class="text-rosa-400 hidden size-5 group-open:inline" />
              <span class="hover:text-muted-foreground block transition-all">
                {door.verboseName ?? ""}
              </span>
            </summary>
            {#each door.roles as role (role)}
              <div class="text-muted-foreground">{role}</div>
            {/each}
          </details>
        {/each}
      </div>
    {/if}
  </aside>

  <main class="bg-background border-r-[1px] pb-4 md:w-9/12">
    <!-- <h4>Riddare</h4> -->
    <div class="border-b-[1px] pr-4 pl-8">
      <div class="flex flex-row items-end gap-1 pt-7">
        <h1>{member.firstName} {member.lastName}</h1>
        <a
          href={member.classYear && member.classProgramme
            ? `/members?year=${member.classYear}&programme=${member.classProgramme}`
            : "/members"}
        >
          <ProgrammeBadge {member} class="mb-2 ml-1" size="lg" />
        </a>
        {#if canEdit}
          <Dialog.Root>
            <div class="ml-auto self-center">
              <Dialog.Trigger
                class={cn(
                  buttonVariants({ variant: "outline", size: "sm" }),
                  "ml-auto self-center",
                )}
              >
                <Pen />
                {m.member_edit_profile()}
              </Dialog.Trigger>
              <Dialog.Content
                class="z-51 max-h-[90vh] overflow-y-auto sm:max-w-[425px]"
              >
                <Dialog.Header>
                  <Dialog.Title>{m.member_edit_profile()}</Dialog.Title>
                </Dialog.Header>
                <MemberForm {data} dialog />
              </Dialog.Content>
            </div>
          </Dialog.Root>
        {/if}
      </div>
      {@render birthdayInfo()}
      <h4 class="mb-8">
        {member.nickname ? "“" + member.nickname + "”" : ""}
      </h4>
    </div>

    <Tabs.Root value="positions" class="mt-4 pr-4 pl-8">
      <Tabs.List>
        <Tabs.Trigger value="positions">{m.positions()}</Tabs.Trigger>
        <Tabs.Trigger value="articles">{m.news()}</Tabs.Trigger>
      </Tabs.List>
      <Tabs.Content value="positions">
        {#if Object.keys(mandatesByYear).length > 0}
          {#each Object.entries(mandatesByYear)
            .toSorted()
            .toReversed() as [year, mandates] (year)}
            <div
              class="animate-in slide-in-from-bottom-[0.5rem] duration-400"
              style="animation-delay: {(new Date().getFullYear() -
                parseInt(year)) *
                50}ms"
            >
              <h6 class="my-2">{year}</h6>
              <!-- This if-statement is just to make TypeScript happy. -->
              <div class="inline-grid grid-cols-1 gap-4 lg:grid-cols-2">
                {#if mandates}
                  {#each mandates as mandate (mandate.id)}
                    <PositionCard
                      mandate={{
                        id: mandate.id,
                        phadderIn: mandate.phadderIn,
                        position: mandate.position!,
                        startDate: mandate.startDate,
                      }}
                    />
                  {/each}
                {/if}
                {#if member.nollaIn?.year.toString() === year}
                  <div
                    class="inline-flex w-84 flex-row items-center gap-4 rounded-md border-[1px] p-3"
                  >
                    <a
                      href="/committees/nollu/groups?year={member.nollaIn.year}"
                    >
                      {#if member.nollaIn.imageUrl}
                        <figure class="size-7 overflow-hidden rounded-sm">
                          <img src={member.nollaIn.imageUrl} alt="Group logo" />
                        </figure>
                      {:else}
                        <CommitteeIcon
                          class="size-8"
                          committee={{
                            nameSv: "nollu",
                            darkImageUrl:
                              "https://raw.githubusercontent.com/Dsek-LTH/grafik/refs/heads/main/committee_logos/nollu/SVG/symbol/dark.svg",
                            lightImageUrl:
                              "https://raw.githubusercontent.com/Dsek-LTH/grafik/refs/heads/main/committee_logos/nollu/SVG/symbol/light.svg",
                            monoImageUrl:
                              "https://raw.githubusercontent.com/Dsek-LTH/grafik/refs/heads/main/committee_logos/nollu/SVG/symbol/bw.svg",
                          }}
                        />
                      {/if}
                    </a>
                    <div class="flex flex-col justify-center">
                      <h6>
                        Nolla i {member.nollaIn.name}
                      </h6>
                    </div>
                  </div>
                {/if}
              </div>
            </div>
          {/each}
        {/if}
      </Tabs.Content>
      <Tabs.Content value="articles">
        <div class="flex flex-col gap-2">
          <div class="grid w-full grid-cols-1 gap-4 md:grid-cols-2">
            {#each data.publishedArticles as article, index (article.id)}
              <ArticleCard {article} {index} />
            {/each}
          </div>
        </div>
      </Tabs.Content>
    </Tabs.Root>
  </main>
{/snippet}
