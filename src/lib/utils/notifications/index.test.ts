import { beforeEach, describe, expect, it, vi } from "vitest";
import { NotificationType } from "./types";
import mockedPrisma from "$lib/server/__mocks__/authorizedPrisma";

const { mockSendPush } = vi.hoisted(() => ({ mockSendPush: vi.fn() }));

vi.mock("lib/server/authorizedPrisma");
vi.mock("$lib/utils/notifications/push", () => ({
  default: mockSendPush,
}));

import sendNotification from "./index";

describe("sendNotification", () => {
  beforeEach(() => {
    mockSendPush.mockReset();
  });

  it("sends to all members when sendToAll is true", async () => {
    mockedPrisma.member.findMany.mockResolvedValue([
      {
        id: "member-1",
        subscriptionSettings: [{ pushNotification: false }],
      },
    ] as never);
    mockedPrisma.notification.createMany.mockResolvedValue({ count: 1 });
    mockedPrisma.expoToken.findMany.mockResolvedValue([]);

    await sendNotification({
      title: "Puben öppen nu",
      message: "Kom till iDét",
      link: "/events/pub",
      type: NotificationType.ANNOUNCEMENT,
      sendToAll: true,
    });

    expect(mockedPrisma.member.findMany).toHaveBeenCalled();
    expect(mockedPrisma.notification.createMany).toHaveBeenCalledWith({
      data: [
        {
          title: "Puben öppen nu",
          message: "Kom till iDét",
          type: NotificationType.ANNOUNCEMENT,
          link: "/events/pub",
          memberId: "member-1",
          fromAuthorId: undefined,
        },
      ],
    });
  });

  it("only sends to members subscribed to the selected tags", async () => {
    mockedPrisma.member.findMany.mockResolvedValue([
      {
        id: "member-1",
        subscriptionSettings: [{ pushNotification: false }],
      },
    ] as never);
    mockedPrisma.notification.createMany.mockResolvedValue({ count: 1 });
    mockedPrisma.expoToken.findMany.mockResolvedValue([]);

    await sendNotification({
      title: "Puben öppen nu",
      message: "Kom till iDét",
      link: "/events/pub",
      type: NotificationType.ANNOUNCEMENT,
      tagIds: ["tag-1"],
    });

    expect(mockedPrisma.member.findMany).toHaveBeenCalledWith(
      expect.objectContaining({
        where: expect.objectContaining({
          subscribedTags: { some: { id: { in: ["tag-1"] } } },
        }),
      }),
    );
  });

  it("does not send when memberIds is empty and sendToAll is false", async () => {
    await sendNotification({
      title: "No",
      message: "No",
      link: "/",
      type: NotificationType.ANNOUNCEMENT,
    });

    expect(mockedPrisma.member.findMany).not.toHaveBeenCalled();
  });
});
