import * as m from "$paraglide/messages";

const SENT_MESSAGES = [
  m.members_birthdayWishSent_1,
  m.members_birthdayWishSent_2,
  m.members_birthdayWishSent_3,
  m.members_birthdayWishSent_4,
  m.members_birthdayWishSent_5,
  m.members_birthdayWishSent_6,
  m.members_birthdayWishSent_7,
  m.members_birthdayWishSent_8,
  m.members_birthdayWishSent_9,
  m.members_birthdayWishSent_10,
] as const;

/** A random, festive confirmation shown to whoever sent the birthday wish. */
export const getBirthdayWishSentMessage = (random = Math.random) => {
  const index = Math.min(
    Math.floor(random() * SENT_MESSAGES.length),
    SENT_MESSAGES.length - 1,
  );
  return SENT_MESSAGES[index]!();
};
