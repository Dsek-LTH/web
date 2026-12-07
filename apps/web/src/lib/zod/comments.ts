import type { Infer } from "sveltekit-superforms";
import { z } from "zod";

// Instant feedback for the comment form only; Go's
// internal/comments.Normalize makes the same check and decides.
export const commentSchema = z.object({
  content: z.string().trim().min(1).max(255),
});
export type CommentSchema = Infer<typeof commentSchema>;

export const removeCommentSchema = z.object({
  commentId: z.string(),
});
export type RemoveCommentSchema = Infer<typeof removeCommentSchema>;
