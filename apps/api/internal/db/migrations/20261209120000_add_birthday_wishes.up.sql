-- One row per birthday wish, so a member can wish someone at most once a
-- year. The notification can't be what guards that: the receiver can
-- delete it.
CREATE TABLE birthday_wishes (
    id                 UUID NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY,
    sender_member_id   UUID NOT NULL REFERENCES members (id) ON DELETE CASCADE,
    receiver_member_id UUID NOT NULL REFERENCES members (id) ON DELETE CASCADE,
    year               INTEGER NOT NULL,
    created_at         TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (sender_member_id, receiver_member_id, year)
);
