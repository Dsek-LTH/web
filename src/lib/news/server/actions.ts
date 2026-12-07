import { PUBLIC_BUCKETS_FILES } from "$env/static/public";
import { uploadFile } from "$lib/files/uploadFiles";
import { resolveImages } from "$lib/news/cover";
import { createSchema, updateSchema } from "$lib/news/schema";
import authorizedPrismaClient from "$lib/server/authorizedPrisma";
import { redirect } from "sveltekit-flash-message/server";
import { slugWithCount, slugify } from "$lib/utils/slugify";
import * as m from "$paraglide/messages";
import { Prisma } from "@prisma/client";
import { type Action } from "@sveltejs/kit";
import type { AuthUser } from "@zenstackhq/runtime";
import { zod4 } from "sveltekit-superforms/adapters";
import { message, superValidate, fail, setError } from "sveltekit-superforms";
import DOMPurify from "isomorphic-dompurify";
import { canUseAudience } from "$lib/audience/audience";
import {
  isScheduleFailure,
  scheduleExecution,
  type ScheduleSuccess,
} from "$lib/server/scheduleExecution";
import { announceArticle } from "./notifications";
import { env } from "$env/dynamic/private";
import { getDecryptedJWT } from "$lib/server/getDecryptedJWT";

const uploadImage = async (user: AuthUser, image: File, slug: string) => {
  const randomName = (Math.random() + 1).toString(36).substring(2);
  const imageUrl = await uploadFile(
    user,
    image,
    `public/news/${slug}`,
    PUBLIC_BUCKETS_FILES,
    randomName,
    {
      resize: {
        width: 1920,
      },
    },
  );
  return imageUrl;
};

export const createArticle: Action = async (event) => {
  const { request, locals, url } = event;
  const { prisma, user } = locals;
  const form = await superValidate(request, zod4(createSchema), {
    allowFiles: true,
  });
  if (!form.valid) return fail(400, { form });
  if (!canUseAudience(user, form.data.audience))
    return setError(form, "audience", m.audience_errors_notAllowed(), {
      status: 403,
    });
  const {
    author,
    tags,
    headerSv,
    headerEn,
    sendNotification: shouldSendNotification,
    notificationText,
    images,
    coverNewIndex,
    bodySv,
    bodyEn,
    committeeId,
    publishTime,
    ...rest
  } = form.data;
  const existingAuthor = await prisma.author.findFirst({
    where: {
      member: { studentId: user?.studentId },
      mandateId: author.mandateId,
      customId: author.customId,
    },
  });
  let slug = slugify(headerSv);
  // authorized so we actually count all
  const slugCount = await authorizedPrismaClient.article.count({
    where: {
      slug: { startsWith: slug },
    },
  });
  slug = slugWithCount(slug, slugCount);
  const tasks: Array<Promise<string>> = [];
  Array.from(images).forEach((image) => {
    tasks.push(uploadImage(user, image, slug));
  });
  await Promise.resolve();
  // A new article has no existing images, so only the uploads count.
  const resolved = resolveImages({
    existing: [],
    newUrls: await Promise.all(tasks),
    coverNewIndex,
  });
  rest.imageUrls = resolved.imageUrls;
  rest.imageUrl = resolved.imageUrl;

  const result = await prisma.article.create({
    data: {
      slug,
      headerSv: headerSv,
      headerEn: headerEn,
      bodySv: DOMPurify.sanitize(bodySv),
      bodyEn: bodyEn ? DOMPurify.sanitize(bodyEn) : bodyEn,
      ...rest,
      shouldSendNotification,
      notificationText,
      author: {
        connect: existingAuthor
          ? {
              id: existingAuthor.id,
            }
          : undefined,
        create: !existingAuthor
          ? {
              member: {
                connect: { id: author.memberId },
              },
              mandate: author.mandateId
                ? {
                    connect: { id: author.mandateId },
                  }
                : undefined,
              customAuthor: author.customId
                ? {
                    connect: { id: author.customId },
                  }
                : undefined,
            }
          : undefined,
      },
      tags: {
        connect: tags
          .filter((tag) => !!tag)
          .map((tag) => ({
            id: tag.id,
          })),
      },
      committee: committeeId
        ? {
            connect: {
              id: committeeId,
            },
          }
        : undefined,
      publishedAt: publishTime ?? new Date(),
    },
    include: {
      author: true,
    },
  });

  const pubishTimeIsInFuture = publishTime && publishTime > new Date();
  if (pubishTimeIsInFuture && shouldSendNotification) {
    const scheduleResult = await scheduleExecution(
      request,
      `${url.origin}/api/schedule/news`,
      { ...result, tags, notificationText },
      publishTime,
      form,
      m.news_errors_schedulingFailed(),
      m.news_articleScheduled(),
      "/news",
      event,
    );

    if (isScheduleFailure(scheduleResult)) {
      throw redirect(
        `/news/${result.slug}/edit`,
        {
          message: scheduleResult.data.message,
          type: "error",
        },
        event,
      );
    }

    const { redirectFunction, scheduledId } = scheduleResult as ScheduleSuccess;

    await prisma.article.update({
      where: {
        id: result.id,
      },
      data: {
        scheduledId,
      },
    });

    throw redirectFunction();
  }

  // The article exists at this point, so a failed announcement must not look like
  // a failed publish: the author would submit again and create a duplicate.
  const announced =
    !shouldSendNotification ||
    (await announceArticle({ ...result, tags }, notificationText));

  throw redirect(
    pubishTimeIsInFuture ? "/news" : `/news/${result.slug}`,
    announced
      ? { message: m.news_articleCreated(), type: "success" }
      : { message: m.news_errors_notificationFailed(), type: "error" },
    event,
  );
};

export const updateArticle: Action<{ slug: string }> = async (event) => {
  const { request, locals, url } = event;
  const { prisma, user } = locals;
  const form = await superValidate(request, zod4(updateSchema), {
    allowFiles: true,
  });
  if (!form.valid) return fail(400, { form });
  const {
    slug,
    author,
    tags,
    images,
    coverNewIndex,
    bodySv,
    bodyEn,
    committeeId,
    publishTime,
    sendNotification,
    notificationText,
    ...rest
  } = form.data;
  // Done before any upload. A missing article is handled with a 404 further down.
  const currentAudience = await prisma.article.findUnique({
    where: { slug },
    select: { audience: true },
  });
  if (!canUseAudience(user, rest.audience, currentAudience?.audience))
    return setError(form, "audience", m.audience_errors_notAllowed(), {
      status: 403,
    });
  // No scheduled time means publish immediately.
  const publishedAt = publishTime ?? new Date();
  const existingAuthor = await prisma.author.findFirst({
    where: {
      member: { id: author.memberId },
      mandateId: author.mandateId,
      customId: author.customId,
    },
  });

  const tasks: Array<Promise<string>> = [];
  Array.from(images).forEach((image) => {
    tasks.push(uploadImage(user, image, slug));
  });

  await Promise.resolve();
  const resolved = resolveImages({
    existing: rest.imageUrls ?? [],
    newUrls: await Promise.all(tasks),
    coverUrl: rest.imageUrl,
    coverNewIndex,
  });
  rest.imageUrls = resolved.imageUrls;
  rest.imageUrl = resolved.imageUrl;

  let announced = true;
  try {
    const existingArticle = await prisma.article.findUnique({
      where: { slug },
      select: { scheduledId: true, publishedAt: true },
    });

    const updatedArticle = await prisma.article.update({
      where: {
        slug: slug,
      },
      data: {
        bodySv: DOMPurify.sanitize(bodySv),
        bodyEn: bodyEn ? DOMPurify.sanitize(bodyEn) : bodyEn,
        publishedAt,
        shouldSendNotification: sendNotification,
        notificationText: notificationText,
        ...rest,
        author: {
          connect: existingAuthor
            ? {
                id: existingAuthor.id,
              }
            : undefined,
          create: !existingAuthor
            ? {
                member: {
                  connect: {
                    studentId: author.member.studentId as string | undefined,
                  },
                },
                mandate: author.mandateId
                  ? {
                      connect: {
                        member: { studentId: author.member.studentId },
                        id: author.mandateId,
                      },
                    }
                  : undefined,
                customAuthor: author.customId
                  ? {
                      connect: { id: author.customId },
                    }
                  : undefined,
              }
            : undefined,
        },
        committee: committeeId
          ? {
              connect: {
                id: committeeId,
              },
            }
          : undefined,
        tags: {
          set: tags.map(({ id }) => ({ id })),
        },
        updatedAt: new Date(),
      },
      include: {
        author: true,
        tags: true,
      },
    });

    const now = new Date();
    const wasAlreadyLive =
      existingArticle?.publishedAt != null &&
      existingArticle?.publishedAt <= now;
    // Only an article that isn't live yet can be announced, so editing an
    // already published article never notifies anyone again.
    const canAnnounce = sendNotification && !wasAlreadyLive;
    const shouldSchedule = canAnnounce && publishedAt > now;
    const shouldSendNow = canAnnounce && publishedAt <= now;

    const hadPendingTask =
      existingArticle?.scheduledId != null &&
      existingArticle.publishedAt != null &&
      existingArticle.publishedAt > new Date();

    const notificationPayload = {
      ...updatedArticle,
      tags,
      notificationText,
    };

    if (shouldSchedule || hadPendingTask) {
      if (shouldSchedule && !hadPendingTask) {
        const scheduleResult = await scheduleExecution(
          request,
          `${url.origin}/api/schedule/news`,
          notificationPayload,
          publishedAt,
          form,
          m.news_errors_schedulingFailed(),
          m.news_articleScheduled(),
          `/news/${slug}`,
          event,
        );

        if (isScheduleFailure(scheduleResult)) {
          throw redirect(
            `/news/${slug}/edit`,
            {
              message: scheduleResult.data.message,
              type: "error",
            },
            event,
          );
        }

        await prisma.article.update({
          where: { slug: slug },
          data: {
            scheduledId: (scheduleResult as ScheduleSuccess).scheduledId,
          },
        });
      } else if (hadPendingTask) {
        const jwt = await getDecryptedJWT(request);
        let ok = false;
        try {
          if (shouldSchedule) {
            ok = (
              await fetch(env.SCHEDULER_ENDPOINT, {
                method: "PATCH",
                body: JSON.stringify({
                  scheduledTaskID: parseInt(existingArticle!.scheduledId!),
                  body: JSON.stringify(notificationPayload),
                  runTimestamp: publishedAt,
                }),
                headers: {
                  "Content-Type": "application/json",
                  Authorization: `Bearer ${jwt?.["id_token"]}`,
                  "X-Scheduler-Secret": env.SCHEDULER_PASSWORD,
                },
              })
            ).ok;
          } else {
            ok = (
              await fetch(
                `${env.SCHEDULER_ENDPOINT}?scheduledTaskID=${existingArticle!.scheduledId}`,
                {
                  method: "DELETE",
                  headers: {
                    "Content-Type": "application/json",
                    Authorization: `Bearer ${jwt?.["id_token"]}`,
                    "X-Scheduler-Secret": env.SCHEDULER_PASSWORD,
                  },
                },
              )
            ).ok;
          }
        } catch (error) {
          // Publishing early announces below regardless, so it can't be blocked here
          if (shouldSendNow) {
            console.error(`Failed to cancel task for article ${slug}:`, error);
          } else {
            throw redirect(
              `/news/${slug}/edit`,
              {
                message: `${m.news_errors_schedulingFailed()}: ${
                  error instanceof Error ? error.message : String(error)
                }`,
                type: "error",
              },
              event,
            );
          }
        }

        if (!ok && shouldSendNow) {
          console.error(`Failed to cancel task for article ${slug}`);
        } else if (!ok) {
          throw redirect(
            `/news/${slug}/edit`,
            {
              message: m.news_errors_schedulingFailed(),
              type: "error",
            },
            event,
          );
        }

        if (!shouldSchedule) {
          await prisma.article.update({
            where: { slug: slug },
            data: { scheduledId: null },
          });
        }
      }
    }

    if (shouldSendNow) {
      announced = await announceArticle(
        { ...updatedArticle, tags },
        notificationText,
      );
    }
  } catch (e) {
    if (e instanceof Prisma.PrismaClientKnownRequestError) {
      return message(
        form,
        {
          message: m.news_errors_articleNotFound(),
          type: "error",
        },
        { status: 400 },
      );
    }
    throw e;
  }

  throw redirect(
    `/news/${publishedAt < new Date() ? event.params.slug : ""}`,
    announced
      ? { message: m.news_articleUpdated(), type: "success" }
      : { message: m.news_errors_notificationFailed(), type: "error" },
    event,
  );
};
