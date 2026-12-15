import { describe, expect, it } from "vitest";
import { getBirthdayWishSentMessage } from "./birthdayWish";

describe("getBirthdayWishSentMessage", () => {
  it("varies the confirmation message", () => {
    const messages = new Set(
      [0, 0.15, 0.25, 0.35, 0.45, 0.55, 0.65, 0.75, 0.85, 0.95].map((r) =>
        getBirthdayWishSentMessage(() => r),
      ),
    );
    expect(messages.size).toBe(10);
  });

  it("handles the edges of the random range", () => {
    expect(getBirthdayWishSentMessage(() => 0)).toBeTruthy();
    expect(getBirthdayWishSentMessage(() => 0.9999999)).toBeTruthy();
    expect(getBirthdayWishSentMessage(() => 1)).toBeTruthy();
  });
});
