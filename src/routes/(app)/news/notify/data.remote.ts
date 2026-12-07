import { getRequestEvent, query } from "$app/server";
import { z } from "zod";
import apiNames from "$lib/utils/apiNames";
import { authorize } from "$lib/utils/authorization";
import { getAnnouncementAudienceCounts } from "$lib/utils/notifications/announcements";

export const getAnnouncementAudience = query(
  z.object({ tagIds: z.array(z.string().uuid()) }),
  async ({ tagIds }) => {
    const { user } = getRequestEvent().locals;
    authorize(apiNames.NOTIFICATION.SEND, user);

    return getAnnouncementAudienceCounts(tagIds);
  },
);
