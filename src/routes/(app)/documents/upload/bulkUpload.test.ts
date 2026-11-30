import { describe, expect, it } from "vitest";
import {
  BulkUploadError,
  MAX_BULK_FILES,
  isIgnoredBulkPath,
  planBulkUpload,
} from "./bulkUpload";

const plan = (
  paths: string[],
  type: "meeting" | "srd" = "meeting",
  year = 2026,
) => planBulkUpload({ type, year, paths });

const errorCode = (paths: string[], type: "meeting" | "srd" = "meeting") => {
  try {
    plan(paths, type);
  } catch (error) {
    expect(error).toBeInstanceOf(BulkUploadError);
    return (error as BulkUploadError).code;
  }
  throw new Error("Expected planning to fail");
};

describe("planBulkUpload", () => {
  it("uses the top folder as meeting and direct subfolders as agenda items", () => {
    const result = plan([
      "S27/Kallelse_S27.pdf",
      "S27/Val av Caféfunkisar/Val_av_Caffunkisar.pdf",
      "S27/Stadfästande av Aktuvalberedningen 2027/Stadfastande_av_Aktuvalberedningen_2027.pdf",
    ]);

    expect(result.meeting).toBe("S27");
    expect(result.folder).toBe("public/2026/S27");
    expect(result.bucket).toBe("documents");
    expect(
      result.targets.map(({ relativePath, group, key }) => ({
        relativePath,
        group,
        key,
      })),
    ).toEqual([
      {
        relativePath: "S27/Kallelse_S27.pdf",
        group: "",
        key: "public/2026/S27/Kallelse_S27.pdf",
      },
      {
        relativePath: "S27/Val av Caféfunkisar/Val_av_Caffunkisar.pdf",
        group: "Val av Caféfunkisar",
        key: "public/2026/S27/Val av Caféfunkisar/Val_av_Caffunkisar.pdf",
      },
      {
        relativePath:
          "S27/Stadfästande av Aktuvalberedningen 2027/Stadfastande_av_Aktuvalberedningen_2027.pdf",
        group: "Stadfästande av Aktuvalberedningen 2027",
        key: "public/2026/S27/Stadfästande av Aktuvalberedningen 2027/Stadfastande_av_Aktuvalberedningen_2027.pdf",
      },
    ]);
  });

  it("uses the SRD folder layout and bucket", () => {
    const result = plan(["SRD25/2026-12-02-srd25-notice.pdf"], "srd");

    expect(result.folder).toBe("public/srd/2026/SRD25");
    expect(result.bucket).toBe("files");
    expect(result.targets[0]?.key).toBe(
      "public/srd/2026/SRD25/2026-12-02-srd25-notice.pdf",
    );
  });

  it("passes the original name to the shared filename formatter", () => {
    const result = plan(["S27/Val av Caféfunkisar/Val av Caféfunkisar.pdf"]);
    const target = result.targets[0];

    expect(target?.name).toBe("Val av Caféfunkisar");
    expect(target?.prefix).toBe("public/2026/S27/Val av Caféfunkisar");
    expect(target?.key.startsWith(`${target.prefix}/`)).toBe(true);
    expect(target?.key.endsWith(".pdf")).toBe(true);
  });

  it("rejects mixed top folders", () => {
    expect(errorCode(["S27/a.pdf", "VTM/b.pdf"])).toBe("mixedMeetings");
  });

  it("rejects files nested more than one agenda item folder deep", () => {
    expect(errorCode(["S27/agenda-item/attachment/a.pdf"])).toBe("tooDeep");
  });

  it.each(["../S27/a.pdf", "S27\\\\a.pdf", "S27//a.pdf", "/S27/a.pdf"])(
    "rejects unsafe path %j",
    (path) => {
      expect(errorCode([path])).toBe("invalidPath");
    },
  );

  it("rejects invalid agenda item names", () => {
    expect(errorCode(["S27/_groups.json/file.pdf"])).toBe("invalidGroup");
    expect(errorCode([`S27/${"a".repeat(81)}/file.pdf`])).toBe("invalidGroup");
  });

  it("reports no files when only group sidecars are selected", () => {
    expect(errorCode(["S27/_groups.json"])).toBe("noFiles");
    expect(errorCode(["S27/_folder-preserver"])).toBe("noFiles");
  });

  it("ignores group sidecars instead of failing the folder", () => {
    const result = plan(["S27/a.pdf", "S27/_groups.json"]);

    expect(result.targets.map(({ relativePath }) => relativePath)).toEqual([
      "S27/a.pdf",
    ]);
  });

  it("ignores OS, editor, VCS, and sidecar files", () => {
    const result = plan([
      "S27/.DS_Store",
      "S27/._Kallelse.pdf",
      "S27/Thumbs.db",
      "S27/desktop.ini",
      "S27/~$Kallelse.docx",
      "S27/.~lock.Kallelse.docx#",
      "S27/__MACOSX/._Kallelse.pdf",
      "S27/.git/config",
      "S27/_groups.json",
      "S27/_folder-preserver",
      "S27/Kallelse.pdf",
      "S27/Group/Val.pdf",
    ]);

    expect(result.targets.map(({ relativePath }) => relativePath)).toEqual([
      "S27/Kallelse.pdf",
      "S27/Group/Val.pdf",
    ]);
  });

  it("does not ignore a legitimate dot-prefixed document", () => {
    const result = plan(["S27/.hidden.pdf"]);

    expect(result.targets.map(({ relativePath }) => relativePath)).toEqual([
      "S27/.hidden.pdf",
    ]);
  });

  it("keeps image types aligned after filtering ignored files", () => {
    const result = planBulkUpload({
      type: "meeting",
      year: 2026,
      paths: ["S27/.DS_Store", "S27/scan.JPG"],
      types: ["application/octet-stream", "image/jpeg"],
    });

    expect(result.targets[0]?.key).toBe("public/2026/S27/scan.webp");
  });

  it("recognises ignored paths by segment", () => {
    expect(isIgnoredBulkPath("S27/.DS_Store")).toBe(true);
    expect(isIgnoredBulkPath("S27/._Kallelse.pdf")).toBe(true);
    expect(isIgnoredBulkPath("S27/.git/config")).toBe(true);
    expect(isIgnoredBulkPath("S27/__MACOSX/._x")).toBe(true);
    expect(isIgnoredBulkPath("S27/.hidden.pdf")).toBe(false);
    expect(isIgnoredBulkPath("S27/Kallelse.pdf")).toBe(false);
  });

  it("rejects files without a folder-relative path", () => {
    expect(errorCode([""])).toBe("noRelativePath");
  });

  it("trims meeting and agenda item names", () => {
    const result = plan([" S27 /Val av Caféfunkisar /a.pdf"]);

    expect(result.meeting).toBe("S27");
    expect(result.targets[0]?.group).toBe("Val av Caféfunkisar");
    expect(result.targets[0]?.key).toBe(
      "public/2026/S27/Val av Caféfunkisar/a.pdf",
    );
  });

  it("rejects agenda item folders that are only whitespace", () => {
    expect(errorCode(["S27/   /a.pdf"])).toBe("invalidGroup");
  });

  it("rejects two files that resolve to the same stored path", () => {
    expect(errorCode(["S27/a.pdf", "S27/a.pdf"])).toBe("duplicateFile");
  });

  it("plans webp keys for image uploads", () => {
    const result = planBulkUpload({
      type: "meeting",
      year: 2026,
      paths: ["S27/scan.JPG"],
      types: ["image/jpeg"],
    });

    expect(result.targets[0]?.key).toBe("public/2026/S27/scan.webp");
  });

  it("rejects folders with too many files", () => {
    expect(
      errorCode(
        Array.from(
          { length: MAX_BULK_FILES + 1 },
          (_, index) => `S27/${index}.pdf`,
        ),
      ),
    ).toBe("tooManyFiles");
  });

  it("rejects invalid years and types", () => {
    expect(() =>
      planBulkUpload({ type: "meeting", year: 1900, paths: ["S27/a.pdf"] }),
    ).toThrowError(BulkUploadError);
    expect(() =>
      planBulkUpload({
        type: "requirement" as never,
        year: 2026,
        paths: ["S27/a.pdf"],
      }),
    ).toThrowError(BulkUploadError);
  });
});
