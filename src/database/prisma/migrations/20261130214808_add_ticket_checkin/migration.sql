-- AlterTable
ALTER TABLE "ticket_queue_entry" ADD COLUMN     "checked_in_at" TIMESTAMPTZ(6),
ADD COLUMN     "checked_in_by" TEXT;
