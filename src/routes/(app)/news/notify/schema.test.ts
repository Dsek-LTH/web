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
      expect(result.data).toEqual({
        title: "Puben",
        message: "",
        link: "",
        audience: "all",
        tagIds: [],
      });
    }
  });

  it("requires a tag when targeting tag subscribers", () => {
    const result = announcementSchema.safeParse({
      ...valid,
      audience: "tags",
    });
    expect(result.success).toBe(false);
    if (!result.success) {
      expect(result.error.issues[0]?.path).toEqual(["tagIds"]);
    }
  });

  it("accepts UUID tags when targeting tag subscribers", () => {
    expect(
      announcementSchema.safeParse({
        ...valid,
        audience: "tags",
        tagIds: [crypto.randomUUID()],
      }).success,
    ).toBe(true);
  });

  it("rejects non-UUID tags", () => {
    expect(
      announcementSchema.safeParse({
        ...valid,
        audience: "tags",
        tagIds: ["not-a-uuid"],
      }).success,
    ).toBe(false);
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
