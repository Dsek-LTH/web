-- CreateEnum
CREATE TYPE "Audience" AS ENUM ('PUBLIC', 'NOLLNING', 'BOARD', 'DCHIP');

-- AlterTable
ALTER TABLE "articles" ADD COLUMN     "audience" "Audience" NOT NULL DEFAULT 'PUBLIC';

-- AlterTable
ALTER TABLE "events" ADD COLUMN     "audience" "Audience" NOT NULL DEFAULT 'PUBLIC';

UPDATE "articles" SET "audience" = 'NOLLNING'
WHERE "id" IN (
    SELECT at."A" FROM "_article_tags" at
    JOIN "tags" t ON t."id" = at."B"
    WHERE t."name_sv" LIKE '[NOLLNING]%'
);

UPDATE "events" SET "audience" = 'NOLLNING'
WHERE "id" IN (
    SELECT at."A" FROM "_event_tags" at
    JOIN "tags" t ON t."id" = at."B"
    WHERE t."name_sv" LIKE '[NOLLNING]%'
);
