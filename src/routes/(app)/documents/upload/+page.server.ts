import { getRequirementProfileFolders } from "../requirementProfiles.server";
import * as m from "$paraglide/messages";
import { fail } from "@sveltejs/kit";
import { zod4 } from "sveltekit-superforms/adapters";
import { message, superValidate, withFiles } from "sveltekit-superforms/server";
import type { Actions, PageServerLoad } from "./$types";
import {
  BulkUploadError,
  MAX_BULK_BYTES,
  MAX_BULK_FILES,
  bulkErrorMessage,
} from "./bulkUpload";
import { parseBulkForm } from "./bulkForm";
import { uploadSchema } from "./types";
import { uploadDocumentsBulk, uploadDocumentsFile } from "./uploadFiles";

export const load: PageServerLoad = async ({ locals, url }) => {
  const form = await superValidate(zod4(uploadSchema));
  const requestedType = uploadSchema.shape.type.safeParse(
    url.searchParams.get("type"),
  );
  if (requestedType.success) {
    form.data.type = requestedType.data;
  }
  const requestedYear = uploadSchema.shape.year.safeParse(
    Number(url.searchParams.get("year")),
  );
  if (requestedYear.success) {
    form.data.year = requestedYear.data;
  }
  return {
    form,
    requirementFolders:
      form.data.type === "requirement" && locals.user
        ? await getRequirementProfileFolders(locals.user)
        : [],
  };
};

export const actions: Actions = {
  single: async ({ request, locals }) => {
    const { user } = locals;
    const form = await superValidate(request, zod4(uploadSchema), {
      allowFiles: true,
    });
    if (!form.valid) return fail(400, withFiles({ form }));
    try {
      await uploadDocumentsFile(user, form.data);
    } catch (e) {
      return message(
        form,
        {
          message: e instanceof Error ? e.message : `${e}`,
          type: "error",
        },
        { status: 500 },
      );
    }
    // Clear file and name
    form.data.file = null as unknown as File; // will work, but not type correct
    form.data.name = "";
    return message(form, {
      message: m.documents_fileUploaded(),
      type: "success",
    });
  },

  bulk: async ({ request, locals }) => {
    const user = locals.user;
    if (!user?.studentId) {
      return fail(401, {
        bulk: { error: m.documents_bulk_errors_notAuthorized() },
      });
    }

    // shortcut: the whole folder is one multipart request held in memory;
    // production/staging set BODY_SIZE_LIMIT=Infinity. Upgrade to
    // browser→MinIO presigned uploads if folders get much larger.
    const contentLength = Number(request.headers.get("content-length") ?? 0);
    if (contentLength > MAX_BULK_BYTES) {
      return fail(413, {
        bulk: { error: m.documents_bulk_errors_tooLarge() },
      });
    }

    const data = await request.formData();

    try {
      const parsed = parseBulkForm(data);
      if (parsed.entries.length > MAX_BULK_FILES) {
        throw new BulkUploadError("tooManyFiles");
      }
      const totalBytes = parsed.entries.reduce(
        (sum, { file }) => sum + file.size,
        0,
      );
      if (totalBytes > MAX_BULK_BYTES) {
        throw new BulkUploadError("tooLarge");
      }

      const result = await uploadDocumentsBulk(
        user,
        parsed.plan,
        parsed.entries,
        {
          overwrite: parsed.overwrite,
          skip: parsed.skip,
        },
      );
      return { bulk: result };
    } catch (error) {
      return fail(error instanceof BulkUploadError ? 400 : 500, {
        bulk: { error: bulkErrorMessage(error) },
      });
    }
  },
};
