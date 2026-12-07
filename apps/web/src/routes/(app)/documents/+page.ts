import { api } from "$lib/api/client";
import { error } from "@sveltejs/kit";
import { getYearOrThrowSvelteError } from "$lib/utils/url";
import type { PageLoad } from "./$types";
import { DocumentTypes as dt, isMeetingType } from "./types";

// Go (documents.Service.ListMeetings) picks the meetings of the tab's
// kind, groups their files and finds each one's notice, agenda and
// minutes.
export const load: PageLoad = async ({ fetch, url }) => {
  const year = getYearOrThrowSvelteError(url);
  const requested = url.searchParams.get("type");
  const type = isMeetingType(requested) ? requested : dt.boardMeeting;

  const res = await api.GET("/meeting-documents", {
    fetch,
    params: { query: { type, year } },
  });
  if (res.error)
    error(res.response.status, res.error.detail ?? "Failed to load documents");

  return {
    meetings: res.data ?? [],
  };
};
