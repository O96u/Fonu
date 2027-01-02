// Only the exact fnOS mount is special. Never take an origin from the query.
export function adminBase(pathname: string) {
  return /^\/app\/fonu(?:\/|$)/.test(pathname) ? '/app/fonu' : ''
}

export const adminPrefix = adminBase(window.location.pathname)
