<script lang="ts">
  import * as m from "$paraglide/messages";
  import MarkdownBody from "$lib/components/MarkdownBody.svelte";
  import Editor from "$lib/components/Editor.svelte";
  import * as Tabs from "$lib/components/ui/tabs";
  import { Button } from "$lib/components/ui/button";

  let {
    value = $bindable(),
    editing = false,
    class: klass,
  }: {
    value?: string;
    editing?: boolean;
    class?: string;
  } = $props();

  let open = $state(false);
  let mode = $state<"write" | "preview">("write");

  let hasContent = $derived(!!value?.trim());

  $effect(() => {
    if (!editing) {
      open = false;
      mode = "write";
    }
  });
</script>

{#if editing}
  {#if open}
    <div class="flex w-[75ch] max-w-full flex-col gap-2">
      <div class:hidden={mode === "preview"}>
        <Editor bind:value={() => value ?? "", (v) => (value = v)} />
      </div>
      {#if mode === "preview"}
        <div
          class="outline-rosa-background/50 block w-full rounded text-left outline outline-dashed"
        >
          {#if value && hasContent}
            <MarkdownBody body={value} preview />
          {:else}
            <span class="text-muted-foreground block italic">
              {m.info_edit_add_text()}
            </span>
          {/if}
        </div>
      {/if}

      <div class="flex items-center justify-between">
        <Tabs.Root bind:value={mode}>
          <Tabs.List class="w-auto">
            <Tabs.Trigger value="write" class="px-3 py-1.5">
              {m.info_edit_write()}
            </Tabs.Trigger>
            <Tabs.Trigger value="preview" class="px-3 py-1.5">
              {m.info_edit_preview()}
            </Tabs.Trigger>
          </Tabs.List>
        </Tabs.Root>
        <Button
          onclick={() => {
            open = false;
            mode = "write";
          }}
        >
          {m.info_edit_done()}
        </Button>
      </div>
    </div>
  {:else}
    <button
      type="button"
      class="outline-rosa-background/50 hover:bg-rosa-background/10 block w-full cursor-pointer rounded text-left outline outline-dashed"
      onclick={() => (open = true)}
    >
      {#if value && hasContent}
        <MarkdownBody body={value} class={klass} />
      {:else}
        <span class="text-muted-foreground block py-2 italic">
          {m.info_edit_add_text()}
        </span>
      {/if}
    </button>
  {/if}
{:else}
  {#if value && hasContent}<MarkdownBody body={value} class={klass} />{/if}
{/if}
