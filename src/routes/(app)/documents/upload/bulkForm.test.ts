import { describe, expect, it } from "vitest";
import { BulkUploadError } from "./bulkUpload";
import { parseBulkForm } from "./bulkForm";

const formData = (paths: string[], files: File[]) => {
  const data = new FormData();
  data.set("type", "meeting");
  data.set("year", "2026");
  data.set("paths", JSON.stringify(paths));
  for (const file of files) data.append("files", file);
  return data;
};

describe("parseBulkForm", () => {
  it("pairs each file with its target path in order", () => {
    const files = [
      new File(["a"], "a.pdf", { type: "application/pdf" }),
      new File(["b"], "b.pdf", { type: "application/pdf" }),
    ];

    const parsed = parseBulkForm(
      formData(["S27/group/a.pdf", "S27/b.pdf"], files),
    );

    expect(
      parsed.entries.map(({ target, file }) => [
        target.relativePath,
        file.name,
      ]),
    ).toEqual([
      ["S27/group/a.pdf", "a.pdf"],
      ["S27/b.pdf", "b.pdf"],
    ]);
  });

  it("uses the actual file type when planning image keys", () => {
    const parsed = parseBulkForm(
      formData(
        ["S27/scan.JPG"],
        [new File(["x"], "scan.JPG", { type: "image/jpeg" })],
      ),
    );

    expect(parsed.plan.targets[0]?.key).toBe("public/2026/S27/scan.webp");
  });

  it("ignores system files and keeps file/path pairing", () => {
    const parsed = parseBulkForm(
      formData(
        ["S27/.DS_Store", "S27/a.pdf", "S27/__MACOSX/._x"],
        [
          new File(["x"], ".DS_Store"),
          new File(["a"], "a.pdf", { type: "application/pdf" }),
          new File(["x"], "._x"),
        ],
      ),
    );

    expect(
      parsed.entries.map(({ target, file }) => [
        target.relativePath,
        file.name,
      ]),
    ).toEqual([["S27/a.pdf", "a.pdf"]]);
  });

  it("rejects a form with only ignored files", () => {
    expect(() =>
      parseBulkForm(
        formData(["S27/.DS_Store"], [new File(["x"], ".DS_Store")]),
      ),
    ).toThrowError(BulkUploadError);
  });

  it("rejects a file and path count mismatch", () => {
    expect(() =>
      parseBulkForm(
        formData(
          ["S27/a.pdf", "S27/b.pdf"],
          [new File(["a"], "a.pdf", { type: "application/pdf" })],
        ),
      ),
    ).toThrowError(BulkUploadError);
  });
});
