<script lang="ts">
  import type { PageData } from "./$types";
  import { superForm } from "$lib/utils/client/superForms";
  import { Button, buttonVariants } from "$lib/components/ui/button";
  import { Input } from "$lib/components/ui/input";
  import { Label } from "$lib/components/ui/label";
  import TagSelector from "$lib/components/TagSelector.svelte";
  import * as AlertDialog from "$lib/components/ui/alert-dialog";
  import { Spinner } from "$lib/components/ui/spinner";
  import SetPageTitle from "$lib/components/nav/SetPageTitle.svelte";
  import Megaphone from "@lucide/svelte/icons/megaphone";
  import * as m from "$paraglide/messages";
  import { api } from "$lib/api/client";

  let { data }: { data: PageData } = $props();

  const formId = "notify-form";

  // svelte-ignore state_referenced_locally
  const { form, errors, enhance, delayed } = superForm(data.form, {
    id: formId,
    dataType: "json",
  });

  type Tag = (typeof data.allTags)[number];

  // svelte-ignore state_referenced_locally
  let selectedTags = $state<Tag[]>(
    data.allTags.filter((tag) => ($form.tagIds ?? []).includes(tag.id)),
  );

  // svelte-ignore state_referenced_locally
  let counts = $state({
    recipientCount: data.recipientCount,
    pushCount: data.pushCount,
  });
  let countsLoading = $state(false);
  let countRequest = 0;

  $effect(() => {
    $form.tagIds = selectedTags.map((tag) => tag.id);
  });

  $effect(() => {
    const tagIds = selectedTags.map((tag) => tag.id);

    if ($form.audience !== "tags") {
      counts = {
        recipientCount: data.recipientCount,
        pushCount: data.pushCount,
      };
      countsLoading = false;
      return;
    }

    if (tagIds.length === 0) {
      counts = { recipientCount: 0, pushCount: 0 };
      countsLoading = false;
      return;
    }

    const request = ++countRequest;
    countsLoading = true;
    void api
      .GET("/announcements/audience", { params: { query: { tagIds } } })
      .then(({ data: result }) => {
        if (result && request === countRequest) counts = result;
      })
      .catch(() => undefined)
      .finally(() => {
        if (request === countRequest) countsLoading = false;
      });
  });
</script>

<SetPageTitle title={m.news_notify_send()} />

<div class="layout-container mx-auto max-w-2xl py-8">
  <div class="mb-6 flex flex-col gap-2">
    <h1 class="text-3xl font-bold">{m.news_notify_send()}</h1>
    <p class="text-muted-foreground">{m.news_notify_description()}</p>
  </div>

  <form
    id={formId}
    method="POST"
    action="?/send"
    use:enhance
    class="flex flex-col gap-6"
  >
    <div class="flex flex-col gap-2">
      <Label for="title">{m.news_notify_title()}</Label>
      <Input
        id="title"
        name="title"
        maxlength={255}
        required
        bind:value={$form.title}
        aria-invalid={$errors.title ? "true" : undefined}
      />
      {#if $errors.title}
        <p class="text-destructive text-sm">{$errors.title.at(0)}</p>
      {/if}
    </div>

    <div class="flex flex-col gap-2">
      <Label for="message">
        {m.news_notify_message()} ({m.news_notify_optional()})
      </Label>
      <Input
        id="message"
        name="message"
        maxlength={255}
        bind:value={$form.message}
        aria-invalid={$errors.message ? "true" : undefined}
      />
      {#if $errors.message}
        <p class="text-destructive text-sm">{$errors.message.at(0)}</p>
      {/if}
    </div>

    <div class="flex flex-col gap-2">
      <Label for="link">
        {m.news_notify_link()} ({m.news_notify_optional()})
      </Label>
      <Input
        id="link"
        name="link"
        maxlength={255}
        placeholder={m.news_notify_linkPlaceholder()}
        bind:value={$form.link}
        aria-invalid={$errors.link ? "true" : undefined}
      />
      {#if $errors.link}
        <p class="text-destructive text-sm">{$errors.link.at(0)}</p>
      {/if}
    </div>

    <fieldset class="flex flex-col gap-3">
      <legend class="text-sm leading-none font-medium">
        {m.news_notify_recipients()}
      </legend>

      <label class="flex items-center gap-2">
        <input
          type="radio"
          name="audience"
          value="all"
          bind:group={$form.audience}
        />
        {m.news_notify_allMembers({ count: data.recipientCount })}
      </label>

      <label class="flex items-center gap-2">
        <input
          type="radio"
          name="audience"
          value="tags"
          bind:group={$form.audience}
        />
        {m.news_notify_tagSubscribers()}
      </label>

      {#if $form.audience === "tags"}
        <div class="flex flex-col gap-2 pl-6">
          <TagSelector
            allTags={data.allTags}
            bind:selectedTags
            aria-label={m.news_notify_selectTags()}
          />
          {#if selectedTags.length === 0}
            <p class="text-destructive text-sm">
              {m.news_notify_selectTags()}
            </p>
          {/if}
        </div>
      {/if}

      <p class="text-muted-foreground text-sm">
        {#if countsLoading}
          {m.news_notify_counting()}
        {:else if $form.audience === "tags"}
          {m.news_notify_tagRecipients({ count: counts.recipientCount })}
          · {m.news_notify_pushRecipients({ count: counts.pushCount })}
        {:else}
          {m.news_notify_pushRecipients({ count: counts.pushCount })}
        {/if}
      </p>

      {#if counts.recipientCount === 0}
        <p class="text-destructive text-sm">
          {m.news_notify_noRecipients()}
        </p>
      {/if}
    </fieldset>

    <div class="flex flex-col gap-2">
      <Label>{m.news_notify_preview()}</Label>
      <div class="bg-muted/30 flex flex-col gap-2 rounded-md border p-4">
        <div class="flex items-center gap-3">
          <div
            class="bg-primary/10 text-primary flex size-10 shrink-0 items-center justify-center rounded-full"
          >
            <Megaphone class="size-5" />
          </div>
          <div class="flex min-w-0 flex-col">
            <p class="font-semibold break-words">
              {$form.title || m.news_notify_previewTitle()}
            </p>
            <p class="text-sm break-words">
              {$form.message || m.news_notify_previewMessage()}
            </p>
            {#if $form.link}
              <p class="text-muted-foreground text-xs break-all">
                {$form.link}
              </p>
            {/if}
          </div>
        </div>
      </div>
    </div>

    <div class="flex justify-end gap-2">
      <Button href="/news" variant="outline">{m.cancel()}</Button>
      <AlertDialog.Root>
        <AlertDialog.Trigger
          type="button"
          class={buttonVariants({ class: "gap-2" })}
          disabled={counts.recipientCount === 0 || countsLoading}
        >
          <Megaphone class="size-4" />
          {m.news_notify_send()}
        </AlertDialog.Trigger>
        <AlertDialog.Content>
          <AlertDialog.Header>
            <AlertDialog.Title>
              {m.news_notify_confirmTitle()}
            </AlertDialog.Title>
            <AlertDialog.Description>
              {m.news_notify_confirmDescription({
                count: counts.recipientCount,
                pushCount: counts.pushCount,
              })}
            </AlertDialog.Description>
          </AlertDialog.Header>
          <AlertDialog.Footer>
            <AlertDialog.Cancel type="button">{m.cancel()}</AlertDialog.Cancel>
            <AlertDialog.Action type="submit" form={formId} disabled={$delayed}>
              {m.news_notify_send()}
              {#if $delayed}<Spinner />{/if}
            </AlertDialog.Action>
          </AlertDialog.Footer>
        </AlertDialog.Content>
      </AlertDialog.Root>
    </div>
  </form>
</div>
