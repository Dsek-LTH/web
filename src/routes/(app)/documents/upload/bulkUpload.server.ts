import { fileHandler } from "$lib/files";
import { isHttpError } from "@sveltejs/kit";
import type { AuthUser } from "@zenstackhq/runtime";
import type { BulkPlan } from "./bulkUpload";

const isConflict = (error: unknown) =>
  isHttpError(error, 409) ||
  (typeof error === "object" &&
    error !== null &&
    "status" in error &&
    error.status === 409);

export const findBulkConflicts = async (
  user: AuthUser | undefined,
  plan: BulkPlan,
): Promise<string[]> => {
  const conflicts: string[] = [];

  for (const target of plan.targets) {
    try {
      // getPresignedPutUrl also authorizes the upload and checks existence.
      await fileHandler.getPresignedPutUrl(
        user,
        plan.bucket,
        target.key,
        false,
      );
    } catch (error) {
      if (isConflict(error)) {
        conflicts.push(target.relativePath);
        continue;
      }
      throw error;
    }
  }

  return conflicts;
};
