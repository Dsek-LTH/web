import { bookingReviewActions } from "$lib/bookings/server/actions";
import type { Actions, PageServerLoad } from "./$types";

export const load: PageServerLoad = async ({ locals }) => {
  const { prisma } = locals;
  const bookings = await prisma.bookingRequest.findMany({
    where: {
      start: {
        gte: new Date(
          Temporal.Now.zonedDateTimeISO().subtract({ weeks: 1 }).toInstant()
            .epochMilliseconds,
        ),
      },
    },
    orderBy: [{ start: "asc" }, { end: "asc" }, { status: "asc" }],
    include: {
      booker: true,
      bookables: true,
    },
  });

  const bookables = await prisma.bookable.findMany();

  return { bookings, bookables };
};

export const actions: Actions = bookingReviewActions;
