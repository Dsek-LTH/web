import {
  PUBLIC_BUCKETS_DOCUMENTS,
  PUBLIC_BUCKETS_FILES,
} from "$env/static/public";
import apiNames from "$lib/utils/apiNames";
import type { AuthUser } from "@zenstackhq/runtime";
import { beforeEach, describe, expect, it, vi } from "vitest";

const { uploadFileWithKey } = vi.hoisted(() => ({
  uploadFileWithKey: vi.fn(),
}));
const { updateGroupMap } = vi.hoisted(() => ({ updateGroupMap: vi.fn() }));

vi.mock("$lib/files/uploadFiles", () => ({ uploadFileWithKey }));
vi.mock("$lib/files/documentGroups", () => ({ updateGroupMap }));

import * as m from "$paraglide/messages";
import { planBulkUpload, type BulkPlan } from "./bulkUpload";
import { uploadDocumentsBulk, uploadDocumentsFile } from "./uploadFiles";
import { uploadSchema, type UploadSchema } from "./types";

const user = {} as AuthUser;
const data = (overrides: Partial<UploadSchema> = {}) =>
  ({
    type: "meeting",
    folder: "HTM1",
    group: "Fika",
    name: "Motion",
    year: 2026,
    file: new File(["x"], "Motion.pdf", { type: "application/pdf" }),
    ...overrides,
  }) as UploadSchema;

describe("uploadSchema", () => {
  it.each(["", "HTM1/Fika", "../HTM1"])(
    "rejects invalid folder %j",
    (folder) => {
      const result = uploadSchema.safeParse({
        folder,
        file: new File(["x"], "x.pdf", { type: "application/pdf" }),
      });

      expect(result.success).toBe(false);
    },
  );

  it("trims the folder name", () => {
    const result = uploadSchema.safeParse({
      folder: " HTM1 ",
      file: new File(["x"], "x.pdf", { type: "application/pdf" }),
    });

    expect(result.success).toBe(true);
    expect(result.data?.folder).toBe("HTM1");
  });
});

describe("uploadDocumentsFile", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    uploadFileWithKey.mockResolvedValue({
      url: "https://files/documents/public/2026/HTM1/Motion.pdf",
      key: "public/2026/HTM1/Motion.pdf",
    });
    updateGroupMap.mockResolvedValue(undefined);
  });

  it("writes the uploaded file's group to the meeting sidecar", async () => {
    const map: Record<string, string> = {};
    updateGroupMap.mockImplementationOnce(
      async (_user, _bucket, _folder, mutate) => mutate(map),
    );

    const form = data();
    await uploadDocumentsFile(user, form);

    expect(uploadFileWithKey).toHaveBeenCalledWith(
      user,
      form.file,
      "public/2026/HTM1",
      PUBLIC_BUCKETS_DOCUMENTS,
      "Motion",
    );
    expect(updateGroupMap).toHaveBeenCalledWith(
      user,
      PUBLIC_BUCKETS_DOCUMENTS,
      "public/2026/HTM1",
      expect.any(Function),
      apiNames.FILES.BUCKET(PUBLIC_BUCKETS_DOCUMENTS).CREATE,
    );
    expect(map).toEqual({ "Motion.pdf": "Fika" });
  });

  it("does not write a sidecar when no group was chosen", async () => {
    await uploadDocumentsFile(user, data({ group: "" }));

    expect(updateGroupMap).not.toHaveBeenCalled();
  });

  it("fails the upload when the sidecar write fails", async () => {
    updateGroupMap.mockRejectedValueOnce(new Error("sidecar unavailable"));

    await expect(uploadDocumentsFile(user, data())).rejects.toThrow(
      "sidecar unavailable",
    );
  });

  it("ignores the group for requirement uploads", async () => {
    uploadFileWithKey.mockResolvedValueOnce({
      url: "https://files/files/public/kravprofiler/2026/EDAF05/x.pdf",
      key: "public/kravprofiler/2026/EDAF05/x.pdf",
    });

    await uploadDocumentsFile(
      user,
      data({ type: "requirement", folder: "EDAF05" }),
    );

    expect(updateGroupMap).not.toHaveBeenCalled();
    expect(uploadFileWithKey).toHaveBeenCalledWith(
      user,
      expect.any(File),
      "public/kravprofiler/2026/EDAF05",
      PUBLIC_BUCKETS_FILES,
      "Motion",
    );
  });
});

describe("uploadDocumentsBulk", () => {
  const plan = (paths: string[]) =>
    planBulkUpload({ type: "meeting", year: 2026, paths });
  const files = (...names: string[]) =>
    names.map((name) => new File(["x"], name, { type: "application/pdf" }));
  const entries = (bulkPlan: BulkPlan, selected: File[]) =>
    bulkPlan.targets.map((target, index) => ({
      target,
      file: selected[index]!,
    }));

  beforeEach(() => {
    vi.clearAllMocks();
    uploadFileWithKey.mockImplementation(
      async (_user, _file, prefix, _bucket, name) => ({
        url: `https://files/${prefix}/${name}.pdf`,
        key: `${prefix}/${name}.pdf`,
      }),
    );
    updateGroupMap.mockResolvedValue(undefined);
  });

  it("uploads top-level files and agenda items, then writes the sidecar once", async () => {
    const map: Record<string, string> = {};
    updateGroupMap.mockImplementationOnce(
      async (_user, _bucket, _folder, mutate) => mutate(map),
    );
    const paths = [
      "S27/Kallelse_S27.pdf",
      "S27/Val av Caféfunkisar/Val_av_Caffunkisar.pdf",
    ];
    const selected = files("Kallelse_S27.pdf", "Val_av_Caffunkisar.pdf");
    const bulkPlan = plan(paths);

    const result = await uploadDocumentsBulk(
      user,
      bulkPlan,
      entries(bulkPlan, selected),
      {
        overwrite: new Set(),
        skip: new Set(),
      },
    );

    expect(uploadFileWithKey).toHaveBeenNthCalledWith(
      1,
      user,
      selected[0],
      "public/2026/S27",
      PUBLIC_BUCKETS_DOCUMENTS,
      "Kallelse_S27",
      undefined,
      false,
    );
    expect(uploadFileWithKey).toHaveBeenNthCalledWith(
      2,
      user,
      selected[1],
      "public/2026/S27/Val av Caféfunkisar",
      PUBLIC_BUCKETS_DOCUMENTS,
      "Val_av_Caffunkisar",
      undefined,
      false,
    );
    expect(updateGroupMap).toHaveBeenCalledTimes(1);
    expect(map).toEqual({
      "Val av Caféfunkisar/Val_av_Caffunkisar.pdf": "Val av Caféfunkisar",
    });
    expect(result).toMatchObject({ uploaded: 2, skipped: [], failed: [] });
  });

  it("skips files the user declined and overwrites approved conflicts", async () => {
    const paths = ["S27/a.pdf", "S27/b.pdf"];
    const bulkPlan = plan(paths);
    const selected = files("a.pdf", "b.pdf");

    const result = await uploadDocumentsBulk(
      user,
      bulkPlan,
      entries(bulkPlan, selected),
      {
        overwrite: new Set(["S27/b.pdf"]),
        skip: new Set(["S27/a.pdf"]),
      },
    );

    expect(uploadFileWithKey).toHaveBeenCalledTimes(1);
    expect(uploadFileWithKey).toHaveBeenCalledWith(
      user,
      expect.any(File),
      "public/2026/S27",
      PUBLIC_BUCKETS_DOCUMENTS,
      "b",
      undefined,
      true,
    );
    expect(result.skipped).toEqual(["S27/a.pdf"]);
    expect(result.uploaded).toBe(1);
  });

  it("keeps successful uploads when one file fails", async () => {
    uploadFileWithKey.mockRejectedValueOnce(new Error("storage is down"));

    const bulkPlan = plan(["S27/a.pdf", "S27/agenda-item/b.pdf"]);
    const selected = files("a.pdf", "b.pdf");

    const result = await uploadDocumentsBulk(
      user,
      bulkPlan,
      entries(bulkPlan, selected),
      { overwrite: new Set(), skip: new Set() },
    );

    expect(result.uploaded).toBe(1);
    expect(result.failed).toEqual([
      { name: "S27/a.pdf", error: "storage is down" },
    ]);
    expect(updateGroupMap).toHaveBeenCalledTimes(1);
  });

  it("reports a conflict race as an existing file", async () => {
    uploadFileWithKey.mockRejectedValueOnce(
      Object.assign(new Error("wrapped upload error"), {
        cause: { status: 409 },
      }),
    );

    const bulkPlan = plan(["S27/a.pdf"]);
    const selected = files("a.pdf");

    const result = await uploadDocumentsBulk(
      user,
      bulkPlan,
      entries(bulkPlan, selected),
      { overwrite: new Set(), skip: new Set() },
    );

    expect(result.failed).toEqual([
      {
        name: "S27/a.pdf",
        error: m.documents_bulk_errors_exists(),
      },
    ]);
  });

  it("uses the uploaded key when writing the sidecar", async () => {
    uploadFileWithKey.mockResolvedValueOnce({
      url: "https://files/documents/public/2026/S27/group/compressed.webp",
      key: "public/2026/S27/group/compressed.webp",
    });
    const map: Record<string, string> = {};
    updateGroupMap.mockImplementationOnce(
      async (_user, _bucket, _folder, mutate) => mutate(map),
    );
    const bulkPlan = plan(["S27/group/a.png"]);
    const selected = [new File(["x"], "a.png", { type: "image/png" })];

    await uploadDocumentsBulk(user, bulkPlan, entries(bulkPlan, selected), {
      overwrite: new Set(),
      skip: new Set(),
    });

    expect(map).toEqual({ "group/compressed.webp": "group" });
  });

  it("warns when the sidecar cannot be saved", async () => {
    updateGroupMap.mockRejectedValueOnce(new Error("sidecar unavailable"));

    const bulkPlan = plan(["S27/agenda-item/a.pdf"]);
    const selected = files("a.pdf");

    const result = await uploadDocumentsBulk(
      user,
      bulkPlan,
      entries(bulkPlan, selected),
      { overwrite: new Set(), skip: new Set() },
    );

    expect(result.uploaded).toBe(1);
    expect(result.warning).toBe(m.documents_bulk_errors_groupNotSaved());
  });
});
