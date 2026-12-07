import { BASIC_ARTICLE_FILTER } from "$lib/news/articles";

export const load = async ({ locals }) => {
  const { prisma, user } = locals;
  const articles = await prisma.article.findMany({
    where: BASIC_ARTICLE_FILTER("nollning", user),
    orderBy: {
      publishedAt: "desc",
    },
    include: {
      author: {
        include: {
          member: true,
          customAuthor: true,
          mandate: {
            include: {
              position: true,
            },
          },
        },
      },
    },
  });
  return {
    messages: articles,
  };
};
