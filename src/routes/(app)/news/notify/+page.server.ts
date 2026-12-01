import { fail } from "@sveltejs/kit";
import { redirect } from "sveltekit-flash-message/server";
import type { Actions, PageServerLoad } from "./$types";
import { message, superValidate } from "sveltekit-superforms/server";
import { zod4 } from "sveltekit-superforms/adapters";
import apiNames from "$lib/utils/apiNames";
import { authorize } from "$lib/utils/authorization";
import authorizedPrismaClient from "$lib/server/authorizedPrisma";
import sendNotification from "$lib/utils/notifications";
import {
  NotificationSettingType,
  NotificationType,
} from "$lib/utils/notifications/types";
import * as m from "$paraglide/messages";
import { announcementSchema } from "./schema";

export const load: PageServerLoad = async ({ locals }) => {
  authorize(apiNames.NOTIFICATION.SEND, locals.user);

  const [recipientCount, pushCount] = await Promise.all([
    authorizedPrismaClient.member.count({
      where: {
        subscriptionSettings: {
          some: { type: NotificationSettingType.ANNOUNCEMENT },
        },
      },
    }),
    authorizedPrismaClient.member.count({
      where: {
        subscriptionSettings: {
          some: {
            type: NotificationSettingType.ANNOUNCEMENT,
            pushNotification: true,
          },
        },
        tokens: { some: {} },
      },
    }),
  ]);

  return {
    recipientCount,
    pushCount,
    form: await superValidate(zod4(announcementSchema)),
  };
};

export const actions: Actions = {
  send: async (event) => {
    const { request, locals } = event;
    authorize(apiNames.NOTIFICATION.SEND, locals.user);
    const form = await superValidate(request, zod4(announcementSchema));
    if (!form.valid) return fail(400, { form });

    try {
      await sendNotification({
        title: form.data.title,
        message: form.data.message,
        link: form.data.link,
        type: NotificationType.ANNOUNCEMENT,
        sendToAll: true,
      });
    } catch (error) {
      console.error("Failed to send announcement", error);
      return message(form, {
        message: m.news_notify_failed(),
        type: "error",
      });
    }

    throw redirect(
      "/news",
      { message: m.news_notify_sent(), type: "success" },
      event,
    );
  },
};
