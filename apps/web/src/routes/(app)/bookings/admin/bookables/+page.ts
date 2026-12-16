import { api } from "$lib/api/client";
import { goError, requirePolicy } from "$lib/utils/access";
import apiNames from "$lib/utils/apiNames";
import type { PageLoad } from "./$types";

export const load: PageLoad = async ({ fetch, parent }) => {
  const { user } = await parent();
  requirePolicy(user, apiNames.BOOKABLES.CREATE, apiNames.BOOKABLES.UPDATE);

  const [bookablesRes, categoriesRes, doorsRes] = await Promise.all([
    api.GET("/bookables", { fetch }),
    api.GET("/bookable-categories", { fetch }),
    api.GET("/booking-doors", { fetch }),
  ]);
  if (bookablesRes.error)
    goError(bookablesRes.response, bookablesRes.error, "Bookables not found");
  if (categoriesRes.error)
    goError(
      categoriesRes.response,
      categoriesRes.error,
      "Bookable categories not found",
    );

  return {
    bookables: bookablesRes.data,
    categories: categoriesRes.data,
    // Only offers doors to pick from; the dialog keeps a bookable's current
    // door even when this list can't be read.
    doors: doorsRes.data ?? [],
    canCreate: user?.policies.includes(apiNames.BOOKABLES.CREATE) ?? false,
    canUpdate: user?.policies.includes(apiNames.BOOKABLES.UPDATE) ?? false,
  };
};
