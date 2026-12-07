import { AUDIENCE_VALUES } from "$lib/audience/audience";
import { isFileImage } from "$lib/files/utils";
import { authorSchema, tagSchema } from "$lib/zod/schemas";
import type { Infer } from "sveltekit-superforms";
import { z } from "zod";
import { getYoutubeVideoId } from "$lib/utils/youtube";

export const articleSchema = z.object({
  slug: z.string(),
  headerSv: z.string().min(1, "Title cannot be empty"),
  headerEn: z.string().nullable(),
  bodySv: z.string().default(""),
  bodyEn: z.string().nullable(),
  author: authorSchema,
  tags: z
    .array(
      tagSchema.pick({
        id: true,
      }),
    )
    .default([]),
  imageUrls: z.string().array().optional(),
  imageUrl: z.string().optional().nullable(),
  // Index into `images` when the cover is one of the newly picked files, which
  // have no URL yet. Otherwise `imageUrl` names the cover.
  coverNewIndex: z.number().int().min(0).optional().nullable(),
  youtubeUrl: z
    .string()
    .optional()
    .nullable()
    .refine((value) => !value || getYoutubeVideoId(value) !== null, {
      message: "Invalid YouTube URL",
    }),
  publishTime: z.date().optional().nullable(),
  // https://github.com/colinhacks/zod/pull/3118
  images: z
    .instanceof(File, { message: "Please upload a file." })
    .refine((file) => !file || isFileImage(file), {
      message: "Måste vara en bild",
    })
    .array()
    .default([]),
  committeeId: z.uuid().nullable(),
  /** Who the article is listed for. Whether the user may pick it is checked in the action. */
  audience: z.enum(AUDIENCE_VALUES).default("PUBLIC"),
  notificationText: z.string().max(255).optional().nullable(),
  sendNotification: z.boolean(),
});
export type ArticleSchema = Infer<typeof articleSchema>;

export const createSchema = articleSchema
  .omit({
    slug: true,
  })
  .refine((data) => data.sendNotification === false || data.tags.length > 0, {
    message:
      "Tags cannot be empty if you want to send a notification. No notifications will be sent",
    path: ["tags"],
  });

export const updateSchema = articleSchema.refine(
  (data) => data.sendNotification === false || data.tags.length > 0,
  {
    message:
      "Tags cannot be empty if you want to send a notification. No notifications will be sent",
    path: ["tags"],
  },
);
