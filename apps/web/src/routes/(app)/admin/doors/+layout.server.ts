import { serverApi } from "$lib/server/apiClient";
import { error } from "@sveltejs/kit";
import type { LayoutServerLoad } from "./$types";

// Go requires core:access:door:read. A server load (not +layout.ts)
// because edit/[slug]/+page.server.ts reads `doors` through parent().
export const load: LayoutServerLoad = async (event) => {
  const { params } = event;
  const res = await serverApi(event).GET("/doors", {});
  if (res.error)
    error(res.response.status, res.error.detail ?? "Failed to load doors");
  return {
    doors: res.data ?? [],
    slug: params.slug,
  };
};
