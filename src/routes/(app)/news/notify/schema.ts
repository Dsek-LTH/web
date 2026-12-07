import { z } from "zod";
import * as m from "$paraglide/messages";

const linkSchema = z
  .string()
  .max(255)
  .default("")
  .refine(
    (link) =>
      link === "" ||
      (link.startsWith("/") && !link.startsWith("//")) ||
      /^https?:\/\//.test(link),
    { error: () => m.news_notify_invalidLink() },
  );

export const announcementSchema = z
  .object({
    title: z.string().min(1).max(255),
    message: z.string().max(255).default(""),
    link: linkSchema,
    audience: z.enum(["all", "tags"]).default("all"),
    tagIds: z.array(z.string().uuid()).default([]),
  })
  .superRefine((data, ctx) => {
    if (data.audience === "tags" && data.tagIds.length === 0) {
      ctx.addIssue({
        code: "custom",
        message: m.news_notify_selectTags(),
        path: ["tagIds"],
      });
    }
  });
export type AnnouncementSchema = z.infer<typeof announcementSchema>;
