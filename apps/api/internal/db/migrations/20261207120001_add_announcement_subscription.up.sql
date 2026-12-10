-- The old app's Prisma migration 20261201120000_add_announcement_subscription:
-- every member gets announcements (sent from /news/notify), pushed, until
-- they turn them off. Already idempotent.
INSERT INTO subscription_settings (member_id, type, push_notification)
SELECT id, 'ANNOUNCEMENT', true FROM members
ON CONFLICT (member_id, type) DO NOTHING;
