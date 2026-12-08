<script lang="ts">
  let { notificationCount }: { notificationCount: number | undefined } =
    $props();

  // Tells the native app the unread count so it can set the icon badge. An
  // effect, because it only runs in the browser: during SSR `window` doesn't
  // exist, and the throw escaped as an unhandled rejection that took the
  // whole Node process down.
  $effect(() => {
    if (notificationCount === undefined) return;
    // Stored in case this runs before the app's injected JavaScript has
    // added its listener, which reads the value when it starts.
    window.unreadNotificationCount = notificationCount;
    window.dispatchEvent(
      new CustomEvent("unreadNotificationCount", {
        detail: { count: notificationCount },
      }),
    );
  });
</script>
