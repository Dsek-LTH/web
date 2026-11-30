# Notification broadcasts without articles

## Intent

Let authorized members send a short in-app + push notification to everyone without
creating a news article. The notification links to whatever is relevant: an old
article, an application form, an event, or an external page.

Examples: "Glöm inte att söka sexmästeriet", "Puben öppen nu".

## Goals

- A "Skicka notis" entry point next to "+ Skapa nyhet" on `/news`.
- A form with title, message and link.
- A preview and a confirmation dialog showing how many members receive it.
- In-app notification + push for every member who has the new "Utskick" setting on.
- A new `notification:send` permission.
- Existing members get the setting enabled (push on) through a migration.
- New members get it through the default subscription settings.

## Non-goals

- News article creation.
- Tags or other audience targeting in v1.
- Showing who sent the notification. The linked page already does that.
- Scheduling sends.
- Localized notification text (tracked separately in #385).
- A send history UI.
- Sending as a committee/position.

## Decisions

- **Audience:** all members, not only functionaries. Members can opt out through
  the new "Utskick" setting.
- **Sender:** system notification, no author/avatar. The server logs who sent it.
- **Permission:** `notification:send`, granted through the existing access-policy
  admin. Start strict; broadening is a policy change, not a code change.
- **Placement:** button on `/news`, form on `/news/notify`.
- **Tags:** skipped in v1. The data model already supports adding them later
  without a schema change.
- **Duplicates:** repeated sends with the same link are allowed, so recurring
  announcements like "Puben öppen nu" work. The confirmation dialog and the
  disabled submit button prevent accidental double sends.
- **Limits:** title is required; message and link are optional. All three are
  capped at 255 characters, matching the `notifications` table. An empty link
  means the notification is not clickable.

## Constraints

- Existing notification settings page renders every `NotificationSettingType`
  automatically; a new enum value must be added to its label map and translations.
- `NotificationType` must be added to `SHOULD_MERGE_NOTIFICATIONS` and
  `SUBSCRIPTION_SETTINGS_MAP`; TypeScript enforces both.
- Push is sent by the existing `sendNotification` pipeline. Push stays off in
  development (`dev` check in `push.ts`).
- The link must be an internal path (`/...`) or an `http(s)://` URL. Reject
  `javascript:` and other schemes.

## Approaches considered

1. **Reuse the article flow** – create a hidden article and notify. Rejected: the
   whole point is to avoid creating an article.
2. **Admin-only page under `/admin`** – safer, but hidden from the people who
   publish news and would need it most.
3. **Button on `/news` + dedicated permission** – chosen. It lives where the
   "I need to get something out" workflow already is, while the permission keeps
   the sender group small.

## Open items left to the builder

- Exact copy and layout of the preview card.
- Whether the notification list should show a megaphone icon instead of an empty
  avatar slot. Recommended: yes, one small conditional in `NotificationItem`.
