import type { Prisma } from "@prisma/client";
import authorizedPrismaClient from "$lib/server/authorizedPrisma";
import { NotificationSettingType } from "./types";

/** Counts the announcement audience, optionally narrowed to tag subscribers. */
export const getAnnouncementAudienceCounts = async (tagIds: string[] = []) => {
  const where: Prisma.MemberWhereInput = {
    subscriptionSettings: {
      some: { type: NotificationSettingType.ANNOUNCEMENT },
    },
    ...(tagIds.length > 0
      ? {
          subscribedTags: {
            some: { id: { in: tagIds } },
          },
        }
      : {}),
  };

  const [recipientCount, pushCount] = await Promise.all([
    authorizedPrismaClient.member.count({ where }),
    authorizedPrismaClient.member.count({
      where: { ...where, tokens: { some: {} } },
    }),
  ]);

  return { recipientCount, pushCount };
};
