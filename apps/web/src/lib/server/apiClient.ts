import createClient from "openapi-fetch";
import type { RequestEvent } from "@sveltejs/kit";
import { PUBLIC_GO_BACKEND_URL } from "$env/static/public";
import { getLocale } from "$paraglide/runtime";
import { cookieHeader, forwardSetCookies } from "./goAuth";
import type { paths } from "$lib/api/schema";

/**
 * A per-request Go API client for `.server.ts` load/action code.
 *
 * On the server there's no browser cookie jar, so the shared `api` from
 * $lib/api/client calls Go anonymously there. This client sends the
 * caller's cookies with every call and passes any Set-Cookie (a refreshed
 * session) back, as fetchIdentity in goAuth.ts does for /me.
 *
 * The cookies come from event.cookies, which already holds a session Go
 * refreshed earlier in this request (identityHandle runs first).
 */
export function serverApi(event: RequestEvent) {
  const client = createClient<paths>({
    baseUrl: PUBLIC_GO_BACKEND_URL,
    credentials: "include",
  });

  client.use({
    onRequest({ request }) {
      request.headers.set("Accept-Language", getLocale());
      const cookie = cookieHeader(event.cookies);
      if (cookie) request.headers.set("cookie", cookie);
      return request;
    },
    onResponse({ response }) {
      forwardSetCookies(response, event.cookies);
      return response;
    },
  });

  return client;
}
