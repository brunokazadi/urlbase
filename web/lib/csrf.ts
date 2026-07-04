// CSRF double-submit (R13): cookie-authenticated requests must mirror the
// urlbase_csrf cookie into the X-CSRF-Token header on unsafe methods. The
// guard in apid rejects mismatched/missing tokens for signed-in users;
// anonymous requests carry no ambient credential and are exempt.

const csrfCookie = /urlbase_csrf=([^;]+)/;

/** Reads the CSRF cookie and returns the header to merge into a fetch call. */
export function csrfHeader(): Record<string, string> {
  const match = document.cookie.match(csrfCookie)?.[1];
  return match ? { "X-CSRF-Token": match } : {};
}
