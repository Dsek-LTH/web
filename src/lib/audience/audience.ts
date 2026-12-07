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

/**
 * All audience keys, as a non-empty tuple so it can go straight into `z.enum`.
 * Taken from `AUDIENCES` (not the Prisma enum) so client code can use it.
 */
export const AUDIENCE_VALUES = Object.keys(AUDIENCES) as [
  Audience,
  ...Audience[],
];

/** The audiences this user is allowed to read. */
export const readableAudiences = (user: AudienceUser): Audience[] => {
  const roles = user?.roles ?? ["*"];
  return AUDIENCE_VALUES.filter((audience) =>
    AUDIENCES[audience].roles.some((role) => roles.includes(role)),
  );
};

/**
 * Whether `user` may give something `audience`: either they can read it, or it
 * is the value the item already has (`current`). The second part lets someone
 * without the role, e.g. an event admin who is not on the board, still edit
 * a restricted item as long as they leave its audience alone.
 */
export const canUseAudience = (
  user: AudienceUser,
  audience: Audience,
  current?: Audience,
): boolean =>
  audience === current || readableAudiences(user).includes(audience);

/**
 * The audiences to offer in a form's select: everything the user can use, in
 * the order of `AUDIENCES`. `current` is the item's saved audience when
 * editing, which stays in the list even if the user could not pick it anew.
 */
export const selectableAudiences = (
  user: AudienceUser,
  current?: Audience,
): Audience[] =>
  AUDIENCE_VALUES.filter((audience) => canUseAudience(user, audience, current));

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
