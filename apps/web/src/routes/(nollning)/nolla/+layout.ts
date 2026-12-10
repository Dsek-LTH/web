import { redirect } from "@sveltejs/kit";
import { api } from "$lib/api/client";

// After the theme is revealed, the nolla pages give way to the nollning
// site.
export const load = async (event) => {
  const res = await api.GET("/nollning/current", { fetch: event.fetch });
  if (res.data?.phase === "post_reveal") {
    redirect(302, "/nollning");
  }
};
