// Display order of the meeting list (upstream #1593). Meeting folders are
// hand-named, so names are normalized for case and separators.

type NamedMeeting = { name: string };

function normalizeName(name: string) {
  const lower = name.trim().toLowerCase();
  return lower.replace(/[^a-z0-9]+/g, "-");
}

type MeetingRank = { base: number; position: number };

function guildMeetingRank(name: string): MeetingRank {
  const normalized = normalizeName(name);
  const extras = normalized.match(/-extra/g)?.length ?? 0;
  const base = normalized.replace(/-extra/g, "");

  // HTM1, HTM-val, HTM2 ... become bases 10, 15, 20.
  const htm = /^htm-?(\d+)$/.exec(base);
  if (htm) return { base: Number(htm[1]) * 10, position: extras };
  if (base === "htm-val") return { base: 15, position: extras };

  // VTM1 and bare VTM are the first spring meeting; extras follow it.
  const vtm = /^vtm-?(\d*)$/.exec(base);
  if (vtm) return { base: 0, position: (Number(vtm[1]) || 1) - 1 + extras };

  return { base: -1, position: 0 };
}

const trailingNumber = (name: string) =>
  Number(name.match(/(\d+)\s*$/)?.[1] ?? -1);

/** Newest first by the name's trailing number (S10 before S9). */
export function compareMeetingNumbers(
  a: NamedMeeting,
  b: NamedMeeting,
): number {
  return trailingNumber(b.name) - trailingNumber(a.name);
}

/** Newest first: HTM2, HTM-val, HTM1, then VTM; extras after their base. */
export function compareGuildMeetings(a: NamedMeeting, b: NamedMeeting): number {
  const rankA = guildMeetingRank(a.name);
  const rankB = guildMeetingRank(b.name);
  return rankB.base - rankA.base || rankB.position - rankA.position;
}
