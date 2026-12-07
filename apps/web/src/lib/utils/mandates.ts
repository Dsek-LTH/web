/**
 * A mandate that has not started yet: the holder is elected but not in
 * office, shown as "<position> electus". `startDate` is the API's
 * YYYY-MM-DD (or a Date); `at` is the moment to judge it at.
 */
export const isElectus = (
  startDate: Date | string | undefined,
  at: Date = new Date(),
): boolean => startDate != null && at < new Date(startDate);
