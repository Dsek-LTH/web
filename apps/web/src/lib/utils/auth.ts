import { PUBLIC_GO_BACKEND_URL } from "$env/static/public";

// Logging in and out are full-page redirects to the Go backend's
// /auth/login and /auth/logout (apps/api/internal/auth), which owns the
// session.
export function signIn() {
  const returnTo = `${window.location.pathname}${window.location.search}`;
  window.location.href = `${PUBLIC_GO_BACKEND_URL}/auth/login?returnTo=${encodeURIComponent(returnTo)}`;
}

export function signOut() {
  window.location.href = `${PUBLIC_GO_BACKEND_URL}/auth/logout`;
}
