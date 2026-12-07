import type { AuthUser } from "@zenstackhq/runtime";
import apiNames from "$lib/utils/apiNames";
import { isAuthorized } from "$lib/utils/authorization";

/**
 * Whether the user may edit the page, either through the global
 * `info:page:update` or the permission for this specific page. Pass the
 * page's own slug, not an alias, since the grants are named after the slug.
 */
export const canUpdateInfoPage = (user: AuthUser | undefined, slug: string) =>
  isAuthorized(apiNames.INFO_PAGE.UPDATE, user) ||
  isAuthorized(apiNames.INFO_PAGE.PAGE(slug).UPDATE, user);
