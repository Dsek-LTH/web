import { test as base } from "@playwright/test";
import { API_URL, WEB_URL } from "./servers";

const ownOrigins = new Set([new URL(API_URL).origin, new URL(WEB_URL).origin]);

// Pages load images and other files from hosts we don't run
// (files.dsek.se, raw.githubusercontent.com, studentlund.se, ...). When one
// of them drops a connection or is slow, the page logs a console error or
// never reaches network idle, and the test fails for something no change
// here caused. So every request to another origin gets an empty answer from
// the browser itself: the tests check our servers, not the internet.
export const test = base.extend({
  context: async ({ context }, use) => {
    await context.route(
      (url) => !ownOrigins.has(url.origin),
      (route) => route.fulfill({ status: 200, body: "" }),
    );
    await use(context);
  },
});

export { expect } from "@playwright/test";
