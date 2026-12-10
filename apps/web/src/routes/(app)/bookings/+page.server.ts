import { bookingReviewActions } from "$lib/bookings/server/actions";
import { getUpcomingBookingRequests } from "$lib/bookings/server/queries";
import { serverApi } from "$lib/server/apiClient";
import { goError } from "$lib/utils/access";
import type { Actions, PageServerLoad } from "./$types";

export const load: PageServerLoad = async (event) => {
  const [bookings, bookables] = await Promise.all([
    getUpcomingBookingRequests(event),
    serverApi(event).GET("/bookables"),
  ]);
  if (bookables.error)
    goError(bookables.response, bookables.error, "Failed to load bookables");
  // Every bookable, so the filter offers rooms without bookings too.
  return { bookings, bookables: bookables.data };
};

export const actions: Actions = bookingReviewActions;
