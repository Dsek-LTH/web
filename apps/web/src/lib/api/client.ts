import createClient from "openapi-fetch";
import { PUBLIC_GO_BACKEND_URL } from "$env/static/public";
import { getLocale } from "$paraglide/runtime";
import type { paths } from "./schema";

/**
 * The typed client for the Go API (apps/api). Types come from schema.d.ts,
 * which `pnpm generate:api` generates from the API's OpenAPI document. Call
 * it directly where it's needed, e.g.
 * `api.GET("/articles/{slug}", { params: { path: { slug } } })`; there are
 * no wrapper functions per endpoint.
 *
 * It's outside $lib/server because universal `+page.ts` loads use it in
 * the browser too.
 *
 * In the browser, `credentials: "include"` sends the session cookie. On
 * the server there's no cookie jar: a `+page.ts` load passes its own
 * `fetch` (`api.GET(..., { fetch })`), whose calls to Go get the
 * caller's cookies from handleFetch in hooks.server.ts, and `.server.ts`
 * code uses `serverApi(event)` from $lib/server/apiClient instead.
 */
export const api = createClient<paths>({
  baseUrl: PUBLIC_GO_BACKEND_URL,
  // Send the session cookie with every request. The API allows it because
  // its CORS answer names this site's origin rather than "*" (see
  // internal/api.withCORS).
  credentials: "include",
});

// The Go API picks the language of translated fields from
// Accept-Language (apps/api/internal/locale), so send the site's chosen
// language, which can differ from the browser's.
api.use({
  onRequest({ request }) {
    request.headers.set("Accept-Language", getLocale());
    return request;
  },
});

/**
 * Request options for a multipart (file upload) endpoint: pass the body as
 * a plain object, typed by the generated schema, and it is sent as
 * FormData. Arrays become repeated fields.
 *
 *   api.POST("/images", { body: { file }, ...multipart })
 */
export const multipart = {
  bodySerializer(body: object | undefined) {
    const form = new FormData();
    for (const [key, value] of Object.entries(body ?? {})) {
      for (const item of Array.isArray(value) ? value : [value]) {
        if (item === undefined || item === null) continue;
        form.append(key, item instanceof Blob ? item : String(item));
      }
    }
    return form;
  },
};
