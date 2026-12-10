<script lang="ts">
  import { beforeNavigate, goto } from "$app/navigation";
  import { resolve } from "$app/paths";
  import { api } from "$lib/api/client";
  import type { components } from "$lib/api/schema";
  import AddSection from "$lib/components/info/AddSection.svelte";
  import EditBar from "$lib/components/info/EditBar.svelte";
  import InfoSection from "$lib/components/info/InfoSection.svelte";
  import PageSettingsDialog from "$lib/components/info/PageSettingsDialog.svelte";
  import SectionControls from "$lib/components/info/SectionControls.svelte";
  import SetPageTitle from "$lib/components/nav/SetPageTitle.svelte";
  import {
    groupSections,
    missingEnglish,
    type InfoLang,
    type InfoSection as Section,
    type PageSettings,
  } from "$lib/info/sections";
  import { setInfoPageSlug } from "$lib/info/context";
  import { toast } from "$lib/stores/toast";
  import * as m from "$paraglide/messages";
  import { getLocale } from "$paraglide/runtime";

  let { page }: { page: components["schemas"]["InfoSectionPage"] } = $props();

  // Go says what the caller may do with this page.
  // svelte-ignore state_referenced_locally
  const { canEdit, canDelete } = page;

  // Only the fields a save sends: the editor works on both languages, so
  // the resolved display fields Go also returns are left out.
  const toEditorSection = (
    section: components["schemas"]["InfoSection"],
  ): Section => ({
    id: section.id,
    style: section.style,
    headingSv: section.headingSv,
    headingEn: section.headingEn,
    bodySv: section.bodySv,
    bodyEn: section.bodyEn,
    image: section.image,
    imageAltSv: section.imageAltSv,
    imageAltEn: section.imageAltEn,
  });
  // svelte-ignore state_referenced_locally
  const initialSections = page.sections.map(toEditorSection);

  setInfoPageSlug(() => page.slug);

  // svelte-ignore state_referenced_locally
  const initialSettings: PageSettings = {
    titleSv: page.titleSv,
    titleEn: page.titleEn ?? "",
    aliases: page.aliases.join(" "),
  };
  // svelte-ignore state_referenced_locally
  let version = page.version;

  let sections = $state(structuredClone(initialSections));
  let settings = $state(structuredClone(initialSettings));
  let saved = $state.raw({
    sections: structuredClone(initialSections),
    settings: initialSettings,
  });

  let editing = $state(false);
  let saving = $state(false);
  let settingsOpen = $state(false);
  // The language being edited, which can differ from the language of the site.
  let editLang = $state<InfoLang>(getLocale());
  const lang = $derived<InfoLang>(editing ? editLang : getLocale());

  const addSection = (after: number) =>
    sections.splice(after + 1, 0, { id: crypto.randomUUID(), style: "text" });

  const moveSection = (i: number, delta: -1 | 1) => {
    const a = sections[i];
    const b = sections[i + delta];
    if (!a || !b) return;
    sections[i] = b;
    sections[i + delta] = a;
  };

  const deleteSection = (i: number) => sections.splice(i, 1);

  // Empty text is the same as no text, so it doesn't count as a change.
  const normalize = (list: Section[]) =>
    list.map((s) => ({
      ...s,
      headingSv: s.headingSv || undefined,
      headingEn: s.headingEn || undefined,
      bodySv: s.bodySv || undefined,
      bodyEn: s.bodyEn || undefined,
      imageAltSv: s.imageAltSv || undefined,
      imageAltEn: s.imageAltEn || undefined,
    }));

  const snapshot = () => ({
    sections: normalize($state.snapshot(sections)),
    settings: $state.snapshot(settings),
  });

  const dirty = $derived(
    JSON.stringify(snapshot()) !==
      JSON.stringify({
        sections: normalize(saved.sections),
        settings: saved.settings,
      }),
  );

  const blocks = $derived.by(() => {
    let groups = 0;
    return groupSections(sections).map((block) =>
      block.kind === "group" ? { ...block, index: groups++ } : block,
    );
  });

  const title = $derived(
    getLocale() === "en" && settings.titleEn
      ? settings.titleEn
      : settings.titleSv,
  );

  const parseAliases = (aliases: string) =>
    aliases.split(/[\s,]+/).filter(Boolean);

  const save = async () => {
    saving = true;
    try {
      const res = await api.PUT("/pages/{slug}", {
        params: { path: { slug: page.slug } },
        body: {
          version,
          titleSv: settings.titleSv,
          titleEn: settings.titleEn || undefined,
          aliases: parseAliases(settings.aliases),
          sections: $state.snapshot(sections).map(toEditorSection),
        },
      });
      if (res.error) {
        // 409 is a save from an older version, or an alias another page
        // has; Go's detail says which.
        const aliasTaken = res.error.detail?.includes("alias");
        toast(
          res.response.status === 409
            ? aliasTaken
              ? m.info_edit_alias_taken()
              : m.info_edit_conflict()
            : `${m.info_edit_save_failed()}${res.error.detail ? `: ${res.error.detail}` : ""}`,
          "error",
        );
        return;
      }
      version = res.data.version;
      settings.aliases = res.data.aliases.join(" ");
      saved = {
        sections: $state.snapshot(sections),
        settings: $state.snapshot(settings),
      };
      editing = false;
      toast(m.info_edit_saved(), "success");
    } catch {
      toast(m.info_edit_save_failed(), "error");
    } finally {
      saving = false;
    }
  };

  const deletePage = async () => {
    const res = await api.DELETE("/pages/{slug}", {
      params: { path: { slug: page.slug } },
    });
    if (res.error) {
      toast(res.error.detail ?? m.info_edit_save_failed(), "error");
      return;
    }
    editing = false;
    toast(m.info_edit_deleted(), "success");
    await goto(resolve("/"));
  };

  beforeNavigate(({ cancel, willUnload }) => {
    if (!editing || !dirty) return;
    if (willUnload) {
      cancel();
      return;
    }
    if (!confirm(m.info_edit_leave_confirm())) cancel();
  });
</script>

<SetPageTitle {title} />

{#if canEdit}
  <EditBar
    bind:editing
    bind:lang={editLang}
    {dirty}
    {saving}
    onsave={save}
    ondiscard={() => {
      sections = structuredClone(saved.sections);
      settings = structuredClone(saved.settings);
      editing = false;
    }}
    onsettings={() => (settingsOpen = true)}
  />
  <PageSettingsDialog
    bind:open={settingsOpen}
    bind:settings
    slug={page.slug}
    {canDelete}
    ondelete={deletePage}
  />
{/if}

{#snippet row(index: number)}
  {@const style = sections[index]!.style}
  <div class="group relative">
    <InfoSection bind:section={sections[index]!} {lang} {editing} />
    {#if editing}
      {#if missingEnglish(sections[index]!)}
        <span
          class="bg-background text-muted-foreground absolute top-2 left-2 z-10 rounded-md border px-2 py-1 text-xs"
        >
          {m.info_edit_missing_translation()}
        </span>
      {/if}
      <SectionControls
        bind:section={sections[index]!}
        locked={style === "hero" || style === "footer"}
        first={index === 0 || sections[index - 1]?.style === "hero"}
        last={sections[index + 1] === undefined ||
          sections[index + 1]?.style === "footer"}
        onmove={(delta) => moveSection(index, delta)}
        ondelete={() => deleteSection(index)}
        class="mt-2 mr-4 ml-auto w-fit md:pointer-events-none md:absolute md:top-2 md:right-2 md:z-10 md:m-0 md:opacity-0 md:transition-opacity md:group-hover:pointer-events-auto md:group-hover:opacity-100 md:focus-within:pointer-events-auto md:focus-within:opacity-100 md:has-data-[state=open]:pointer-events-auto md:has-data-[state=open]:opacity-100"
      />
    {/if}
  </div>
  {#if editing && style !== "footer"}
    <AddSection onclick={() => addSection(index)} />
  {/if}
{/snippet}

{#if editing && sections.length === 0}
  <AddSection onclick={() => addSection(-1)} />
{/if}

{#each blocks as block, i (block.kind === "standalone" ? block.section.id : (block.sections[0]?.section.id ?? i))}
  {#if block.kind === "standalone"}
    {@render row(block.index)}
  {:else}
    <div
      class="border-b last:border-b-0"
      class:bg-muted-background={block.index % 2 === 1}
    >
      {#each block.sections as { section, index } (section.id)}
        {@render row(index)}
      {/each}
    </div>
  {/if}
{/each}
