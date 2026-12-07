import {
  audienceWhere,
  type AudienceSite,
  type AudienceUser,
} from "$lib/audience/audience";
import type { Prisma } from "@prisma/client";

// functions so "new Date()" is not called at import time

/** Articles that have not been removed (a removal date in the future still counts). */
export const ARTICLE_NOT_REMOVED = (): Prisma.ArticleWhereInput => ({
  OR: [{ removedAt: { gt: new Date() } }, { removedAt: null }],
});

/** Articles that are published, i.e. not drafts and not scheduled for later. */
export const ARTICLE_IS_PUBLISHED = (): Prisma.ArticleWhereInput => ({
  publishedAt: {
    lte: new Date(),
    not: null,
  },
});

/**
 * Articles that should be listed on `site` for `user`.
 * Use "any" for everything the user may read, regardless of site.
 */
export const BASIC_ARTICLE_FILTER = (
  site: AudienceSite | "any",
  user: AudienceUser,
): Prisma.ArticleWhereInput => ({
  AND: [
    ARTICLE_NOT_REMOVED(),
    ARTICLE_IS_PUBLISHED(),
    audienceWhere(site, user),
  ],
});
