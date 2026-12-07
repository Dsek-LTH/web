import { PUBLIC_GO_BACKEND_URL } from "$env/static/public";
import type { RequestHandler } from "./$types";
import { passOn } from "$lib/server/proxy";

// A thin proxy to Go's GET /salto/{door} (apps/api/internal/doors). This
// URL must never move or change shape - see ../README.md: the university's
// own Salto door-lock system polls it directly, unauthenticated, expecting
// a bare newline-separated student-ID list back. No cookie forwarding
// needed (Salto has no session of its own, and neither does Go's handler
// check for one). hooks.server.ts skips its call to Go's /me for this
// path, so this handler still runs when Go is down.
//
// Go answers 503 when a door resolves to nobody or the lookup fails, and
// so does this when Go can't be reached: Salto keeps the last list it got
// as long as it isn't handed an empty one.
export const GET: RequestHandler = async ({ params, fetch }) => {
  const target = new URL(
    `/salto/${encodeURIComponent(params.door)}`,
    PUBLIC_GO_BACKEND_URL,
  );
  try {
    const response = await fetch(target);
    if (!response.ok) {
      console.error("salto: Go answered", response.status, "for", params.door);
    }
    return passOn(response);
  } catch (err) {
    console.error("salto: Go unreachable for", params.door, err);
    return new Response("Door access list is empty", {
      status: 503,
      headers: { "content-type": "text/plain; charset=utf-8" },
    });
  }
};
