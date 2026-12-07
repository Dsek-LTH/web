-- The old app's Prisma migration 20261124120000_add_info_pages: the section-based
-- info pages (/info/{slug}), seeded from the two companies pages in
-- "markdowns", with the old markdown grants carried over to info:page:*.
-- A no-op on a database Prisma already ran it on (see
-- 20261126120000_add_photo_albums): every statement skips what exists.
-- Names match Prisma's.
-- Postgres has no CREATE TYPE IF NOT EXISTS, and sqlc can't see a type
-- created inside a DO block, so where Prisma already made the enum it is
-- renamed out of the way, created again plainly, and the column moved over
-- to it after the tables below.
DO $$
BEGIN
    IF to_regtype('info_section_style') IS NOT NULL THEN
        ALTER TYPE "info_section_style" RENAME TO "info_section_style_prisma";
    END IF;
END
$$;

CREATE TYPE "info_section_style" AS ENUM (
    'hero', 'category', 'image-left', 'image-right', 'image-center', 'text', 'footer'
);

CREATE TABLE IF NOT EXISTS "info_pages" (
    "id" UUID NOT NULL DEFAULT gen_random_uuid(),
    "slug" VARCHAR(255) NOT NULL,
    "aliases" TEXT[] DEFAULT ARRAY[]::TEXT[],
    "title_sv" VARCHAR(255) NOT NULL,
    "title_en" VARCHAR(255),
    "created_at" TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_at" TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updated_by" UUID,
    "version" INTEGER NOT NULL DEFAULT 0,

    CONSTRAINT "info_pages_pkey" PRIMARY KEY ("id")
);

CREATE TABLE IF NOT EXISTS "info_sections" (
    "id" UUID NOT NULL DEFAULT gen_random_uuid(),
    "page_id" UUID NOT NULL,
    "position" INTEGER NOT NULL,
    "style" "info_section_style" NOT NULL,
    "heading_sv" TEXT,
    "heading_en" TEXT,
    "body_sv" TEXT,
    "body_en" TEXT,
    "image" TEXT,
    "image_alt_sv" TEXT,
    "image_alt_en" TEXT,

    CONSTRAINT "info_sections_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "info_sections_page_id_fkey" FOREIGN KEY ("page_id")
        REFERENCES "info_pages"("id") ON DELETE CASCADE ON UPDATE CASCADE
);

DO $$
BEGIN
    IF to_regtype('info_section_style_prisma') IS NOT NULL THEN
        ALTER TABLE "info_sections"
            ALTER COLUMN "style" TYPE "info_section_style"
            USING "style"::text::"info_section_style";
        DROP TYPE "info_section_style_prisma";
    END IF;
END
$$;

CREATE UNIQUE INDEX IF NOT EXISTS "info_pages_slug_key" ON "info_pages"("slug");
CREATE INDEX IF NOT EXISTS "info_sections_page_id_position_idx"
    ON "info_sections"("page_id", "position");

-- Copy the live markdown companies pages into the new tables, each as one
-- heading-less "text" section. "markdowns" is left untouched.
INSERT INTO "info_pages" ("slug", "title_sv", "title_en")
SELECT "name", "name", "name"
FROM "markdowns"
WHERE "name" IN ('for-foretag', 'for-companies')
ON CONFLICT ("slug") DO NOTHING;

INSERT INTO "info_sections" ("page_id", "position", "style", "body_sv", "body_en")
SELECT p."id", 0, 'text', m."markdown_sv", m."markdown_en"
FROM "markdowns" m
JOIN "info_pages" p ON p."slug" = m."name"
WHERE NOT EXISTS (SELECT 1 FROM "info_sections" s WHERE s."page_id" = p."id");

-- Carry existing access over so nobody loses the ability to edit. The old
-- grants stay. Per page: markdowns:<slug>:update -> info:page:<slug>:update.
INSERT INTO "api_access_policies" ("api_name", "role", "student_id")
SELECT DISTINCT 'info:page:' || p."slug" || ':update', a."role", a."student_id"
FROM "api_access_policies" a
JOIN "info_pages" p ON a."api_name" = 'markdowns:' || p."slug" || ':update'
WHERE NOT EXISTS (
    SELECT 1 FROM "api_access_policies" e
    WHERE e."api_name" = 'info:page:' || p."slug" || ':update'
      AND e."role" IS NOT DISTINCT FROM a."role"
      AND e."student_id" IS NOT DISTINCT FROM a."student_id"
);

-- Global: markdown:<action> -> info:page:<action>.
INSERT INTO "api_access_policies" ("api_name", "role", "student_id")
SELECT DISTINCT 'info:page:' || substring(a."api_name" FROM '^markdown:(create|update|delete)$'),
       a."role", a."student_id"
FROM "api_access_policies" a
WHERE a."api_name" IN ('markdown:create', 'markdown:update', 'markdown:delete')
  AND NOT EXISTS (
    SELECT 1 FROM "api_access_policies" e
    WHERE e."api_name" = 'info:page:' || substring(a."api_name" FROM '^markdown:(create|update|delete)$')
      AND e."role" IS NOT DISTINCT FROM a."role"
      AND e."student_id" IS NOT DISTINCT FROM a."student_id"
);
