import { selectableAudiences } from "$lib/audience/audience";
import apiNames from "$lib/utils/apiNames";
import { authorize, isAuthorized } from "$lib/utils/authorization";
import * as m from "$paraglide/messages";
import { error } from "@sveltejs/kit";
import { redirect } from "sveltekit-flash-message/server";
import { zod4 } from "sveltekit-superforms/adapters";
import { superValidate } from "sveltekit-superforms/server";
import { getArticleAuthorOptions } from "$lib/news/getArticles";
import type { Actions, PageServerLoad } from "./$types";
import { updateArticle } from "$lib/news/server/actions";
import { updateSchema } from "$lib/news/schema";
import { getAllTags } from "$lib/news/tags";
import { getCommitteeOptions } from "$lib/news/committees";

export const load: PageServerLoad = async ({ locals, params }) => {
  const { prisma, user } = locals;

  const [allTags, article, committees] = await Promise.all([
    getAllTags(prisma, true),
    prisma.article.findUnique({
      where: {
        slug: params.slug,
      },
      include: {
        author: {
          include: {
            member: true,
            mandate: {
              include: {
                position: true,
              },
            },
            customAuthor: true,
          },
        },
        tags: true,
      },
    }),
    getCommitteeOptions(prisma),
  ]);

  if (article?.author.id !== undefined) article.author.id = "";
  if (!article) throw error(404, m.news_errors_articleNotFound());
  if (article.author.memberId !== user.memberId)
    authorize(apiNames.NEWS.UPDATE, user);
  const now = new Date();
  const memberWithMandtes = await prisma.member.findUnique({
    where: {
      id: article?.author.memberId,
    },
    include: {
      mandates: {
        where: {
          OR: [
            { endDate: { gte: now } },
            ...(article.author.mandateId
              ? [{ id: article.author.mandateId }]
              : []),
          ],
        },
        include: {
          position: true,
        },
      },
    },
  });

  if (!memberWithMandtes)
    throw error(500, m.news_errors_authorMemberNotFound());
  const authorOptions = await getArticleAuthorOptions(
    prisma,
    memberWithMandtes,
  );

  const canDelete = isAuthorized(apiNames.NEWS.DELETE, user);

  return {
    allTags,
    authorOptions,
    form: await superValidate(
      {
        ...article,
        publishTime: article.publishedAt,
        sendNotification: article.shouldSendNotification ?? false,
      },
      zod4(updateSchema),
    ),
    committees,
    audiences: selectableAudiences(user, article.audience),
    canDelete,
    slug: article.slug,
    createdAt: article.createdAt,
    now,
  };
};

export const actions: Actions = {
  update: updateArticle,
  removeArticle: async (event) => {
    const { locals, params } = event;
    const { prisma, user } = locals;
    authorize(apiNames.NEWS.DELETE, user);

    const existingArticle = await prisma.article.findUnique({
      where: {
        slug: params.slug,
      },
    });

    if (!existingArticle) return error(404, m.news_errors_articleNotFound());

    await prisma.article.update({
      where: {
        slug: params.slug,
      },
      data: {
        removedAt: new Date(),
      },
    });

    throw redirect(
      "/news",
      {
        message: m.news_articleDeleted(),
        type: "success",
      },
      event,
    );
  },
};
