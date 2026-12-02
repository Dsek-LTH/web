import { PUBLIC_BUCKETS_ALBUMS } from "$env/static/public";
import { fileHandler, logFileFetchError } from "$lib/files";
import type { FileData } from "$lib/files/fileHandler";
import type { AlbumSchema } from "../../schema";
import type { PageServerLoad } from "./$types";

export const load: PageServerLoad = async ({ locals, params }) => {
  const { user, prisma } = locals;
  const albumData = await prisma.album.findFirst({
    where: { slug: params.slug },
    include: {
      photographers: true,
      editors: true,
    },
  });

  const album: AlbumSchema | null = albumData
    ? {
        id: albumData.id,
        title: albumData.title,
        date: albumData.date.toISOString(),
        slug: albumData.slug,
        description: albumData.description || undefined,
        photographers: albumData.photographers.map(({ ...rest }) => rest),
        editors: albumData.editors.map(({ ...rest }) => rest),
        imageCount: 0,
      }
    : null;

  let pictures: FileData[] = [];
  let cover: FileData | null = null;
  if (album) {
    pictures = await fileHandler
      .getInBucket(
        user,
        PUBLIC_BUCKETS_ALBUMS,
        "public/" + album.id + "/album",
        true,
      )
      .catch((fetchError) => {
        logFileFetchError(fetchError);
        return [];
      });
    cover = await fileHandler
      .getInBucket(
        user,
        PUBLIC_BUCKETS_ALBUMS,
        "public/" + album.id + "/cover",
        true,
      )
      .then((files) => files[0] ?? null)
      .catch((fetchError) => {
        logFileFetchError(fetchError, "Error fetching cover file");
        return null;
      });
  }

  console.log("Loaded album data for slug:", params.slug);

  return {
    album: { imageCount: pictures.length, ...album },
    cover: cover,
    pictures: pictures,
  };
};
