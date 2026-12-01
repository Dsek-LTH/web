import { describe, expect, it } from "vitest";
import { announcementSchema } from "./schema";

const valid = { title: "Puben", message: "Öppen nu", link: "/events/pub" };

describe("announcementSchema", () => {
  it("accepts an internal path", () => {
    expect(announcementSchema.safeParse(valid).success).toBe(true);
  });

  it("accepts an https link", () => {
    expect(
      announcementSchema.safeParse({ ...valid, link: "https://dsek.se" })
        .success,
    ).toBe(true);
  });

  it("accepts a title-only notification", () => {
    const result = announcementSchema.safeParse({ title: "Puben" });
    expect(result.success).toBe(true);
    if (result.success) {
      expect(result.data).toEqual({ title: "Puben", message: "", link: "" });
    }
  });

  it("rejects javascript and protocol-relative links", () => {
    expect(
      announcementSchema.safeParse({ ...valid, link: "javascript:alert(1)" })
        .success,
    ).toBe(false);
    expect(
      announcementSchema.safeParse({ ...valid, link: "//example.com" }).success,
    ).toBe(false);
  });

  it("rejects an empty title and overlong fields", () => {
    expect(announcementSchema.safeParse({ ...valid, title: "" }).success).toBe(
      false,
    );
    expect(
      announcementSchema.safeParse({ ...valid, message: "x".repeat(256) })
        .success,
    ).toBe(false);
    expect(
      announcementSchema.safeParse({
        ...valid,
        link: `/${"x".repeat(255)}`,
      }).success,
    ).toBe(false);
  });
});
