# Notification broadcasts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let authorized members send a short in-app + push notification to all members without creating a news article.

**Architecture:** Add a new `ANNOUNCEMENT` notification type mapped to a new `ANNOUNCEMENT` subscription setting. Add an explicit `sendToAll` mode to the existing notification pipeline. Add a `/news/notify` form that calls that pipeline, with a confirmation dialog and recipient counts. Backfill the setting for existing members with a data migration.

**Tech Stack:** SvelteKit, Svelte 5 runes, Prisma, ZenStack, sveltekit-superforms, Zod, Vitest.

**Spec:** `docs/superpowers/specs/2026-12-01-notification-broadcasts-design.md`

## Global Constraints

- Worktree has `node_modules` symlinked to the main checkout. Use `./node_modules/.bin/<tool>` rather than `pnpm`; corepack's pnpm shim is broken for the version in `origin/main`.
- `notifications.title`, `.message` and `.link` are `VarChar(255)`.
- Link validation: internal path starting with `/` or `http(s)://`; reject everything else.
- New notification type must be added to `SHOULD_MERGE_NOTIFICATIONS`, `SUBSCRIPTION_SETTINGS_MAP`, and the settings label map, or TypeScript fails.
- All new user-facing strings go in both `src/translations/sv.json` and `src/translations/en.json`.
- Follow existing formatting; run Prettier and ESLint after the edits.

## Review Focus

- Sending with `sendToAll` must not become possible for existing callers that accidentally omit `memberIds`.
- A member with the setting but push off still gets the in-app notification.
- A member without the setting gets neither in-app nor push.
- Invalid links (`javascript:`, empty, >255) never reach `sendNotification`.
- Double-submitting the form must not create duplicate notifications.

---

### Task 1: Add the announcement type and setting

**Files:**

- Modify: `src/lib/utils/notifications/types.ts`
- Test: `src/lib/utils/notifications/types.test.ts` (create)

**Interfaces:**

- Produces: `NotificationType.ANNOUNCEMENT`, `NotificationSettingType.ANNOUNCEMENT`,
  `SUBSCRIPTION_SETTINGS_MAP[NotificationSettingType.ANNOUNCEMENT]` contains
  `NotificationType.ANNOUNCEMENT`, `SHOULD_MERGE_NOTIFICATIONS[NotificationType.ANNOUNCEMENT] === false`,
  and both default arrays contain `{ type: NotificationSettingType.ANNOUNCEMENT, pushNotification: true }`.

- [ ] **Step 1: Write the failing test**

```ts
import { describe, expect, it } from "vitest";
import {
  DEFAULT_SUBSCRIPTION_SETTINGS,
  NOLLA_DEFAULT_SUBSCRIPTION_SETTINGS,
  NotificationSettingType,
  NotificationType,
  SHOULD_MERGE_NOTIFICATIONS,
  SUBSCRIPTION_SETTINGS_MAP,
} from "./types";

describe("announcement notifications", () => {
  it("map to the announcement setting", () => {
    expect(
      SUBSCRIPTION_SETTINGS_MAP[NotificationSettingType.ANNOUNCEMENT],
    ).toEqual([NotificationType.ANNOUNCEMENT]);
  });

  it("are not merged", () => {
    expect(SHOULD_MERGE_NOTIFICATIONS[NotificationType.ANNOUNCEMENT]).toBe(
      false,
    );
  });

  it("are enabled with push for new members", () => {
    for (const defaults of [
      DEFAULT_SUBSCRIPTION_SETTINGS,
      NOLLA_DEFAULT_SUBSCRIPTION_SETTINGS,
    ]) {
      expect(defaults).toContainEqual({
        type: NotificationSettingType.ANNOUNCEMENT,
        pushNotification: true,
      });
    }
  });
});
```

- [ ] **Step 2: Run it and confirm failure**

Run: `./node_modules/.bin/vitest run src/lib/utils/notifications/types.test.ts`
Expected: FAIL because `ANNOUNCEMENT` does not exist.

- [ ] **Step 3: Implement the enum values and map entries**

In `src/lib/utils/notifications/types.ts`:

- Add `ANNOUNCEMENT = "ANNOUNCEMENT"` to both enums.
- Add `[NotificationType.ANNOUNCEMENT]: false` to `SHOULD_MERGE_NOTIFICATIONS`.
- Add `[NotificationSettingType.ANNOUNCEMENT]: [NotificationType.ANNOUNCEMENT]` to `SUBSCRIPTION_SETTINGS_MAP`.
- Add `{ type: NotificationSettingType.ANNOUNCEMENT, pushNotification: true }` to both default arrays.

- [ ] **Step 4: Run the test again**

Run: `./node_modules/.bin/vitest run src/lib/utils/notifications/types.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add src/lib/utils/notifications/types.ts src/lib/utils/notifications/types.test.ts
git commit -m "feat(notifications): add announcement type and setting"
```

---

### Task 2: Add explicit send-to-all and duplicate handling

**Files:**

- Modify: `src/lib/utils/notifications/index.ts`
- Test: `src/lib/utils/notifications/index.test.ts` (create)

**Interfaces:**

- Consumes: `NotificationType.ANNOUNCEMENT` from Task 1.
- Produces: `sendNotification({ ..., sendToAll: true })` sends to every member with the
  matching subscription setting, even when `memberIds` is omitted. Existing callers
  without `memberIds` and without `sendToAll` still return without sending.

- [ ] **Step 1: Write the failing test**

Mock `$lib/server/authorizedPrisma` and `$lib/utils/notifications/push`, then assert:

```ts
it("sends to all members when sendToAll is true", async () => {
  memberFindMany.mockResolvedValue([
    { id: "member-1", subscriptionSettings: [{ pushNotification: false }] },
  ]);
  notificationCreateMany.mockResolvedValue({ count: 1 });
  expoTokenFindMany.mockResolvedValue([]);

  await sendNotification({
    title: "Puben öppen nu",
    message: "Kom till iDét",
    link: "/events/pub",
    type: NotificationType.ANNOUNCEMENT,
    sendToAll: true,
  });

  expect(memberFindMany).toHaveBeenCalled();
  expect(notificationCreateMany).toHaveBeenCalledWith(
    expect.objectContaining({
      data: [
        expect.objectContaining({
          type: NotificationType.ANNOUNCEMENT,
          memberId: "member-1",
        }),
      ],
    }),
  );
});

it("does not send when memberIds is empty and sendToAll is false", async () => {
  await sendNotification({
    title: "No",
    message: "No",
    link: "/",
    type: NotificationType.ANNOUNCEMENT,
  });

  expect(memberFindMany).not.toHaveBeenCalled();
});
```

- [ ] **Step 2: Run it and confirm failure**

Run: `./node_modules/.bin/vitest run src/lib/utils/notifications/index.test.ts`
Expected: FAIL because `sendToAll` is not accepted and the guard returns early.

- [ ] **Step 3: Implement `sendToAll`**

In `src/lib/utils/notifications/index.ts`:

- Add `sendToAll?: boolean` to `BaseSendNotificationProps`.
- Change the guard to `if (!sendToAll && (memberIds?.length ?? 0) === 0) return;`.
- Add `NotificationType.ANNOUNCEMENT` to `DUPLICATE_ALLOWED_TYPES` so recurring
  announcements with the same link are allowed.
- Update the JSDoc line for `memberIds`/`sendToAll`.

- [ ] **Step 4: Run the test again**

Run: `./node_modules/.bin/vitest run src/lib/utils/notifications/index.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add src/lib/utils/notifications/index.ts src/lib/utils/notifications/index.test.ts
git commit -m "feat(notifications): support explicit send-to-all"
```

---

### Task 3: Add the permission and form schema

**Files:**

- Modify: `src/lib/utils/apiNames.ts`
- Create: `src/routes/(app)/news/notify/schema.ts`
- Test: `src/routes/(app)/news/notify/schema.test.ts` (create)

**Interfaces:**

- Produces: `apiNames.NOTIFICATION.SEND === "notification:send"`.
- Produces: `announcementSchema` with `{ title: string; message: string; link: string }`.
  `title` and `message` are 1-255; `link` is 1-255 and starts with `/` or `http(s)://`.

- [ ] **Step 1: Write the failing schema test**

```ts
import { describe, expect, it } from "vitest";
import { announcementSchema } from "./schema";

const valid = { title: "Puben", message: "Öppen nu", link: "/events/pub" };

describe("announcementSchema", () => {
  it("accepts an internal path", () => {
    expect(announcementSchema.safeParse(valid).success).toBe(true);
  });

  it("accepts an https link", () => {
    expect(
      announcementSchema.safeParse({ ...valid, link: "https://dsek.se" })
        .success,
    ).toBe(true);
  });

  it("rejects javascript links", () => {
    expect(
      announcementSchema.safeParse({ ...valid, link: "javascript:alert(1)" })
        .success,
    ).toBe(false);
  });

  it("rejects empty and overlong fields", () => {
    expect(announcementSchema.safeParse({ ...valid, title: "" }).success).toBe(
      false,
    );
    expect(
      announcementSchema.safeParse({ ...valid, message: "x".repeat(256) })
        .success,
    ).toBe(false);
  });
});
```

- [ ] **Step 2: Run it and confirm failure**

Run: `./node_modules/.bin/vitest run "src/routes/(app)/news/notify/schema.test.ts"`
Expected: FAIL because the schema file does not exist.

- [ ] **Step 3: Implement**

Add to `src/lib/utils/apiNames.ts`:

```ts
NOTIFICATION: {
  SEND: "notification:send",
},
```

Create `src/routes/(app)/news/notify/schema.ts`:

```ts
import { z } from "zod";

const linkSchema = z
  .string()
  .max(255)
  .default("")
  .refine(
    (link) =>
      link === "" ||
      (link.startsWith("/") && !link.startsWith("//")) ||
      /^https?:\/\//.test(link),
    "Länken måste vara en intern sökväg eller en http(s)-länk",
  );

export const announcementSchema = z.object({
  title: z.string().min(1).max(255),
  message: z.string().max(255).default(""),
  link: linkSchema,
});
export type AnnouncementSchema = z.infer<typeof announcementSchema>;
```

- [ ] **Step 4: Run the test again**

Run: `./node_modules/.bin/vitest run "src/routes/(app)/news/notify/schema.test.ts"`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add src/lib/utils/apiNames.ts "src/routes/(app)/news/notify/schema.ts" "src/routes/(app)/news/notify/schema.test.ts"
git commit -m "feat(notifications): add send permission and form schema"
```

---

### Task 4: Add the send page, entry point, and notification icon

**Files:**

- Create: `src/routes/(app)/news/notify/+page.server.ts`
- Create: `src/routes/(app)/news/notify/+page.svelte`
- Modify: `src/routes/(app)/news/+page.svelte`
- Modify: `src/routes/(app)/notifications/NotificationItem.svelte`
- Modify: `src/routes/(app)/settings/+page.svelte`
- Modify: `src/translations/sv.json`
- Modify: `src/translations/en.json`

**Interfaces:**

- Consumes: `announcementSchema`, `apiNames.NOTIFICATION.SEND`, `sendNotification({ sendToAll: true })`.
- Produces: `GET /news/notify` page data `{ form, recipientCount, pushCount }`; POST action `?/send`.

- [ ] **Step 1: Implement the server route**

`+page.server.ts`:

```ts
import { fail } from "@sveltejs/kit";
import type { Actions, PageServerLoad } from "./$types";
import { message, superValidate } from "sveltekit-superforms/server";
import { zod4 } from "sveltekit-superforms/adapters";
import apiNames from "$lib/utils/apiNames";
import { authorize } from "$lib/utils/authorization";
import authorizedPrismaClient from "$lib/server/authorizedPrisma";
import sendNotification from "$lib/utils/notifications";
import {
  NotificationSettingType,
  NotificationType,
} from "$lib/utils/notifications/types";
import * as m from "$paraglide/messages";
import { announcementSchema } from "./schema";

export const load: PageServerLoad = async ({ locals }) => {
  authorize(apiNames.NOTIFICATION.SEND, locals.user);

  const setting = {
    some: { type: NotificationSettingType.ANNOUNCEMENT },
  };
  const [recipientCount, pushCount] = await Promise.all([
    authorizedPrismaClient.member.count({
      where: { subscriptionSettings: setting },
    }),
    authorizedPrismaClient.member.count({
      where: {
        subscriptionSettings: {
          some: {
            type: NotificationSettingType.ANNOUNCEMENT,
            pushNotification: true,
          },
        },
      },
    }),
  ]);

  return {
    recipientCount,
    pushCount,
    form: await superValidate(zod4(announcementSchema)),
  };
};

export const actions: Actions = {
  send: async ({ request, locals }) => {
    authorize(apiNames.NOTIFICATION.SEND, locals.user);
    const form = await superValidate(request, zod4(announcementSchema));
    if (!form.valid) return fail(400, { form });

    try {
      await sendNotification({
        title: form.data.title,
        message: form.data.message,
        link: form.data.link,
        type: NotificationType.ANNOUNCEMENT,
        sendToAll: true,
      });
    } catch (error) {
      console.error("Failed to send announcement", error);
      return message(form, {
        message: m.news_notify_failed(),
        type: "error",
      });
    }

    return message(form, {
      message: m.news_notify_sent(),
      type: "success",
    });
  },
};
```

- [ ] **Step 2: Implement the form page**

`+page.svelte` uses `superForm(data.form, { id: "notify-form" })`, `Input`,
`Label`, `Button`, `AlertDialog`, and `Megaphone` from `@lucide/svelte`.
Render title, message, link, a preview card with the megaphone icon, recipient
counts, and an `AlertDialog.Action type="submit" form="notify-form"` with the
confirmation text. Disable the trigger when `data.recipientCount === 0`.
Show `$errors` under each field and a spinner while `$delayed`.

- [ ] **Step 3: Add the entry point on `/news`**

Import `Megaphone` and add next to the create button:

```svelte
{#if isAuthorized(apiNames.NOTIFICATION.SEND, data.user)}
  <a href="/news/notify">
    <Button variant="outline"
      ><Megaphone class="size-4" />{m.news_notify_send()}</Button
    >
  </a>
{/if}
```

- [ ] **Step 4: Show a megaphone icon for announcements in the list**

In `NotificationItem.svelte`, if `notification.type === NotificationType.ANNOUNCEMENT`
render a circular primary-tinted megaphone icon in the existing `w-12` slot;
otherwise keep `MemberAvatars`.

- [ ] **Step 5: Add the settings label**

In `src/routes/(app)/settings/+page.svelte`, add
`ANNOUNCEMENT: m.setting_announcement` to `notificationText`.

- [ ] **Step 6: Add translations**

Add matching keys to both translation files:
`setting_announcement`, `news_notify_send`, `news_notify_description`,
`news_notify_title`, `news_notify_message`, `news_notify_link`,
`news_notify_linkPlaceholder`, `news_notify_recipients`,
`news_notify_allMembers`, `news_notify_pushRecipients`,
`news_notify_preview`, `news_notify_confirmTitle`,
`news_notify_confirmDescription`, `news_notify_sent`, `news_notify_failed`,
`news_notify_noRecipients`.

- [ ] **Step 7: Format, lint, and type-check**

```bash
./node_modules/.bin/prettier --write \
  "src/routes/(app)/news/notify" \
  "src/routes/(app)/news/+page.svelte" \
  "src/routes/(app)/notifications/NotificationItem.svelte" \
  "src/routes/(app)/settings/+page.svelte" \
  src/translations/sv.json src/translations/en.json
./node_modules/.bin/eslint \
  "src/routes/(app)/news/notify" \
  "src/routes/(app)/news/+page.svelte" \
  "src/routes/(app)/notifications/NotificationItem.svelte" \
  "src/routes/(app)/settings/+page.svelte"
./node_modules/.bin/svelte-kit sync
./node_modules/.bin/svelte-check --tsconfig ./tsconfig.json
```

Expected: no errors.

- [ ] **Step 8: Commit**

```bash
git add "src/routes/(app)/news/notify" "src/routes/(app)/news/+page.svelte" \
  "src/routes/(app)/notifications/NotificationItem.svelte" \
  "src/routes/(app)/settings/+page.svelte" \
  src/translations/sv.json src/translations/en.json
git commit -m "feat(notifications): add announcement composer"
```

---

### Task 5: Backfill the setting for existing members

**Files:**

- Create: `src/database/prisma/migrations/20261201120000_add_announcement_subscription/migration.sql`

- [ ] **Step 1: Write the migration**

```sql
INSERT INTO subscription_settings (member_id, type, push_notification)
SELECT id, 'ANNOUNCEMENT', true FROM members
ON CONFLICT (member_id, type) DO NOTHING;
```

- [ ] **Step 2: Apply it to the local dev database only**

```bash
docker exec dsek-db psql -U postgres -d dsek -c \
  "INSERT INTO subscription_settings (member_id, type, push_notification)
   SELECT id, 'ANNOUNCEMENT', true FROM members
   ON CONFLICT (member_id, type) DO NOTHING;"
```

Expected: `INSERT 0 102` (or the current member count).

- [ ] **Step 3: Verify the app sees recipients**

```bash
docker exec dsek-db psql -U postgres -d dsek -c \
  "SELECT count(*) FROM subscription_settings WHERE type = 'ANNOUNCEMENT';"
```

Expected: one row per member.

- [ ] **Step 4: Commit**

```bash
git add src/database/prisma/migrations/20261201120000_add_announcement_subscription/migration.sql
git commit -m "feat(notifications): enable announcements for existing members"
```

---

### Task 6: End-to-end verification

**Files:** none.

- [ ] **Step 1: Run the focused tests**

```bash
./node_modules/.bin/vitest run \
  src/lib/utils/notifications/types.test.ts \
  src/lib/utils/notifications/index.test.ts \
  "src/routes/(app)/news/notify/schema.test.ts"
```

Expected: PASS.

- [ ] **Step 2: Run the translation check**

```bash
./dev/check_translations.sh
```

Expected: exit 0.

- [ ] **Step 3: Start a dev server and check the page**

```bash
./node_modules/.bin/vite dev --port 5176 --host 127.0.0.1
```

Open `/news` while signed in. Expected:

- "Skicka notis" appears next to "+ Skapa nyhet".
- `/news/notify` shows the recipient count and a disabled button if zero.
- Confirmation shows the push count.
- Sending creates an in-app notification for the signed-in member and shows a
  success toast.
- The notification list shows a megaphone icon for the announcement.

- [ ] **Step 4: Commit any verification fixes**

Only if step 3 required changes; otherwise nothing to commit.
