import { isHttpError } from "@sveltejs/kit";

export const isConflictError = (error: unknown) =>
  isHttpError(error, 409) ||
  (typeof error === "object" &&
    error !== null &&
    "status" in error &&
    error.status === 409);
