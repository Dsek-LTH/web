import { api } from "$lib/api/client";
import { error } from "@sveltejs/kit";
import type { PageLoad } from "./$types";

// The albums. During a nollning season Go hides those from before it
// started from callers who may not see staben
// (internal/gallery.Service.ListAlbums).
export const load: PageLoad = async ({ fetch }) => {
  const res = await api.GET("/albums", { fetch });
  if (res.error)
    error(res.response.status, res.error.detail ?? "Failed to load albums");

  return {
    albums: res.data ?? [],
  };
};
