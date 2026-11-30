export const isFileImage = (file: File) => file.type.split("/")[0] === "image";
export const isFilePDF = (file: File) => file.type === "application/pdf";

export const getNameOfFile = (fileName: string) => {
  const dotIndex = fileName.lastIndexOf(".");
  if (dotIndex < 0) return fileName;
  return fileName.slice(0, dotIndex);
};

export const getExtensionOfFile = (fileName: string) => {
  const dotIndex = fileName.lastIndexOf(".");
  if (dotIndex < 0) return "";
  return fileName.slice(dotIndex + 1);
};
export const prepareNameForFilesystem = (
  name: string,
  fileName: string,
  extension: string | undefined = undefined,
) => {
  const cleaned = name
    .replace(/[/\\\p{Cc}]/gu, "")
    .replace(/[\u202a-\u202e\u2066-\u2069]/g, "")
    .trim();
  const safeName = cleaned === "." || cleaned === ".." ? "_" : cleaned;

  return `${safeName}.${extension ?? getExtensionOfFile(fileName)}`;
};
