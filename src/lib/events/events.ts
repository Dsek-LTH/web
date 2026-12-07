import {
  audienceWhere,
  type AudienceSite,
  type AudienceUser,
} from "$lib/audience/audience";
import type { ExtendedPrismaModel } from "$lib/server/extendedPrisma";
import type { Prisma } from "@prisma/client";

// functions so "new Date()" is not called at import time

/** Events that have not been removed (a removal date in the future still counts). */
export const EVENT_NOT_REMOVED = (): Prisma.EventWhereInput => ({
  OR: [{ removedAt: { gt: new Date() } }, { removedAt: null }],
});

/**
 * Events that should be listed on `site` for `user`.
 * Use "any" for everything the user may read, regardless of site.
 */
export const BASIC_EVENT_FILTER = (
  site: AudienceSite | "any",
  user: AudienceUser,
): Prisma.EventWhereInput => ({
  AND: [EVENT_NOT_REMOVED(), audienceWhere(site, user)],
});

export const eventLink = (
  event: Pick<ExtendedPrismaModel<"Event">, "id" | "slug">,
) => (event.slug ? `/events/${event.slug}` : `/events/id/${event.id}`);
