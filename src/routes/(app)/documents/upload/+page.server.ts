import { getRequirementProfileFolders } from "../requirementProfiles.server";
import * as m from "$paraglide/messages";
import { fail } from "@sveltejs/kit";
import { zod4 } from "sveltekit-superforms/adapters";
import { message, superValidate, withFiles } from "sveltekit-superforms/server";
import type { Actions, PageServerLoad } from "./$types";
import {
  BulkUploadError,
  bulkErrorMessage,
  planBulkUpload,
  type BulkUploadType,
} from "./bulkUpload";
import { uploadSchema } from "./types";
import { uploadDocumentsBulk, uploadDocumentsFile } from "./uploadFiles";

const parseStringArray = (value: FormDataEntryValue | null): string[] => {
  if (typeof value !== "string") return [];
  try {
    const parsed = JSON.parse(value);
    return Array.isArray(parsed)
      ? parsed.filter((item): item is string => typeof item === "string")
      : [];
  } catch {
    return [];
  }
};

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
  default: async ({ request, locals }) => {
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
    // shortcut: the whole folder is one multipart request held in memory;
    // production/staging set BODY_SIZE_LIMIT=Infinity. Upgrade to
    // browser→MinIO presigned uploads if folders get much larger.
    const data = await request.formData();
    const files = data
      .getAll("files")
      .filter((file): file is File => file instanceof File);

    try {
      const plan = planBulkUpload({
        type: data.get("type") as BulkUploadType,
        year: Number(data.get("year")),
        paths: parseStringArray(data.get("paths")),
      });
      if (files.length !== plan.targets.length) {
        throw new BulkUploadError("fileCount");
      }

      const result = await uploadDocumentsBulk(locals.user, plan, files, {
        overwrite: new Set(parseStringArray(data.get("overwrite"))),
        skip: new Set(parseStringArray(data.get("skip"))),
      });
      return { bulk: result };
    } catch (error) {
      return fail(error instanceof BulkUploadError ? 400 : 500, {
        bulk: { error: bulkErrorMessage(error) },
      });
    }
  },
};
