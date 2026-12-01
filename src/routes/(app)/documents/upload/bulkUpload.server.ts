import { fileHandler } from "$lib/files";
import { isConflictError } from "$lib/files/conflictError";
import type { AuthUser } from "@zenstackhq/runtime";
import type { BulkPlan } from "./bulkUpload";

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
      if (isConflictError(error)) {
        conflicts.push(target.relativePath);
        continue;
      }
      throw error;
    }
  }

  return conflicts;
};
