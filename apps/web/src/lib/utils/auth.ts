import { PUBLIC_GO_BACKEND_URL } from "$env/static/public";

// Logging in and out are full-page navigations to the Go backend's
// /auth/login and /auth/logout (apps/api/internal/auth), which owns the
// session.
export function signIn() {
  const returnTo = `${window.location.pathname}${window.location.search}`;
  window.location.href = `${PUBLIC_GO_BACKEND_URL}/auth/login?returnTo=${encodeURIComponent(returnTo)}`;
}

// Logging out is a POST, so another site can't log a member out by
// linking to it; a form submission is still a full-page navigation.
export function signOut() {
  const form = document.createElement("form");
  form.method = "POST";
  form.action = `${PUBLIC_GO_BACKEND_URL}/auth/logout`;
  document.body.appendChild(form);
  form.submit();
}
