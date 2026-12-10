import { env } from "$env/dynamic/public";
import { loadFlash } from "sveltekit-flash-message/server";
import { serverApi } from "$lib/server/apiClient";

// The alerts and the unread notification count, on every page.
export const load = loadFlash(async (event) => {
  const { locals, depends } = event;
  depends("/api/notifications/my");
  depends("alerts");

  const { user } = locals;
  // serverApi, so Go knows the caller during SSR too: which alerts they
  // dismissed, and whose notifications to count.
  const api = serverApi(event);
  // Only the cheap unread count is loaded up front - NotificationBell
  // fetches the actual list lazily, paginated, once it's opened (see
  // notifications/data.remote.ts). It's awaited alongside the alerts rather
  // than streamed: SvelteKit sends a streamed page with status 200 even
  // when it renders an error, and this layout wraps every page.
  const [alertsRes, unreadCount] = await Promise.all([
    api.GET("/alerts", {}),
    user?.memberId
      ? api
          .GET("/notifications/unread-count", {})
          .then((res) => res.data?.count ?? 0)
      : undefined,
  ]);

  return {
    alerts: alertsRes.data ?? [],
    unreadCount,
  };
});

export type GlobalAppLoadData = Awaited<ReturnType<typeof load>>;

export const ssr = env.PUBLIC_DISABLE_SSR_GLOBALLY === "true" ? false : true;
