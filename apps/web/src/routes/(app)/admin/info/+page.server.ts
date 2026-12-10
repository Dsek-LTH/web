import { fail, type NumericRange } from "@sveltejs/kit";
import { redirect } from "sveltekit-flash-message/server";
import { setError, superValidate } from "sveltekit-superforms/server";
import { zod4 } from "sveltekit-superforms/adapters";
import { infoPageSchema } from "./schemas";
import type { Actions, PageServerLoad } from "./$types";
import * as m from "$paraglide/messages";
import { serverApi } from "$lib/server/apiClient";
import { requirePolicy } from "$lib/utils/access";
import apiNames from "$lib/utils/apiNames";

export const load: PageServerLoad = async ({ locals }) => {
  requirePolicy(locals.user, apiNames.INFO_PAGE.CREATE);
  return { form: await superValidate(zod4(infoPageSchema)) };
};

export const actions: Actions = {
  // Go makes the slug from the name, starts the page with an empty hero and
  // grants the creator info:page:<slug>:update.
  create: async (event) => {
    const form = await superValidate(event.request, zod4(infoPageSchema));
    if (!form.valid) return fail(400, { form });
    const { name, titleSv, titleEn } = form.data;
    const res = await serverApi(event).POST("/pages", {
      body: { name, titleSv, titleEn: titleEn || undefined },
    });
    if (res.error) {
      const status = res.response.status;
      if (status === 409)
        return setError(form, "name", m.admin_info_slugTaken());
      if (status === 422)
        return setError(form, "name", m.admin_info_invalidSlug());
      return fail(status as NumericRange<400, 599>, { form });
    }
    throw redirect(
      `/info/${res.data.slug}`,
      { message: m.admin_info_infoPageCreated(), type: "success" },
      event,
    );
  },
};
