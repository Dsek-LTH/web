<script lang="ts">
  import { Input } from "$lib/components/ui/input/index.js";
  import { FIELD_BG } from "$lib/actic/fieldStyles";
  import { Label } from "$lib/components/ui/label/index.js";
  import { Button } from "$lib/components/ui/button/index.js";
  import MemberNameInput from "./MemberNameInput.svelte";
  import PositionInput from "./PositionInput.svelte";
  import { attachAction } from "./attachAction";
  import type { AuthorInput } from "$lib/actic/documents/dsek";
  import {
    addSignature,
    getSignaturePreview,
    isAllowedSignature,
    removeSignature,
  } from "$lib/actic/documents/signatures";
  import * as m from "$paraglide/messages";
  import GripHorizontal from "@lucide/svelte/icons/grip-horizontal";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import X from "@lucide/svelte/icons/x";
  import ImageUp from "@lucide/svelte/icons/image-up";

  let {
    author,
    index,
    handle,
    onremove,
    removeDisabled = false,
    required = true,
  }: {
    // Mutated in place by the inputs below (it is a `$state` object owned by the
    // parent), so no `$bindable` is needed.
    author: AuthorInput;
    index: number;
    /** dnd-kit attachment for the drag handle. */
    handle: (node: HTMLElement) => () => void;
    onremove: () => void;
    /** The last author cannot be removed. */
    removeDisabled?: boolean;
    /** Whether the author name is required; optional authors get no required styling. */
    required?: boolean;
  } = $props();

  let fileInput: HTMLInputElement | undefined = $state();
  let dropActive = $state(false);
  let signatureError = $state("");
  let nameTouched = $state(false);
  // Same treatment as the other required fields: red border, no extra text.
  // Optional authors (plain documents) are never marked invalid.
  let nameInvalid = $derived(required && nameTouched && !author.name.trim());

  async function handleFile(file: File | undefined) {
    signatureError = "";
    if (!file) return;
    if (!isAllowedSignature(file)) {
      signatureError = m.actic_author_signature_error();
      return;
    }
    if (author.signature) removeSignature(author.signature.path);
    author.signature = { path: await addSignature(file) };
  }

  function onDrop(event: DragEvent) {
    event.preventDefault();
    dropActive = false;
    void handleFile(event.dataTransfer?.files?.[0]);
  }

  function removeSig() {
    if (author.signature) removeSignature(author.signature.path);
    author.signature = undefined;
  }
</script>

<div
  class="border-border bg-background relative flex flex-col gap-2 rounded-md border p-2"
>
  <!-- The whole top strip is grabbable; the dots sit in the middle. The
       remove button is a sibling, not a child, so the drag handle never
       swallows its press. -->
  <div
    class="flex items-center justify-center py-1"
    use:attachAction={handle}
    role="button"
    tabindex="0"
    aria-label={m.actic_author_drag()}
    title={m.actic_author_drag()}
  >
    <span
      class="text-muted-foreground flex cursor-grab items-center gap-1 text-xs"
    >
      <GripHorizontal class="h-4 w-4" />
      {index + 1}
    </span>
  </div>
  <Button
    variant="ghost"
    size="icon-sm"
    class="absolute top-1 right-1"
    disabled={removeDisabled}
    aria-label={m.actic_author_remove()}
    onclick={onremove}
  >
    <Trash2 class="h-4 w-4" />
  </Button>

  <div class="flex flex-col gap-1">
    <Label for={`author-message-${index}`} class="text-xs">
      {m.actic_author_message()}
    </Label>
    <Input
      id={`author-message-${index}`}
      class={FIELD_BG}
      bind:value={author.message}
      placeholder={m.actic_author_message_placeholder()}
    />
  </div>

  <div class="flex flex-col gap-1">
    <Label class="text-xs">{m.actic_author_signature()}</Label>
    {#if author.signature}
      <div class="relative flex min-h-16 w-fit items-center">
        <img
          src={getSignaturePreview(author.signature.path)}
          alt=""
          class="border-border max-h-14 rounded border bg-white p-1"
        />
        <button
          type="button"
          class="bg-background border-border absolute -top-2 -right-2 flex h-5 w-5 items-center justify-center rounded-full border shadow-sm"
          aria-label={m.actic_author_signature_remove()}
          onclick={removeSig}
        >
          <X class="h-3 w-3" />
        </button>
      </div>
    {:else}
      <button
        type="button"
        class="text-muted-foreground flex min-h-16 flex-col items-center justify-center gap-1 rounded-md border border-dashed px-2 py-3 text-xs"
        class:border-primary={dropActive}
        onclick={() => fileInput?.click()}
        ondragover={(e) => {
          e.preventDefault();
          dropActive = true;
        }}
        ondragleave={() => (dropActive = false)}
        ondrop={onDrop}
      >
        <ImageUp class="h-4 w-4" />
        {m.actic_author_signature_add()}
      </button>
      <input
        bind:this={fileInput}
        type="file"
        accept="image/png,image/jpeg,image/svg+xml"
        class="hidden"
        onchange={(e) => {
          const input = e.currentTarget;
          void handleFile(input.files?.[0]);
          input.value = "";
        }}
      />
    {/if}
    {#if signatureError}
      <p class="text-destructive text-xs">{signatureError}</p>
    {/if}
  </div>

  <div class="flex flex-col gap-1">
    <Label for={`author-name-${index}`} class="text-xs">
      {m.actic_author_name()}
      {#if required}<span class="text-destructive">*</span>{/if}
    </Label>
    <MemberNameInput
      id={`author-name-${index}`}
      bind:value={author.name}
      placeholder={m.actic_author_name_placeholder()}
      invalid={nameInvalid}
      onblur={() => (nameTouched = true)}
    />
  </div>

  <div class="flex flex-col gap-1">
    <Label for={`author-position-${index}`} class="text-xs">
      {m.actic_field_position()}
    </Label>
    <PositionInput
      id={`author-position-${index}`}
      bind:position={author.position}
      placeholder={m.actic_author_position_placeholder()}
    />
  </div>
</div>
