import { describe, expect, it } from "vitest";
import { prepareNameForFilesystem } from "./utils";

describe("prepareNameForFilesystem", () => {
  it("keeps Swedish and other unicode characters", () => {
    expect(
      prepareNameForFilesystem("Föredragningslista över åäö", "x.pdf"),
    ).toBe("Föredragningslista över åäö.pdf");
    expect(prepareNameForFilesystem("Café", "x.pdf")).toBe("Café.pdf");
  });

  it("keeps spaces and dots in the name", () => {
    expect(prepareNameForFilesystem("Protokoll v1.2", "x.pdf")).toBe(
      "Protokoll v1.2.pdf",
    );
  });

  it("removes path separators and control characters", () => {
    expect(prepareNameForFilesystem("foo/bar\\baz", "x.pdf")).toBe(
      "foobarbaz.pdf",
    );
    expect(prepareNameForFilesystem("foo\u0000bar", "x.pdf")).toBe(
      "foobar.pdf",
    );
    expect(prepareNameForFilesystem("foo\u202ebar", "x.pdf")).toBe(
      "foobar.pdf",
    );
    expect(prepareNameForFilesystem("foo\u2066bar", "x.pdf")).toBe(
      "foobar.pdf",
    );
  });

  it("never produces a traversal segment", () => {
    expect(prepareNameForFilesystem("..", "x.pdf")).toBe("_.pdf");
  });

  it("trims surrounding whitespace", () => {
    expect(prepareNameForFilesystem("  Motion  ", "x.pdf")).toBe("Motion.pdf");
  });

  it("uses the explicit extension when given", () => {
    expect(prepareNameForFilesystem("bild", "x.jpg", "webp")).toBe("bild.webp");
  });
});
