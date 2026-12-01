import * as m from "$paraglide/messages";
import { isHttpError, json, type RequestHandler } from "@sveltejs/kit";
import {
  bulkErrorMessage,
  planBulkUpload,
  type BulkUploadType,
} from "../bulkUpload";
import { findBulkConflicts } from "../bulkUpload.server";

export const POST: RequestHandler = async ({ request, locals }) => {
  const body = (await request.json().catch(() => null)) as {
    type?: unknown;
    year?: unknown;
    paths?: unknown;
    types?: unknown;
  } | null;

  let plan;
  try {
    plan = planBulkUpload({
      type: body?.type as BulkUploadType,
      year: Number(body?.year),
      paths: Array.isArray(body?.paths)
        ? body.paths.filter((path): path is string => typeof path === "string")
        : [],
      types: Array.isArray(body?.types)
        ? body.types.filter((type): type is string => typeof type === "string")
        : undefined,
    });
  } catch (error) {
    return json({ error: bulkErrorMessage(error) }, { status: 400 });
  }

  try {
    return json({ conflicts: await findBulkConflicts(locals.user, plan) });
  } catch (error) {
    if (isHttpError(error)) {
      return json(
        {
          error:
            error.status === 401 || error.status === 403
              ? m.documents_bulk_errors_notAuthorized()
              : m.documents_bulk_errors_uploadFailed(),
        },
        { status: error.status },
      );
    }
    console.error("Could not check bulk upload conflicts", error);
    return json(
      { error: m.documents_bulk_errors_uploadFailed() },
      { status: 500 },
    );
  }
};
