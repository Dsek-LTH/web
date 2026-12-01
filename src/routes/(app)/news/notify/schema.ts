import { z } from "zod";

const linkSchema = z
  .string()
  .max(255)
  .default("")
  .refine(
    (link) =>
      link === "" ||
      (link.startsWith("/") && !link.startsWith("//")) ||
      /^https?:\/\//.test(link),
    "Länken måste vara en intern sökväg eller en http(s)-länk",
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
        message: "Välj minst en tagg",
        path: ["tagIds"],
      });
    }
  });
export type AnnouncementSchema = z.infer<typeof announcementSchema>;
