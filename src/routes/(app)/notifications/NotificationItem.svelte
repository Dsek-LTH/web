<script lang="ts">
  import { Button } from "$lib/components/ui/button";
  import MemberAvatars from "$lib/components/member/MemberAvatars.svelte";
  import { Trash } from "@lucide/svelte";
  import Megaphone from "@lucide/svelte/icons/megaphone";
  import dayjs from "dayjs";
  import type { NotificationGroup } from "$lib/utils/notifications/group";
  import { NotificationType } from "$lib/utils/notifications/types";
  import { deleteNotification } from "./data.remote";
  import { enhanceWithToast } from "$lib/stores/toast";

  const {
    notification,
    onDismissed,
  }: { notification: NotificationGroup; onDismissed?: (id: number) => void } =
    $props();
</script>

<div
  class="hover:bg-accent flex w-full flex-row items-center justify-between rounded-md p-2"
>
  <svelte:element
    this={notification.link ? "a" : "div"}
    href={notification.link || undefined}
    class="flex flex-row items-center"
  >
    <div class="w-12">
      {#if notification.type === NotificationType.ANNOUNCEMENT}
        <div
          class="bg-primary/10 text-primary flex size-10 items-center justify-center rounded-full"
        >
          <Megaphone class="size-5" />
        </div>
      {:else}
        <MemberAvatars
          members={notification.authors
            .filter((author) => author?.member)
            .map((author) => author!.member)}
        />
      {/if}
    </div>
    <div class="flex flex-col pl-2">
      <span class="font-semibold">{notification.title}</span>
      {#if notification.message}
        <span class="text-sm">{notification.message}</span>
      {/if}
      <span class="text-xs font-light">
        {dayjs(notification.createdAt).format("YYYY-MM-DD")}
      </span>
    </div>
  </svelte:element>
  <form
    {...enhanceWithToast(
      deleteNotification.for(notification.id),
      async (helpers) => {
        if (await helpers.submit()) onDismissed?.(notification.id);
      },
    )}
  >
    {#if notification.individualIds.length > 1}
      <input
        type="hidden"
        name="notificationIds"
        value={notification.individualIds.join(",")}
      />
    {:else}
      <input type="hidden" name="notificationId" value={notification.id} />
    {/if}
    <Button
      aria-label="dismiss notification"
      size="icon"
      variant="ghost"
      class="text-muted-foreground ml-2 size-10 shrink-0"
      type="submit"><Trash class="size-4" /></Button
    >
  </form>
</div>
