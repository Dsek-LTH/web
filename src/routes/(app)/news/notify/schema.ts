import { z } from "zod";

const linkSchema = z
  .string()
  .min(1)
  .max(255)
  .refine(
    (link) =>
      (link.startsWith("/") && !link.startsWith("//")) ||
      /^https?:\/\//.test(link),
    "Länken måste vara en intern sökväg eller en http(s)-länk",
  );

export const announcementSchema = z.object({
  title: z.string().min(1).max(255),
  message: z.string().min(1).max(255),
  link: linkSchema,
});
export type AnnouncementSchema = z.infer<typeof announcementSchema>;
