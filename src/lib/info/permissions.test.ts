import type { AuthUser } from "@zenstackhq/runtime";
import { describe, expect, it } from "vitest";
import { canUpdateInfoPage } from "./permissions";

// No studentId, so the dev-mode shortcut in isAuthorized doesn't apply.
const userWith = (...policies: string[]) => ({ policies }) as AuthUser;

describe("canUpdateInfoPage", () => {
  it("allows the global update permission on any page", () => {
    expect(canUpdateInfoPage(userWith("info:page:update"), "for-foretag")).toBe(
      true,
    );
  });

  it("allows the permission for that page", () => {
    expect(
      canUpdateInfoPage(
        userWith("info:page:for-foretag:update"),
        "for-foretag",
      ),
    ).toBe(true);
  });

  it("rejects the permission for another page", () => {
    expect(
      canUpdateInfoPage(userWith("info:page:contact:update"), "for-foretag"),
    ).toBe(false);
  });

  it("rejects other actions and signed out users", () => {
    expect(
      canUpdateInfoPage(
        userWith("info:page:for-foretag:delete"),
        "for-foretag",
      ),
    ).toBe(false);
    expect(canUpdateInfoPage(undefined, "for-foretag")).toBe(false);
  });
});
