import type { Audience } from "@prisma/client";

export type AudienceSite = "main" | "nollning";

// Update this and the enum "Audience" in the database when
// adding new audiences. This should probably be in the database
// as well ¯\(ツ)/¯
//
// roles: any one of these roles is enough to read the audience. "*" is given to
//        every user, including signed out ones. An empty list means nobody.
// site:  which site lists the audience (see audienceWhere).
export const AUDIENCES = {
  PUBLIC: { roles: ["*"], site: "main" },
  NOLLNING: { roles: ["*"], site: "nollning" },
  BOARD: { roles: ["dsek.styr"], site: "main" },
  DCHIP: { roles: ["dchip"], site: "main" },
} as const satisfies Record<
  Audience,
  { roles: readonly string[]; site: AudienceSite }
>;

/** Anything with roles, e.g. `locals.user`. Undefined means signed out. */
export type AudienceUser = { roles: readonly string[] } | undefined;

const audiences = Object.keys(AUDIENCES) as Audience[];

/** The audiences this user is allowed to read. */
export const readableAudiences = (user: AudienceUser): Audience[] => {
  const roles = user?.roles ?? ["*"];
  return audiences.filter((audience) =>
    AUDIENCES[audience].roles.some((role) => roles.includes(role)),
  );
};

/**
 * Prisma `where` fragment for events and articles: only the audiences the user
 * can read that belong on `site`. "any" skips the site check, e.g. for search.
 * Combine with other filters through `AND`, not by spreading.
 */
export const audienceWhere = (
  site: AudienceSite | "any",
  user: AudienceUser,
): { audience: { in: Audience[] } } => ({
  audience: {
    in: readableAudiences(user).filter(
      (audience) => site === "any" || AUDIENCES[audience].site === site,
    ),
  },
});
