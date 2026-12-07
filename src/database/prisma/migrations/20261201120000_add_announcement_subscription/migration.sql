INSERT INTO subscription_settings (member_id, type, push_notification)
SELECT id, 'ANNOUNCEMENT', true FROM members
ON CONFLICT (member_id, type) DO NOTHING;
