import * as m from "$paraglide/messages";
import { APP_TIMEZONE } from "$lib/utils/datetime";
import { createBookingEvent } from "./createBookingEvent";
import type { BookingCalendarEvent, BookingStatus } from "./eventTypes";
import { getFullName, getInitials } from "$lib/utils/client/member";
import type { ExtendedPrismaModel } from "$lib/server/extendedPrisma";

type BookingSource = {
  id: string;
  event: string | null;
  status: BookingStatus;
  start: Date | string | null;
  end: Date | string | null;
  bookables: Array<{
    name?: string | null;
    nameSv?: string | null;
    nameEn?: string | null;
  }>;
  booker: {
    firstName: string | null;
    lastName: string | null;
    studentId: string | null;
    picturePath: string | null;
  } | null;
};

export const toStockholmTime = (date: Date | string) =>
  Temporal.Instant.from(
    date instanceof Date ? date.toISOString() : date,
  ).toZonedDateTimeISO(APP_TIMEZONE);

export const getBookingLocation = (booking: BookingSource): string =>
  booking.bookables.length > 0
    ? booking.bookables.map((b) => b.name).join(", ")
    : m.booking_unknown();

export const mapBookingToCalendarEvent = (
  booking: BookingSource,
): BookingCalendarEvent | null => {
  if (!booking.start || !booking.end) return null;

  return createBookingEvent({
    id: booking.id,
    title: booking.event ?? m.booking_booking(),
    start: toStockholmTime(booking.start),
    end: toStockholmTime(booking.end),
    calendarId: booking.status,
    description: booking.event ?? "",
    location: getBookingLocation(booking),
    bookerName: booking.booker
      ? getFullName(booking.booker, {
          hideNickname: true,
        })
      : "No name",
    bookerStudentId: booking.booker?.studentId ?? "Unknown",
    bookerAvatarUrl: booking.booker?.picturePath ?? "",
    bookerInitials: getInitials(booking.booker ?? undefined),
  });
};

export const mapBookingsToCalendarEvents = (
  bookings: BookingSource[],
): BookingCalendarEvent[] =>
  bookings
    .map(mapBookingToCalendarEvent)
    .filter((booking): booking is BookingCalendarEvent => booking !== null);

export const filterBookingEvents = (
  bookings: BookingCalendarEvent[],
  opts: {
    categoryValue: string;
    defaultCategoryValue: string;
    mineOnly: boolean;
    currentStudentId: string | null;
  },
): BookingCalendarEvent[] => {
  const { categoryValue, defaultCategoryValue, mineOnly, currentStudentId } =
    opts;

  return bookings.filter((booking) => {
    const isDefaultCategory = categoryValue === defaultCategoryValue;

    if (
      !isDefaultCategory &&
      !booking.location?.split(", ").includes(categoryValue)
    ) {
      return false;
    }

    if (
      mineOnly &&
      (!currentStudentId || booking.bookerStudentId !== currentStudentId)
    ) {
      return false;
    }

    return true;
  });
};

export const getBookingStatusCount = (
  bookings: BookingCalendarEvent[],
  status: BookingStatus,
): number => bookings.filter((booking) => booking.calendarId === status).length;

export const getCategoryOptions = (
  bookables: Array<ExtendedPrismaModel<"Bookable">>,
  defaultCategory: { value: string; label: string },
): Array<{ value: string; label: string }> =>
  [defaultCategory].concat(
    bookables.map((b) => ({
      value: b.name,
      label: b.name,
    })),
  );
