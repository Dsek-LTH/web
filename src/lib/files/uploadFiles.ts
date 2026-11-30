import { fileHandler } from "$lib/files";
import { isReservedGroupName } from "$lib/files/documentGroups";
import type { AuthUser } from "@zenstackhq/runtime";
import * as m from "$paraglide/messages";
import sharp, { type ResizeOptions, type WebpOptions } from "sharp";
import {
  getNameOfFile,
  isFileImage,
  prepareNameForFilesystem,
} from "$lib/files/utils";
import { MINIO_BASE_URL } from "$lib/files/client";

export const compressImage = async (
  image: File,
  options?: {
    resize?: ResizeOptions;
    webp?: WebpOptions;
  },
) =>
  await sharp(await image.arrayBuffer())
    // this is required to keep the image upright
    .rotate()
    .resize({
      fit: "cover",
      withoutEnlargement: true,
      ...options?.resize,
    })
    // save as webp
    .webp(options?.webp)
    .toBuffer();

export const uploadFileWithKey = async (
  user: AuthUser,
  file: File,
  prefix: string,
  bucket: string,
  name?: string,
  compressionOptions?: Parameters<typeof compressImage>[1] | false, // false means no compression, undefined is default compression (for images only of course)
  allowOverwrite = true,
) => {
  let formattedName = prepareNameForFilesystem(
    name ?? getNameOfFile(file.name),
    file.name,
  );
  // await prisma.meeting.upsert({
  //   where: { url: folderPath },
  //   update: {},
  //   create: { title: meeting, date, url: folderPath },
  // });

  let dataToUpload: File | Uint8Array<ArrayBuffer> = file;
  if (isFileImage(file) && compressionOptions !== false) {
    try {
      dataToUpload = new Uint8Array(
        await compressImage(file, compressionOptions),
      );
      formattedName = prepareNameForFilesystem(
        name ?? getNameOfFile(file.name),
        file.name,
        "webp",
      );
    } catch (e) {
      const errMsg = e instanceof Error ? e.message : String(e);
      throw new Error(`Could not compress image: ${errMsg}`, { cause: e });
    }
  }

  if (isReservedGroupName(formattedName)) {
    throw new Error(m.documents_errors_invalidFileName());
  }

  const filePath = `${prefix}/${formattedName}`;

  try {
    const putUrl = await fileHandler.getPresignedPutUrl(
      user,
      bucket,
      filePath,
      allowOverwrite,
    );
    const res = await fetch(putUrl, {
      method: "PUT",
      body: dataToUpload,
    });
    if (!res.ok)
      throw new Error(
        `${m.members_errors_couldntUploadFile()}: ${await res.text()}`,
      );
    return {
      url: `${MINIO_BASE_URL}${bucket}/${filePath}`,
      key: filePath,
    };
  } catch (e) {
    console.error(e);
    const errMsg = e instanceof Error ? e.message : String(e);
    throw new Error(`${m.members_errors_couldntUploadFile()}: ${errMsg}`, {
      cause: e,
    });
  }
};

export const uploadFile = async (
  ...args: Parameters<typeof uploadFileWithKey>
) => (await uploadFileWithKey(...args)).url;
