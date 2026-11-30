import {
  BulkUploadError,
  planBulkUpload,
  type BulkPlan,
  type BulkUploadEntry,
  type BulkUploadType,
} from "./bulkUpload";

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

export type ParsedBulkForm = {
  plan: BulkPlan;
  entries: BulkUploadEntry[];
  overwrite: Set<string>;
  skip: Set<string>;
};

export const parseBulkForm = (data: FormData): ParsedBulkForm => {
  const files = data
    .getAll("files")
    .filter((file): file is File => file instanceof File);

  const plan = planBulkUpload({
    type: data.get("type") as BulkUploadType,
    year: Number(data.get("year")),
    paths: parseStringArray(data.get("paths")),
    types: files.map((file) => file.type),
  });

  if (files.length !== plan.targets.length) {
    throw new BulkUploadError("fileCount");
  }

  return {
    plan,
    entries: plan.targets.map((target, index) => ({
      target,
      file: files[index]!,
    })),
    overwrite: new Set(parseStringArray(data.get("overwrite"))),
    skip: new Set(parseStringArray(data.get("skip"))),
  };
};
