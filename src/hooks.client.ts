import type { HandleClientError } from "@sveltejs/kit";
import { reportClientError } from "$lib/utils/client/reportClientError";

// Called for unexpected errors thrown while loading or rendering a page.
export const handleError: HandleClientError = ({ error, status, message }) => {
  // Statuses below 500 are logged by the server already.
  if (status >= 500) {
    reportClientError("load", error);
  }

  return { message };
};

// `handleError` doesn't see errors from event handlers, timers, or promises nobody awaits.

window.addEventListener("error", (event) => {
  // This skips errors from browser extensions &c.
  if (!event.filename.startsWith(window.location.origin)) {
    return;
  }

  reportClientError("error", event.error ?? event.message);
});

window.addEventListener("unhandledrejection", (event) => {
  reportClientError("unhandledrejection", event.reason);
});
