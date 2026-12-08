import { fail } from "@sveltejs/kit";
import { redirect } from "sveltekit-flash-message/server";
import { superValidate } from "sveltekit-superforms/server";
import { zod4 } from "sveltekit-superforms/adapters";
import { governingDocumentSchema } from "../schemas";
import type { Actions, PageServerLoad } from "./$types";
import * as m from "$paraglide/messages";
import { serverApi } from "$lib/server/apiClient";
import { goError, requirePolicy } from "$lib/utils/access";
import apiNames from "$lib/utils/apiNames";

// Go requires governing_document:write to create.
export const load: PageServerLoad = async ({ locals }) => {
  requirePolicy(locals.user, apiNames.GOVERNING_DOCUMENT.CREATE);
  return { form: await superValidate(zod4(governingDocumentSchema)) };
};

export const actions: Actions = {
  create: async (event) => {
    const { request } = event;
    const form = await superValidate(request, zod4(governingDocumentSchema));
    if (!form.valid) return fail(400, { form });
    const { url, title, type } = form.data;
    const created = await serverApi(event).POST("/governing-documents", {
      body: { url, title, type },
    });
    if (created.error)
      goError(
        created.response,
        created.error,
        "Failed to create governing document",
      );
    throw redirect(
      "/documents/governing",
      {
        message: m.documents_governing_documentCreated(),
        type: "success",
      },
      event,
    );
  },
};
