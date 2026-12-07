import { getEvents } from "$lib/events/getEvents";
import type { PageServerLoad } from "./$types";

export const load: PageServerLoad = async ({ locals }) => {
  const { prisma, user } = locals;
  const [events] = await getEvents(prisma, user);
  return {
    events,
  };
};
