import { describe, expect, it } from "vitest";
import {
  DEFAULT_SUBSCRIPTION_SETTINGS,
  NOLLA_DEFAULT_SUBSCRIPTION_SETTINGS,
  NotificationSettingType,
  NotificationType,
  SHOULD_MERGE_NOTIFICATIONS,
  SUBSCRIPTION_SETTINGS_MAP,
} from "./types";

describe("announcement notifications", () => {
  it("map to the announcement setting", () => {
    expect(
      SUBSCRIPTION_SETTINGS_MAP[NotificationSettingType.ANNOUNCEMENT],
    ).toEqual([NotificationType.ANNOUNCEMENT]);
  });

  it("are not merged", () => {
    expect(SHOULD_MERGE_NOTIFICATIONS[NotificationType.ANNOUNCEMENT]).toBe(
      false,
    );
  });

  it("are enabled with push for new members", () => {
    for (const defaults of [
      DEFAULT_SUBSCRIPTION_SETTINGS,
      NOLLA_DEFAULT_SUBSCRIPTION_SETTINGS,
    ]) {
      expect(defaults).toContainEqual({
        type: NotificationSettingType.ANNOUNCEMENT,
        pushNotification: true,
      });
    }
  });
});
