import type { AuthUser } from "@zenstackhq/runtime";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { getPresignedPutUrl } = vi.hoisted(() => ({
  getPresignedPutUrl: vi.fn(),
}));

vi.mock("$lib/files", () => ({ fileHandler: { getPresignedPutUrl } }));

import { planBulkUpload } from "./bulkUpload";
import { findBulkConflicts } from "./bulkUpload.server";

const user = {} as AuthUser;
const plan = planBulkUpload({
  type: "meeting",
  year: 2026,
  paths: ["S27/a.pdf", "S27/agenda-item/b.pdf"],
});

describe("findBulkConflicts", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("returns the paths that already exist", async () => {
    getPresignedPutUrl
      .mockResolvedValueOnce("https://files.example/put")
      .mockRejectedValueOnce({ status: 409, body: { message: "exists" } });

    await expect(findBulkConflicts(user, plan)).resolves.toEqual([
      "S27/agenda-item/b.pdf",
    ]);
    expect(getPresignedPutUrl).toHaveBeenNthCalledWith(
      1,
      user,
      "documents",
      "public/2026/S27/a.pdf",
      false,
    );
  });

  it("returns an empty list when nothing exists", async () => {
    getPresignedPutUrl.mockResolvedValue("https://files.example/put");

    await expect(findBulkConflicts(user, plan)).resolves.toEqual([]);
  });

  it("does not hide storage errors", async () => {
    getPresignedPutUrl.mockRejectedValueOnce(new Error("storage is down"));

    await expect(findBulkConflicts(user, plan)).rejects.toThrow(
      "storage is down",
    );
  });
});
