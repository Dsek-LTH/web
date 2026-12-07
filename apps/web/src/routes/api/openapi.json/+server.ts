import { PUBLIC_GO_BACKEND_URL } from "$env/static/public";
import type { RequestHandler } from "./$types";
import { passOn } from "$lib/server/proxy";

// The Go API's OpenAPI document, kept at this URL for those who use it
// (the interactive docs are at the API's /docs).
export const GET: RequestHandler = async ({ fetch }) =>
  passOn(await fetch(new URL("/openapi.json", PUBLIC_GO_BACKEND_URL)));
