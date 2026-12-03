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
// Path separators change where the object is stored; control and bidirectional
// characters can hide or spoof how a name is displayed.
const PATH_OR_CONTROL_CHARS = /[/\\\p{Cc}]/gu;
const BIDIRECTIONAL_CONTROL_CHARS = /\p{Bidi_Control}/gu;

export const prepareNameForFilesystem = (
  name: string,
  fileName: string,
  extension: string | undefined = undefined,
) => {
  const cleaned = name
    .replace(PATH_OR_CONTROL_CHARS, "")
    .replace(BIDIRECTIONAL_CONTROL_CHARS, "")
    .trim();
  const safeName = cleaned === "." || cleaned === ".." ? "_" : cleaned;

  return `${safeName}.${extension ?? getExtensionOfFile(fileName)}`;
};
