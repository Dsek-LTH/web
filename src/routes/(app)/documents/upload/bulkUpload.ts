import { getNameOfFile, prepareNameForFilesystem } from "$lib/files/utils";
import * as m from "$paraglide/messages";
import { isSafePathSegment } from "../groupName";
import { typeToPath } from "./helpers";

export type BulkUploadType = "meeting" | "srd";

export type BulkTarget = {
  relativePath: string;
  /** Empty for files directly in the meeting folder. */
  group: string;
  /** File name without extension, used by uploadFileWithKey. */
  name: string;
  /** Storage prefix for this file. */
  prefix: string;
  /** Exact object key in MinIO. */
  key: string;
  /** Key relative to the meeting folder, used by the group sidecar. */
  fileKey: string;
};

export type BulkPlan = {
  meeting: string;
  folder: string;
  bucket: string;
  targets: BulkTarget[];
};

export type BulkUploadResult = {
  uploaded: number;
  skipped: string[];
  failed: Array<{ name: string; error: string }>;
  warning?: string;
};

export type BulkErrorCode =
  | "invalidType"
  | "invalidYear"
  | "noFiles"
  | "noRelativePath"
  | "invalidPath"
  | "tooDeep"
  | "mixedMeetings"
  | "invalidGroup"
  | "reservedFile"
  | "duplicateFile"
  | "fileCount";

export class BulkUploadError extends Error {
  constructor(
    public code: BulkErrorCode,
    public detail?: string,
  ) {
    super(code);
  }
}

const CURRENT_YEAR = new Date().getFullYear();
const RESERVED_FILE_NAMES = new Set(["_groups.json", "_folder-preserver"]);

export const planBulkUpload = ({
  type,
  year,
  paths,
}: {
  type: BulkUploadType;
  year: number;
  paths: string[];
}): BulkPlan => {
  if (type !== "meeting" && type !== "srd") {
    throw new BulkUploadError("invalidType");
  }
  if (!Number.isInteger(year) || year < 1962 || year > CURRENT_YEAR + 1) {
    throw new BulkUploadError("invalidYear");
  }
  if (paths.length === 0) {
    throw new BulkUploadError("noFiles");
  }

  const parsed = paths.map((relativePath) => {
    if (typeof relativePath !== "string") {
      throw new BulkUploadError("invalidPath", relativePath);
    }
    if (relativePath.length === 0) {
      throw new BulkUploadError("noRelativePath");
    }
    if (relativePath.startsWith("/") || relativePath.includes("\\")) {
      throw new BulkUploadError("invalidPath", relativePath);
    }

    const parts = relativePath.split("/");
    if (
      parts.length < 2 ||
      parts.some((part) => part === "" || part === "." || part === "..")
    ) {
      throw new BulkUploadError("invalidPath", relativePath);
    }
    if (parts.length > 3) {
      throw new BulkUploadError("tooDeep", relativePath);
    }

    return {
      relativePath,
      meeting: parts[0]!,
      group: parts.length === 3 ? parts[1]! : "",
      fileName: parts.at(-1)!,
    };
  });

  const meetings = [...new Set(parsed.map(({ meeting }) => meeting))];
  if (meetings.length > 1) {
    throw new BulkUploadError("mixedMeetings", meetings.join(", "));
  }

  const meeting = meetings[0]!.trim();
  if (!meeting || !isSafePathSegment(meeting)) {
    throw new BulkUploadError("invalidPath", meetings[0] ?? "");
  }

  const { path, bucket } = typeToPath[type];
  const folder = path(year, meeting);
  const keys = new Set<string>();

  const targets = parsed.map(({ relativePath, group: rawGroup, fileName }) => {
    const group = rawGroup.trim();
    if (rawGroup && !group) {
      throw new BulkUploadError("invalidGroup", rawGroup);
    }
    if (group) {
      if (
        group.length > 80 ||
        !isSafePathSegment(group) ||
        RESERVED_FILE_NAMES.has(group)
      ) {
        throw new BulkUploadError("invalidGroup", group);
      }
    }

    const formattedName = prepareNameForFilesystem(
      getNameOfFile(fileName),
      fileName,
    );
    if (
      RESERVED_FILE_NAMES.has(fileName) ||
      RESERVED_FILE_NAMES.has(formattedName)
    ) {
      throw new BulkUploadError("reservedFile", fileName);
    }

    const prefix = group ? `${folder}/${group}` : folder;
    const key = `${prefix}/${formattedName}`;
    if (keys.has(key)) {
      throw new BulkUploadError("duplicateFile", relativePath);
    }
    keys.add(key);

    return {
      relativePath,
      group,
      name: getNameOfFile(fileName),
      prefix,
      key,
      fileKey: group ? `${group}/${formattedName}` : formattedName,
    };
  });

  return { meeting, folder, bucket, targets };
};

export const bulkErrorMessage = (error: unknown): string => {
  if (error instanceof BulkUploadError) {
    switch (error.code) {
      case "invalidType":
        return m.documents_bulk_errors_invalidType();
      case "invalidYear":
        return m.documents_bulk_errors_invalidYear();
      case "noFiles":
        return m.documents_bulk_errors_noFiles();
      case "noRelativePath":
        return m.documents_bulk_errors_noRelativePath();
      case "invalidPath":
        return m.documents_bulk_errors_invalidPath({
          path: error.detail ?? "",
        });
      case "tooDeep":
        return m.documents_bulk_errors_tooDeep({ path: error.detail ?? "" });
      case "mixedMeetings":
        return m.documents_bulk_errors_mixedMeetings({
          meetings: error.detail ?? "",
        });
      case "invalidGroup":
        return m.documents_bulk_errors_invalidGroup({
          name: error.detail ?? "",
        });
      case "reservedFile":
        return m.documents_bulk_errors_reservedFile({
          name: error.detail ?? "",
        });
      case "duplicateFile":
        return m.documents_bulk_errors_duplicateFile({
          path: error.detail ?? "",
        });
      case "fileCount":
        return m.documents_bulk_errors_fileCount();
    }
  }
  return error instanceof Error ? error.message : String(error);
};
