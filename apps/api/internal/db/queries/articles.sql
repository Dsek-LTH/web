-- Shared column list for the "joined article" shape: article + committee +
-- author (member / mandate+position / custom author) + comment & like
-- counts. Duplicated across ListArticles/GetArticleBySlug/GetArticleRowBySlug
-- because sqlc has no macro/fragment support.

-- name: ListArticles :many
-- The page is picked from articles alone, with the author filters as
-- EXISTS subqueries that only run when they're set, and only the page's
-- rows get the joins and counts. Joining authors and members while
-- filtering let a bad plan compare every article with every member
-- (millions of rows for a page of ten); see the plan_cache_mode comment
-- in pool.go.
WITH page AS (
    SELECT a.id, a.published_datetime
    FROM articles a
    WHERE (a.removed_at IS NULL OR a.removed_at > now())
      -- Published articles, or with only_unpublished the scheduled ones
      -- instead: everyone's with all_authors, otherwise only those written by
      -- viewer_member_id (none if it's unset).
      AND (
        (
          NOT sqlc.arg('only_unpublished')::bool
          AND a.published_datetime IS NOT NULL
          AND a.published_datetime <= now()
        )
        OR (
          sqlc.arg('only_unpublished')::bool
          AND a.published_datetime > now()
          AND (
            sqlc.arg('all_authors')::bool
            OR EXISTS (
                SELECT 1 FROM authors au
                WHERE au.id = a.author_id
                  AND au.member_id = sqlc.narg('viewer_member_id')::uuid
            )
          )
        )
      )
      AND (
        sqlc.narg('search')::text IS NULL
        OR a.header_sv ILIKE '%' || sqlc.narg('search')::text || '%'
        OR a.header_en ILIKE '%' || sqlc.narg('search')::text || '%'
        OR a.body_sv ILIKE '%' || sqlc.narg('search')::text || '%'
        OR a.body_en ILIKE '%' || sqlc.narg('search')::text || '%'
      )
      AND (
        sqlc.narg('tag_ids')::uuid[] IS NULL
        OR EXISTS (
            SELECT 1 FROM _article_tags t
            WHERE t."A" = a.id AND t."B" = ANY(sqlc.narg('tag_ids')::uuid[])
        )
      )
      AND (sqlc.narg('committee_id')::uuid IS NULL OR a.committee_id = sqlc.narg('committee_id')::uuid)
      AND (
        sqlc.narg('author_student_id')::text IS NULL
        OR EXISTS (
            SELECT 1 FROM authors au
            JOIN members m ON m.id = au.member_id
            LEFT JOIN mandates mn ON mn.id = au.mandate_id
            WHERE au.id = a.author_id
              AND m.student_id = sqlc.narg('author_student_id')::text
              -- A staben byline the caller may not see doesn't count as the
              -- member's (see author_is_staben in ListArticles): their profile
              -- doesn't list it.
              AND (
                NOT sqlc.arg('hide_staben')::bool
                OR au.custom_id IS NOT NULL
                OR au.member_id = sqlc.narg('viewer_member_id')::uuid
                OR NOT (
                      COALESCE(mn.position_id LIKE 'dsek.noll.stab.%', false)
                      OR EXISTS (
                          SELECT 1 FROM mandates sm
                          WHERE sm.member_id = au.member_id
                            AND sm.position_id LIKE 'dsek.noll.stab.%'
                            AND sm.start_date <= (now() AT TIME ZONE 'Europe/Stockholm')::date
                            AND sm.end_date >= (now() AT TIME ZONE 'Europe/Stockholm')::date
                      )
                  )
              )
        )
      )
      AND (
        sqlc.narg('nollning_season_id')::uuid IS NULL
        OR a.nollning_season_id = sqlc.narg('nollning_season_id')::uuid
      )
      -- Nollning content stays out of the general feeds (it has its own
      -- pages), unless asked for or filtered to one season.
      AND (
        sqlc.arg('include_nollning')::bool
        OR sqlc.narg('nollning_season_id')::uuid IS NOT NULL
        OR a.nollning_season_id IS NULL
      )
    -- Scheduled articles soonest first, published ones newest first.
    ORDER BY
        CASE WHEN sqlc.arg('only_unpublished')::bool THEN a.published_datetime END ASC,
        a.published_datetime DESC
    LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset')
)
SELECT
    a.id, a.header_sv, a.header_en, a.body_sv, a.body_en, a.image_url,
    a.author_id, a.published_datetime, a.latest_edit_datetime, a.slug,
    a.removed_at, a.status, a.created_datetime, a.youtube_url, a.image_urls,
    a.notification_text, a.should_send_notification, a.scheduled_id, a.committee_id,
    a.nollning_season_id,
    c.name_sv AS committee_name_sv, c.name_en AS committee_name_en,
    c.short_name AS committee_short_name, c.symbol_url AS committee_symbol_url,
    au.type AS author_type, au.mandate_id AS author_mandate_id,
    -- Written before the mandate started: the byline says "electus".
    COALESCE(mn.start_date > a.created_datetime, false)::bool AS author_electus,
    m.id AS member_id, m.student_id AS member_student_id,
    m.first_name AS member_first_name, m.last_name AS member_last_name,
    m.nickname AS member_nickname, m.picture_path AS member_picture_path,
    p.id AS position_id, p.name_sv AS position_name_sv, p.name_en AS position_name_en,
    ca.id AS custom_author_id, ca.name_sv AS custom_author_name_sv,
    ca.name_en AS custom_author_name_en, ca.image_url AS custom_author_image_url,
    COALESCE(cm.n, 0)::int AS comment_count,
    COALESCE(lk.n, 0)::int AS like_count,
    -- Posted as a staben mandate (nollning.StabenPositionPrefix), or by a
    -- member in staben today: articles.Service hides the byline from
    -- callers who may not see staben.
    (
        COALESCE(mn.position_id LIKE 'dsek.noll.stab.%', false)
        OR EXISTS (
            SELECT 1 FROM mandates sm
            WHERE sm.member_id = au.member_id
              AND sm.position_id LIKE 'dsek.noll.stab.%'
              AND sm.start_date <= (now() AT TIME ZONE 'Europe/Stockholm')::date
              AND sm.end_date >= (now() AT TIME ZONE 'Europe/Stockholm')::date
        )
    )::bool AS author_is_staben
FROM page
JOIN articles a ON a.id = page.id
JOIN authors au ON au.id = a.author_id
JOIN members m ON m.id = au.member_id
LEFT JOIN mandates mn ON mn.id = au.mandate_id
LEFT JOIN positions p ON p.id = mn.position_id
LEFT JOIN custom_authors ca ON ca.id = au.custom_id
LEFT JOIN committees c ON c.id = a.committee_id
LEFT JOIN LATERAL (
    SELECT count(*) AS n FROM article_comments WHERE article_id = a.id
) cm ON true
LEFT JOIN LATERAL (
    SELECT count(*) AS n FROM _article_likes WHERE "A" = a.id
) lk ON true
ORDER BY
    CASE WHEN sqlc.arg('only_unpublished')::bool THEN page.published_datetime END ASC,
    page.published_datetime DESC;

-- name: CountArticles :one
-- The same filters as ListArticles.
SELECT count(*) FROM articles a
WHERE (a.removed_at IS NULL OR a.removed_at > now())
  -- Published articles, or with only_unpublished the scheduled ones
  -- instead: everyone's with all_authors, otherwise only those written by
  -- viewer_member_id (none if it's unset).
  AND (
    (
      NOT sqlc.arg('only_unpublished')::bool
      AND a.published_datetime IS NOT NULL
      AND a.published_datetime <= now()
    )
    OR (
      sqlc.arg('only_unpublished')::bool
      AND a.published_datetime > now()
      AND (
        sqlc.arg('all_authors')::bool
        OR EXISTS (
            SELECT 1 FROM authors au
            WHERE au.id = a.author_id
              AND au.member_id = sqlc.narg('viewer_member_id')::uuid
        )
      )
    )
  )
  AND (
    sqlc.narg('search')::text IS NULL
    OR a.header_sv ILIKE '%' || sqlc.narg('search')::text || '%'
    OR a.header_en ILIKE '%' || sqlc.narg('search')::text || '%'
    OR a.body_sv ILIKE '%' || sqlc.narg('search')::text || '%'
    OR a.body_en ILIKE '%' || sqlc.narg('search')::text || '%'
  )
  AND (
    sqlc.narg('tag_ids')::uuid[] IS NULL
    OR EXISTS (
        SELECT 1 FROM _article_tags t
        WHERE t."A" = a.id AND t."B" = ANY(sqlc.narg('tag_ids')::uuid[])
    )
  )
  AND (sqlc.narg('committee_id')::uuid IS NULL OR a.committee_id = sqlc.narg('committee_id')::uuid)
  AND (
    sqlc.narg('author_student_id')::text IS NULL
    OR EXISTS (
        SELECT 1 FROM authors au
        JOIN members m ON m.id = au.member_id
        LEFT JOIN mandates mn ON mn.id = au.mandate_id
        WHERE au.id = a.author_id
          AND m.student_id = sqlc.narg('author_student_id')::text
          -- A staben byline the caller may not see doesn't count as the
          -- member's (see author_is_staben in ListArticles): their profile
          -- doesn't list it.
          AND (
            NOT sqlc.arg('hide_staben')::bool
            OR au.custom_id IS NOT NULL
            OR au.member_id = sqlc.narg('viewer_member_id')::uuid
            OR NOT (
                  COALESCE(mn.position_id LIKE 'dsek.noll.stab.%', false)
                  OR EXISTS (
                      SELECT 1 FROM mandates sm
                      WHERE sm.member_id = au.member_id
                        AND sm.position_id LIKE 'dsek.noll.stab.%'
                        AND sm.start_date <= (now() AT TIME ZONE 'Europe/Stockholm')::date
                        AND sm.end_date >= (now() AT TIME ZONE 'Europe/Stockholm')::date
                  )
              )
          )
    )
  )
  AND (
    sqlc.narg('nollning_season_id')::uuid IS NULL
    OR a.nollning_season_id = sqlc.narg('nollning_season_id')::uuid
  )
  -- Nollning content stays out of the general feeds (it has its own
  -- pages), unless asked for or filtered to one season.
  AND (
    sqlc.arg('include_nollning')::bool
    OR sqlc.narg('nollning_season_id')::uuid IS NOT NULL
    OR a.nollning_season_id IS NULL
  );

-- name: GetArticleBySlug :one
-- Public lookup: only published, not (currently) removed articles.
SELECT
    a.id, a.header_sv, a.header_en, a.body_sv, a.body_en, a.image_url,
    a.author_id, a.published_datetime, a.latest_edit_datetime, a.slug,
    a.removed_at, a.status, a.created_datetime, a.youtube_url, a.image_urls,
    a.notification_text, a.should_send_notification, a.scheduled_id, a.committee_id,
    a.nollning_season_id,
    c.name_sv AS committee_name_sv, c.name_en AS committee_name_en,
    c.short_name AS committee_short_name, c.symbol_url AS committee_symbol_url,
    au.type AS author_type, au.mandate_id AS author_mandate_id,
    -- Written before the mandate started: the byline says "electus".
    COALESCE(mn.start_date > a.created_datetime, false)::bool AS author_electus,
    m.id AS member_id, m.student_id AS member_student_id,
    m.first_name AS member_first_name, m.last_name AS member_last_name,
    m.nickname AS member_nickname, m.picture_path AS member_picture_path,
    p.id AS position_id, p.name_sv AS position_name_sv, p.name_en AS position_name_en,
    ca.id AS custom_author_id, ca.name_sv AS custom_author_name_sv,
    ca.name_en AS custom_author_name_en, ca.image_url AS custom_author_image_url,
    COALESCE(cm.n, 0)::int AS comment_count,
    COALESCE(lk.n, 0)::int AS like_count,
    -- Posted as a staben mandate (nollning.StabenPositionPrefix), or by a
    -- member in staben today: articles.Service hides the byline from
    -- callers who may not see staben.
    (
        COALESCE(mn.position_id LIKE 'dsek.noll.stab.%', false)
        OR EXISTS (
            SELECT 1 FROM mandates sm
            WHERE sm.member_id = au.member_id
              AND sm.position_id LIKE 'dsek.noll.stab.%'
              AND sm.start_date <= (now() AT TIME ZONE 'Europe/Stockholm')::date
              AND sm.end_date >= (now() AT TIME ZONE 'Europe/Stockholm')::date
        )
    )::bool AS author_is_staben
FROM articles a
JOIN authors au ON au.id = a.author_id
JOIN members m ON m.id = au.member_id
LEFT JOIN mandates mn ON mn.id = au.mandate_id
LEFT JOIN positions p ON p.id = mn.position_id
LEFT JOIN custom_authors ca ON ca.id = au.custom_id
LEFT JOIN committees c ON c.id = a.committee_id
LEFT JOIN LATERAL (
    SELECT count(*) AS n FROM article_comments WHERE article_id = a.id
) cm ON true
LEFT JOIN LATERAL (
    SELECT count(*) AS n FROM _article_likes WHERE "A" = a.id
) lk ON true
WHERE a.slug = $1
  AND a.published_datetime IS NOT NULL
  AND a.published_datetime <= now()
  AND (a.removed_at IS NULL OR a.removed_at > now());

-- name: GetArticleRowBySlug :one
-- Unfiltered lookup: no publish/removed filter. Used internally after
-- create/update (so the caller gets back exactly what it just wrote even if
-- it's a future scheduled draft), and by articles.Service.GetHidden for
-- callers - like the SvelteKit edit page - that need to load a draft or
-- future-scheduled article. GetHidden only returns a hidden article to
-- someone who may edit it.
SELECT
    a.id, a.header_sv, a.header_en, a.body_sv, a.body_en, a.image_url,
    a.author_id, a.published_datetime, a.latest_edit_datetime, a.slug,
    a.removed_at, a.status, a.created_datetime, a.youtube_url, a.image_urls,
    a.notification_text, a.should_send_notification, a.scheduled_id, a.committee_id,
    a.nollning_season_id,
    c.name_sv AS committee_name_sv, c.name_en AS committee_name_en,
    c.short_name AS committee_short_name, c.symbol_url AS committee_symbol_url,
    au.type AS author_type, au.mandate_id AS author_mandate_id,
    -- Written before the mandate started: the byline says "electus".
    COALESCE(mn.start_date > a.created_datetime, false)::bool AS author_electus,
    m.id AS member_id, m.student_id AS member_student_id,
    m.first_name AS member_first_name, m.last_name AS member_last_name,
    m.nickname AS member_nickname, m.picture_path AS member_picture_path,
    p.id AS position_id, p.name_sv AS position_name_sv, p.name_en AS position_name_en,
    ca.id AS custom_author_id, ca.name_sv AS custom_author_name_sv,
    ca.name_en AS custom_author_name_en, ca.image_url AS custom_author_image_url,
    COALESCE(cm.n, 0)::int AS comment_count,
    COALESCE(lk.n, 0)::int AS like_count,
    -- Posted as a staben mandate (nollning.StabenPositionPrefix), or by a
    -- member in staben today: articles.Service hides the byline from
    -- callers who may not see staben.
    (
        COALESCE(mn.position_id LIKE 'dsek.noll.stab.%', false)
        OR EXISTS (
            SELECT 1 FROM mandates sm
            WHERE sm.member_id = au.member_id
              AND sm.position_id LIKE 'dsek.noll.stab.%'
              AND sm.start_date <= (now() AT TIME ZONE 'Europe/Stockholm')::date
              AND sm.end_date >= (now() AT TIME ZONE 'Europe/Stockholm')::date
        )
    )::bool AS author_is_staben
FROM articles a
JOIN authors au ON au.id = a.author_id
JOIN members m ON m.id = au.member_id
LEFT JOIN mandates mn ON mn.id = au.mandate_id
LEFT JOIN positions p ON p.id = mn.position_id
LEFT JOIN custom_authors ca ON ca.id = au.custom_id
LEFT JOIN committees c ON c.id = a.committee_id
LEFT JOIN LATERAL (
    SELECT count(*) AS n FROM article_comments WHERE article_id = a.id
) cm ON true
LEFT JOIN LATERAL (
    SELECT count(*) AS n FROM _article_likes WHERE "A" = a.id
) lk ON true
WHERE a.slug = $1;

-- name: GetArticleIDBySlug :one
SELECT id FROM articles WHERE slug = $1;

-- name: CountArticleSlugsWithPrefix :one
SELECT count(*) FROM articles WHERE slug LIKE $1 || '%';

-- name: CreateArticle :one
INSERT INTO articles (
    header_sv, header_en, body_sv, body_en, image_url, image_urls,
    youtube_url, author_id, published_datetime, should_send_notification,
    notification_text, committee_id, slug, nollning_season_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
) RETURNING id, slug;

-- name: UpdateArticle :one
UPDATE articles SET
    header_sv = $2,
    header_en = $3,
    body_sv = $4,
    body_en = $5,
    image_url = $6,
    image_urls = $7,
    youtube_url = $8,
    author_id = $9,
    published_datetime = $10,
    should_send_notification = $11,
    notification_text = $12,
    committee_id = $13,
    nollning_season_id = $14,
    latest_edit_datetime = now()
WHERE slug = $1
RETURNING id, slug;

-- name: SoftDeleteArticle :exec
UPDATE articles SET removed_at = now() WHERE slug = $1;

-- name: ClaimArticleAnnouncement :execrows
-- Claims an article's one go-live announcement: affects the row only if
-- it hasn't been announced (or deliberately skipped) yet.
UPDATE articles SET announced_at = now()
WHERE id = $1 AND announced_at IS NULL;

-- name: ReleaseArticleAnnouncement :exec
-- Gives a claim back after the announcement failed, so the sweep retries.
UPDATE articles SET announced_at = NULL WHERE id = $1;

-- name: ListDueArticleAnnouncements :many
-- Live articles whose announcement hasn't been handled yet, oldest first.
SELECT a.id, a.slug, a.header_sv, a.body_sv, a.notification_text,
       a.should_send_notification, a.published_datetime, a.author_id,
       au.member_id AS author_member_id, a.nollning_season_id
FROM articles a
JOIN authors au ON au.id = a.author_id
WHERE a.announced_at IS NULL
  AND a.removed_at IS NULL
  AND a.published_datetime IS NOT NULL
  AND a.published_datetime <= now()
ORDER BY a.published_datetime
LIMIT 100;

-- name: GetLiveArticleIDBySlug :one
-- For new likes and comments: only on articles readers can see.
SELECT id FROM articles
WHERE slug = $1
  AND published_datetime <= now()
  AND (removed_at IS NULL OR removed_at > now());
