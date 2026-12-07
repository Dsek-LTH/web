import type { RequestHandler } from "./$types";

import { error } from "@sveltejs/kit";
import { logger } from "$lib/server/logger";
import { clientErrorReportSchema } from "$lib/utils/clientErrorReport";

// Logs errors that happened in visitors' browsers, sent by reportClientError.
export const POST: RequestHandler = async ({ request }) => {
  const body: unknown = await request.json().catch(() => null);
  const result = clientErrorReportSchema.safeParse(body);
  if (!result.success) {
    error(400, "Invalid client error report");
  }

  const { source, path, message, stack, truncatedFields } = result.data;
  logger.error(
    {
      source,
      path,
      // The same field as server errors, so both are found by the same queries.
      error: { message, stack },
      truncatedFields,
      userAgent: request.headers.get("user-agent"),
    },
    "client error",
  );

  return new Response(null, { status: 204 });
};
