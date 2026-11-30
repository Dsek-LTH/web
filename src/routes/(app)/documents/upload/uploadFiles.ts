import { updateGroupMap } from "$lib/files/documentGroups";
import { uploadFileWithKey } from "$lib/files/uploadFiles";
import apiNames from "$lib/utils/apiNames";
import { isHttpError } from "@sveltejs/kit";
import type { AuthUser } from "@zenstackhq/runtime";
import * as m from "$paraglide/messages";
import { getMeetingFileKey } from "../grouping";
import type { BulkPlan, BulkUploadResult } from "./bulkUpload";
import { typeToPath } from "./helpers";
import type { UploadSchema } from "./types";

export const uploadDocumentsFile = async (
  user: AuthUser,
  data: UploadSchema,
) => {
  const { folder, group, name, year, type, file } = data;

  const { path, bucket } = typeToPath[type];
  const effectiveGroup = type === "requirement" ? "" : group;
  const meetingFolder = path(year, folder);
  // await prisma.meeting.upsert({
  //   where: { url: folderPath },
  //   update: {},
  //   create: { title: meeting, date, url: folderPath },
  // });
  const { url, key: uploadedKey } = await uploadFileWithKey(
    user,
    file,
    meetingFolder,
    bucket,
    name,
  );

  if (effectiveGroup) {
    const fileKey = getMeetingFileKey(uploadedKey, meetingFolder);
    await updateGroupMap(
      user,
      bucket,
      meetingFolder,
      (map) => {
        map[fileKey] = effectiveGroup;
        return true;
      },
      apiNames.FILES.BUCKET(bucket).CREATE,
    );
  }

  return url;
};

const isConflict = (error: unknown) =>
  isHttpError(error, 409) ||
  (typeof error === "object" &&
    error !== null &&
    "status" in error &&
    error.status === 409);

export type BulkDecisions = {
  overwrite: Set<string>;
  skip: Set<string>;
};

export const uploadDocumentsBulk = async (
  user: AuthUser,
  plan: BulkPlan,
  files: File[],
  { overwrite, skip }: BulkDecisions,
): Promise<BulkUploadResult> => {
  const result: BulkUploadResult = { uploaded: 0, skipped: [], failed: [] };
  const groups: Array<{ fileKey: string; group: string }> = [];

  // shortcut: the conflict preflight and the PUT are separate requests, so a
  // file created in between can still be overwritten. Use conditional PUTs if
  // strict overwrite guarantees are needed.
  for (const [index, target] of plan.targets.entries()) {
    const file = files[index];
    if (!file) {
      result.failed.push({
        name: target.relativePath,
        error: m.documents_bulk_errors_fileCount(),
      });
      continue;
    }
    if (skip.has(target.relativePath)) {
      result.skipped.push(target.relativePath);
      continue;
    }

    try {
      const { key } = await uploadFileWithKey(
        user,
        file,
        target.prefix,
        plan.bucket,
        target.name,
        false,
        overwrite.has(target.relativePath),
      );
      result.uploaded += 1;
      if (target.group) {
        groups.push({
          fileKey: getMeetingFileKey(key, plan.folder),
          group: target.group,
        });
      }
    } catch (error) {
      const cause = error instanceof Error ? error.cause : undefined;
      result.failed.push({
        name: target.relativePath,
        error: isConflict(cause)
          ? m.documents_bulk_errors_exists()
          : error instanceof Error
            ? error.message
            : String(error),
      });
    }
  }

  if (groups.length > 0) {
    try {
      await updateGroupMap(
        user,
        plan.bucket,
        plan.folder,
        (map) => {
          for (const { fileKey, group } of groups) {
            map[fileKey] = group;
          }
          return true;
        },
        apiNames.FILES.BUCKET(plan.bucket).CREATE,
      );
    } catch (error) {
      console.error("Could not save bulk upload agenda items", error);
      result.warning = m.documents_bulk_errors_groupNotSaved();
    }
  }

  return result;
};
