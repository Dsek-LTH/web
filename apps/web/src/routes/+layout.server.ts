import { loadFlash } from "sveltekit-flash-message/server";
import { getSeasonalEffect } from "$lib/utils/seasonalEffects";
/**
 * Load the form flash message.
 * Propagates the user and member to the page data.
 */
export const load = loadFlash(async ({ locals }) => {
  const { user, member, isApp, appInfo, theme } = locals;

  return {
    user,
    member,
    theme,
    isBirthday: member?.birthdayToday ?? false,
    seasonalEffect: getSeasonalEffect(new Date()),
    /**
     * isApp is true when the page is rendered within the native app. This
     * differs from using breakpoint modifiers as the site should look and
     * function differently when it is open in a mobile browser and when
     * it is open in the app.
     */
    isApp,
    /** appInfo contains information about the running app, for example the insets for the safe area. */
    appInfo,
  };
});
