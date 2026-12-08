import { api } from "$lib/api/client";
import { error } from "@sveltejs/kit";
import { getYearOrThrowSvelteError } from "$lib/utils/url";
import type { PageLoad } from "./$types";

// The requirement profiles, grouped by folder
// (documents.Service.ListRequirements). The page deletes a file by
// calling Go directly.
export const load: PageLoad = async ({ fetch, url }) => {
  const year = getYearOrThrowSvelteError(url);

  const res = await api.GET("/requirement-profiles", {
    fetch,
    params: { query: { year } },
  });
  if (res.error)
    error(
      res.response.status,
      res.error.detail ?? "Failed to load requirement profiles",
    );

  return {
    folders: res.data ?? [],
    year,
  };
};
