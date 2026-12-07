// mayWatchVideos only decides whether the song pages show their video
// links; the songs, links included, come from Go either way.

export function mayWatchVideos(
  user?: { roles?: string[] | null } | null,
): boolean {
  const roles = user?.roles ?? [];
  return roles.includes("C") || roles.includes("D") || roles.includes("VR/AR");
}
