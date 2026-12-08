import { describe, expect, it } from "vitest";
import { MINIO_BASE_URL, getBucketUrl } from "./client";

describe("getBucketUrl", () => {
  it("encodes reserved and unicode characters in object keys", () => {
    expect(getBucketUrl("documents", "public/2026/S27/Vad? Varför#1.pdf")).toBe(
      `${MINIO_BASE_URL}documents/public/2026/S27/Vad%3F%20Varf%C3%B6r%231.pdf`,
    );
  });

  it("keeps path separators", () => {
    expect(getBucketUrl("documents", "public/2026/S27/file.pdf")).toBe(
      `${MINIO_BASE_URL}documents/public/2026/S27/file.pdf`,
    );
  });
});
