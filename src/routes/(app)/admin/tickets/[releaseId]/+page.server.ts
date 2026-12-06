import { loadRoster } from "./loadRoster";
import { authorize } from "$lib/utils/authorization";
import apiNames from "$lib/utils/apiNames";
import { fail } from "@sveltejs/kit";
import {
  checkInTicketEntry,
  undoCheckInTicketEntry,
  TicketServiceError,
} from "$lib/server/ticketService";

export const load = async ({ params, locals, request }) => {
  const { user, prisma } = locals;
  return loadRoster(prisma, user, request, params.releaseId);
};

const handleAction = async (
  action: (
    req: Request,
    releaseId: string,
    memberId: string,
  ) => Promise<unknown>,
  request: Request,
  releaseId: string,
) => {
  const memberId = (await request.formData()).get("memberId");
  if (typeof memberId !== "string" || !memberId) {
    return fail(400, { message: "Missing memberId" });
  }

  try {
    await action(request, releaseId, memberId);
  } catch (err) {
    if (err instanceof TicketServiceError) {
      return fail(err.status, { message: err.message });
    }
    return fail(500, {
      message: err instanceof Error ? err.message : String(err),
    });
  }
  return { success: true };
};

// Both actions are idempotent on the ticket-service side, so a double tap or
// two staff members checking in the same person at once is not an error.
export const actions = {
  checkIn: async ({ params, locals, request }) => {
    authorize(apiNames.WEBSHOP.MANAGE, locals.user);
    return handleAction(checkInTicketEntry, request, params.releaseId);
  },
  undoCheckIn: async ({ params, locals, request }) => {
    authorize(apiNames.WEBSHOP.MANAGE, locals.user);
    return handleAction(undoCheckInTicketEntry, request, params.releaseId);
  },
};
