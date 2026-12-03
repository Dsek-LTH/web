import { Prisma } from "@prisma/client";
import { describe, expect, it, vi } from "vitest";
import { actions } from "./+page.server";

const TAG_ID = "00000000-0000-4000-8000-000000000001";
const authorizedUser = {
  studentId: "ab1234cd-s",
  policies: ["tags:delete"],
};

const deleteTag = async (
  id: string,
  remove = vi.fn(),
  user: unknown = authorizedUser,
) => {
  const body = new FormData();
  body.set("id", id);
  return actions["delete"]!({
    request: new Request("http://localhost/news/tags?/delete", {
      method: "POST",
      body,
    }),
    locals: { user, prisma: { tag: { delete: remove } } },
  } as never);
};

const messageType = (result: unknown) => {
  const data = result as {
    form?: { message?: { type?: string } };
    data?: { form?: { message?: { type?: string } } };
  };
  return (data.data?.form ?? data.form)?.message?.type;
};

describe("news tags delete", () => {
  it("deletes the tag", async () => {
    const remove = vi.fn().mockResolvedValue({});

    const result = await deleteTag(TAG_ID, remove);

    expect(remove).toHaveBeenCalledWith({ where: { id: TAG_ID } });
    expect(messageType(result)).toBe("success");
  });

  it("rejects an invalid id before touching the database", async () => {
    const remove = vi.fn();

    const result = await deleteTag("not-a-uuid", remove);

    expect(result).toMatchObject({ status: 400 });
    expect(remove).not.toHaveBeenCalled();
  });

  it("refuses without the tags:delete permission", async () => {
    const remove = vi.fn();

    await expect(
      deleteTag(TAG_ID, remove, { policies: [] }),
    ).rejects.toMatchObject({ status: 403 });
    expect(remove).not.toHaveBeenCalled();
  });

  it("reports a tag that no longer exists", async () => {
    const remove = vi.fn().mockRejectedValue(
      new Prisma.PrismaClientKnownRequestError("Tag not found", {
        code: "P2025",
        clientVersion: "test",
      }),
    );

    const result = await deleteTag(TAG_ID, remove);

    expect(messageType(result)).toBe("error");
  });
});
