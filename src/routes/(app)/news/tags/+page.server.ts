import apiNames from "$lib/utils/apiNames";
import { Prisma } from "@prisma/client";
import { fail } from "@sveltejs/kit";
import {
  message,
  superValidate,
  type Infer,
} from "sveltekit-superforms/server";
import { zod4 } from "sveltekit-superforms/adapters";
import { z } from "zod";
import type { Actions, PageServerLoad } from "./$types";
import { authorize, isAuthorized } from "$lib/utils/authorization";
import authorizedPrismaClient from "$lib/server/authorizedPrisma";
import * as m from "$paraglide/messages";

export const load: PageServerLoad = async ({ locals }) => {
  const { prisma, user } = locals;
  authorize(apiNames.TAGS.READ, user);

  const tags = await prisma.tag.findMany({ orderBy: { nameSv: "asc" } });
  // Count uses with the unrestricted client, otherwise the counts are
  // filtered by the reader's news/event permissions.
  const counts = await authorizedPrismaClient.tag.findMany({
    where: { id: { in: tags.map((tag) => tag.id) } },
    select: {
      id: true,
      _count: {
        select: {
          articles: true,
          events: true,
        },
      },
    },
  });
  const countById = new Map(
    counts.map(({ id, _count }) => [id, _count] as const),
  );
  const createForm = await superValidate(zod4(createSchema));
  const updateForm = await superValidate(zod4(updateSchema));
  const deleteForm = await superValidate(zod4(deleteSchema));
  return {
    tags: tags.map((tag) => ({
      ...tag,
      _count: countById.get(tag.id) ?? { articles: 0, events: 0 },
    })),
    createForm,
    updateForm,
    deleteForm,
    canDelete: isAuthorized(apiNames.TAGS.DELETE, user),
  };
};

const createSchema = z.object({
  nameSv: z.string().default(""),
});
export type CreateSchema = Infer<typeof createSchema>;

const updateSchema = z.object({
  id: z.string().uuid(),
  nameSv: z.string().optional(),
  nameEn: z.string().nullable().optional(),
  color: z.string().optional(),
});
export type UpdateSchema = Infer<typeof updateSchema>;

const deleteSchema = z.object({
  id: z.string().uuid(),
});

export const actions: Actions = {
  create: async ({ request, locals }) => {
    const { prisma } = locals;
    const form = await superValidate(request, zod4(createSchema));
    if (!form.valid) return fail(400, { form });
    await prisma.tag.create({
      data: {
        nameSv: form.data.nameSv,
      },
    });
    return message(form, {
      message: m.news_tags_tagCreated(),
      type: "success",
    });
  },
  update: async ({ request, locals }) => {
    const { prisma } = locals;
    const form = await superValidate(request, zod4(updateSchema));
    if (!form.valid) return fail(400, { form });
    const { id, ...data } = form.data;
    try {
      await prisma.tag.update({
        where: {
          id,
        },
        data,
      });
    } catch (error) {
      if (error instanceof Prisma.PrismaClientKnownRequestError) {
        return message(
          form,
          {
            message: m.news_errors_tagNotFound(),
            type: "error",
          },
          { status: 400 },
        );
      }
      throw error;
    }
    return message(form, {
      message: m.news_tags_tagUpdated(),
      type: "success",
    });
  },
  delete: async ({ request, locals }) => {
    const { prisma, user } = locals;
    authorize(apiNames.TAGS.DELETE, user);
    const form = await superValidate(request, zod4(deleteSchema));
    if (!form.valid) return fail(400, { form });
    try {
      await prisma.tag.delete({
        where: {
          id: form.data.id,
        },
      });
    } catch (error) {
      if (error instanceof Prisma.PrismaClientKnownRequestError) {
        return message(
          form,
          {
            message: m.news_errors_tagNotFound(),
            type: "error",
          },
          { status: 400 },
        );
      }
      throw error;
    }
    return message(form, {
      message: m.news_tags_tagDeleted(),
      type: "success",
    });
  },
};
