import { beforeEach, expect, test, vi } from "vitest";
import { type MockProxy, mockDeep } from "vitest-mock-extended";
import { GET } from "./+server";
import mockedPrisma from "$lib/server/__mocks__/authorizedPrisma";
import type { DoorAccessPolicy } from "@prisma/client";

vi.mock("lib/server/authorizedPrisma");

type RequestEvent = Parameters<typeof GET>[0];
let mockEvent: MockProxy<RequestEvent>;

beforeEach(() => {
  vi.restoreAllMocks();
  mockEvent = mockDeep<RequestEvent>({
    fallbackMockImplementation: () => [],
  });
  mockEvent.params.door = "idet";
});

test("door access list throws error", async () => {
  await expect(GET(mockEvent)).rejects.toMatchObject({
    status: 503,
  });
});

const mockedDoorAccessPolicy = [
  {
    role: "dsek",
    studentId: "notBanned",
    isBan: false,
  },
  {
    role: "dsek",
    studentId: "isBanned",
    isBan: true,
  },
];

test("door access list does not contain banned students", async () => {
  mockedPrisma.doorAccessPolicy.findMany.mockResolvedValue(
    mockedDoorAccessPolicy as DoorAccessPolicy[],
  );
  mockedPrisma.position.findMany.mockResolvedValue([]);
  mockedPrisma.mandate.findMany.mockResolvedValue([]);

  const response = await GET(mockEvent);
  const body = await response.text();
  const studentIds = body.split("\n");

  expect(studentIds).not.toContain("banned");
  expect(studentIds).toContain("notBanned");
});
