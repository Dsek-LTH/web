import { PUBLIC_BUCKETS_FILES } from "$env/static/public";
import { actionType, eventSchema } from "$lib/events/schema";
import { uploadFile } from "$lib/files/uploadFiles";
import authorizedPrismaClient from "$lib/server/authorizedPrisma";
import type { ExtendedPrisma } from "$lib/server/extendedPrisma";
import {
  getIncrementType,
  isRecurringType,
  type RecurringType,
} from "$lib/utils/events";
import { z } from "zod";
import { redirect } from "sveltekit-flash-message/server";
import { slugify, slugWithCount } from "$lib/utils/slugify";
import * as m from "$paraglide/messages";
import { error, type Action } from "@sveltejs/kit";
import type { AuthUser } from "@zenstackhq/runtime";
import { generateOccurrences, retimeOccurrence } from "$lib/events/recurrence";
import type dayjs from "dayjs";
import DOMPurify from "isomorphic-dompurify";
import { fail, setError, superValidate } from "sveltekit-superforms";
import { zod4 } from "sveltekit-superforms/adapters";
import { canUseAudience } from "$lib/audience/audience";

const uploadImage = async (user: AuthUser, image: File, slug: string) => {
  const imageUrl = await uploadFile(
    user,
    image,
    `public/events/${slug}`,
    PUBLIC_BUCKETS_FILES,
    "header",
    {
      resize: {
        width: 1920,
      },
    },
  );
  return imageUrl;
};

/**
 * Looks up the organizing committee. Its Swedish name is also what gets stored
 * in `organizer`, so that everything that only knows about the text (the ICS
 * feed, the API, ...) keeps working.
 */
const resolveCommittee = async (
  prisma: ExtendedPrisma,
  committeeId: string | null,
) => {
  if (!committeeId) return null;
  const committee = await prisma.committee.findUnique({
    where: { id: committeeId },
    select: { id: true, nameSv: true },
  });
  if (!committee) throw error(400, m.events_errors_committeeNotFound());
  return committee;
};

export const createEvent: Action = async (event) => {
  const { request, locals } = event;
  const { prisma, user } = locals;
  const form = await superValidate(request, zod4(eventSchema));
  if (!form.valid) return fail(400, { form });
  if (!canUseAudience(user, form.data.audience))
    return setError(form, "audience", m.audience_errors_notAllowed(), {
      status: 403,
    });
  const {
    tags,
    image,
    recurringType,
    separationCount,
    isRecurring,
    recurringEndDatetime,
    committeeId,
    ...eventData
  } = form.data;
  const committee = await resolveCommittee(prisma, committeeId);
  if (committee) eventData.organizer = committee.nameSv;
  const slug = slugify(form.data.titleSv);
  // has to be authorized to count all slugs
  let slugCount = await authorizedPrismaClient.event.count({
    where: {
      slug: {
        startsWith: slug,
      },
    },
  });

  if (image) eventData.imageUrl = await uploadImage(user, image, slug);

  const tagIds = tags
    .filter((tag) => !!tag)
    .map((tag) => ({
      id: tag.id,
    }));
  // sanitize
  eventData.descriptionSv = DOMPurify.sanitize(eventData.descriptionSv);
  eventData.descriptionEn = eventData.descriptionEn
    ? DOMPurify.sanitize(eventData.descriptionEn)
    : eventData.descriptionEn;

  if (isRecurring) {
    let recurType: RecurringType;
    if (isRecurringType(recurringType)) {
      recurType = recurringType;
    } else {
      throw error(500);
    }
    const recurringEventParent = await prisma.recurringEvent.create({
      data: {
        startDatetime: eventData.startDatetime,
        recurringType: recurType,
        endDatetime: recurringEndDatetime,
        author: {
          connect: {
            studentId: user?.studentId,
          },
        },
        separationCount: separationCount,
      },
    });

    const incrementType: dayjs.ManipulateType = getIncrementType(recurType);
    const events = generateOccurrences(
      { start: form.data.startDatetime, end: form.data.endDatetime },
      form.data.recurringEndDatetime,
      form.data.separationCount + 1,
      incrementType,
    );

    await prisma.$transaction(async (tx) => {
      for (const event of events) {
        await tx.event.create({
          data: {
            ...eventData,
            recurringParentId: recurringEventParent.id,
            committeeId: committee?.id ?? null,
            startDatetime: event.start,
            isDetatched: false,
            authorId: user?.memberId ?? error(500, "No user"),
            endDatetime: event.end,
            slug: slugWithCount(slug, slugCount),
            tags: {
              connect: tagIds,
            },
          },
        });
        slugCount += 1;
      }
    });

    redirect(
      `/events/${slugWithCount(slug, slugCount - events.length)}`, // first one created
      {
        message: "Evenemang skapat",
        type: "success",
      },
      event,
    );
  } else {
    const result = await prisma.event.create({
      data: {
        slug: slugWithCount(slug, slugCount),
        ...eventData,
        author: {
          connect: {
            studentId: user?.studentId,
          },
        },
        committee: committee ? { connect: { id: committee.id } } : undefined,
        tags: {
          connect: tagIds,
        },
      },
    });

    throw redirect(
      `/events/${result.slug}`,
      {
        message: "Evenemang skapat",
        type: "success",
      },
      event,
    );
  }
};

export const updateEvent: Action<{ slug: string }> = async (event) => {
  const { request, locals, params } = event;
  const { user, prisma } = locals;
  const slug = params.slug;
  const form = await superValidate(
    request,
    zod4(eventSchema.and(z.object({ editType: actionType }))),
  );
  if (!form.valid) return fail(400, { form });
  /* eslint-disable-next-line @typescript-eslint/no-unused-vars --
   * To avoid lint complaining about unused vars
   **/
  const { isRecurring, recurringEndDatetime, ...recurringEventData } =
    form.data;

  const {
    /* eslint-disable-next-line @typescript-eslint/no-unused-vars --
     * To avoid lint complaining about unused vars
     **/
    recurringType,
    /* eslint-disable-next-line @typescript-eslint/no-unused-vars --
     * To avoid lint complaining about unused vars
     **/
    separationCount,
    tags,
    image,
    editType,
    committeeId,
    ...eventData
  } = recurringEventData;

  eventData.descriptionSv = DOMPurify.sanitize(eventData.descriptionSv);
  eventData.descriptionEn = eventData.descriptionEn
    ? DOMPurify.sanitize(eventData.descriptionEn)
    : eventData.descriptionEn;
  const committee = await resolveCommittee(prisma, committeeId);
  if (committee) eventData.organizer = committee.nameSv;
  const existingEvent = await prisma.event.findUnique({
    where: {
      slug: slug,
    },
    select: {
      id: true,
      recurringParentId: true,
      startDatetime: true,
      endDatetime: true,
      audience: true,
    },
  });
  if (!existingEvent) {
    throw error(404, m.events_errors_eventNotFound());
  }
  if (!canUseAudience(user, form.data.audience, existingEvent.audience))
    return setError(form, "audience", m.audience_errors_notAllowed(), {
      status: 403,
    });

  if (image) eventData.imageUrl = await uploadImage(user, image, slug);

  if (!isRecurring || editType === "THIS") {
    await prisma.event.update({
      where: {
        id: existingEvent.id,
      },
      data: {
        ...eventData,
        author: undefined,
        committee: committee
          ? { connect: { id: committee.id } }
          : { disconnect: true },
        tags: {
          set: tags.map(({ id }) => ({ id })),
        },
      },
    });
  } else if (editType === "FUTURE" || editType === "ALL") {
    const eventsToBeUpdated = await prisma.event.findMany({
      where: {
        recurringParentId: existingEvent.recurringParentId,
        startDatetime:
          editType === "FUTURE"
            ? { gte: existingEvent.startDatetime }
            : undefined,
      },
    });

    await Promise.all(
      eventsToBeUpdated.map((e) => {
        const {
          startDatetime,
          id,
          /* eslint-disable-next-line @typescript-eslint/no-unused-vars --
           * To avoid lint complaining about unused vars
           **/
          title,
          /* eslint-disable-next-line @typescript-eslint/no-unused-vars --
           * To avoid lint complaining about unused vars
           **/
          description,
          /* eslint-disable-next-line @typescript-eslint/no-unused-vars --
           * To avoid lint complaining about unused vars
           **/
          shortDescription,
          ...oldData
        } = e;

        // Keep each occurrence on its own date, but move it to the new wall-clock times
        const { start: newStartDatetime, end: newEndDatetime } =
          retimeOccurrence(
            { start: startDatetime },
            { start: eventData.startDatetime, end: eventData.endDatetime },
          );

        const newData = {
          ...oldData,
          ...eventData,
          committeeId: committee?.id ?? null,
          startDatetime: newStartDatetime,
          endDatetime: newEndDatetime,
          author: undefined,
          tags: {
            set: tags.map(({ id }) => ({ id })),
          },
        };
        return prisma.event.update({
          where: {
            id: id,
          },
          data: {
            ...newData,
          },
        });
      }),
    );
  }

  throw redirect(
    `/events/${slug}`,
    {
      message: m.events_eventUpdated(),
      type: "success",
    },
    event,
  );
};
