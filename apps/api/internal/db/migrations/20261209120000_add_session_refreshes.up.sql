-- What each refresh of a session's access token returned, for a minute
-- (internal/auth's Refresh), so a request still carrying the refresh
-- token it spent gets the same session on any replica.
CREATE TABLE session_refreshes (
    spent_token_hash BYTEA NOT NULL PRIMARY KEY,
    session          TEXT NOT NULL,
    refreshed_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
