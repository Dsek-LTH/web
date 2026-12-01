import { describe, expect, it, vi } from "vitest";
import mockedPrisma from "$lib/server/__mocks__/authorizedPrisma";

vi.mock("lib/server/authorizedPrisma");

import { getAnnouncementAudienceCounts } from "./announcements";

describe("getAnnouncementAudienceCounts", () => {
  it("counts tag subscribers with and without push tokens", async () => {
    mockedPrisma.member.count
      .mockResolvedValueOnce(12)
      .mockResolvedValueOnce(7);

    const counts = await getAnnouncementAudienceCounts(["tag-1"]);

    expect(counts).toEqual({ recipientCount: 12, pushCount: 7 });
    expect(mockedPrisma.member.count).toHaveBeenNthCalledWith(
      1,
      expect.objectContaining({
        where: expect.objectContaining({
          subscribedTags: { some: { id: { in: ["tag-1"] } } },
        }),
      }),
    );
    expect(mockedPrisma.member.count).toHaveBeenNthCalledWith(
      2,
      expect.objectContaining({
        where: expect.objectContaining({
          tokens: { some: {} },
        }),
      }),
    );
  });
});
