import { error } from "@sveltejs/kit";
import { serverApi } from "$lib/server/apiClient";
import type { PageServerLoad } from "./$types";

// GET /board returns the board positions sorted, with staben hidden from
// those who may not see it. serverApi, so Go knows the caller during SSR
// too.
export const load: PageServerLoad = async (event) => {
  const res = await serverApi(event).GET("/board", {});
  if (res.error)
    error(res.response.status, res.error.detail ?? "Failed to load board");
  return {
    boardPositions: res.data,
  };
};
