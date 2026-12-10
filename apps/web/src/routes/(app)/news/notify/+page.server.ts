import { fail, type NumericRange } from "@sveltejs/kit";
import { redirect } from "sveltekit-flash-message/server";
import type { Actions, PageServerLoad } from "./$types";
import { message, superValidate } from "sveltekit-superforms/server";
import { zod4 } from "sveltekit-superforms/adapters";
import apiNames from "$lib/utils/apiNames";
import { goError, requirePolicy } from "$lib/utils/access";
import { serverApi } from "$lib/server/apiClient";
import * as m from "$paraglide/messages";
import { announcementSchema } from "./schema";

export const load: PageServerLoad = async (event) => {
  requirePolicy(event.locals.user, apiNames.NOTIFICATION.SEND);
  const api = serverApi(event);
  const [audience, tags] = await Promise.all([
    api.GET("/announcements/audience"),
    api.GET("/tags", {}),
  ]);
  if (audience.error)
    goError(audience.response, audience.error, "Failed to count members");
  if (tags.error) goError(tags.response, tags.error, "Failed to load tags");

  return {
    ...audience.data,
    allTags: tags.data,
    form: await superValidate(zod4(announcementSchema)),
  };
};

export const actions: Actions = {
  // The schema is instant feedback; Go checks the policy and the link.
  send: async (event) => {
    const form = await superValidate(event.request, zod4(announcementSchema));
    if (!form.valid) return fail(400, { form });
    const { title, message: text, link, audience, tagIds } = form.data;
    const res = await serverApi(event).POST("/announcements", {
      body: {
        title,
        message: text || undefined,
        link: link || undefined,
        tagIds: audience === "tags" ? tagIds : undefined,
      },
    });
    if (res.error) {
      return message(
        form,
        {
          message: `${m.news_notify_failed()}${res.error.detail ? `: ${res.error.detail}` : ""}`,
          type: "error",
        },
        { status: res.response.status as NumericRange<400, 599> },
      );
    }
    throw redirect(
      "/news",
      { message: m.news_notify_sent(), type: "success" },
      event,
    );
  },
};
