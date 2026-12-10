import type { RequestHandler } from "./$types";

import { error } from "@sveltejs/kit";
import { serverApi } from "$lib/server/apiClient";

// A thin proxy to Go's PUT /notifications/push-token. The native app
// calls this URL (see AppNotificationTokenHandler.svelte), so it must stay.
export const POST: RequestHandler = async (event) => {
  const { request } = event;
  const body = await request.json();
  if (!("notificationToken" in body)) {
    error(400, "Invalid body, missing notification token");
  }
  const res = await serverApi(event).PUT("/notifications/push-token", {
    body: { token: body.notificationToken },
  });
  if (res.error)
    error(res.response.status, res.error.detail ?? "Couldn't save token");
  return new Response("Token saved");
};
