DELETE FROM "api_access_policies" WHERE "api_name" LIKE 'info:page:%';
DROP TABLE IF EXISTS "info_sections";
DROP TABLE IF EXISTS "info_pages";
DROP TYPE IF EXISTS "info_section_style";
