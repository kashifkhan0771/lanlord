let csrf = null;

export class APIError extends Error {
  constructor(message, code, status) {
    super(message);
    this.code = code;
    this.status = status;
  }
}

async function token() {
  if (!csrf) {
    const res = await fetch("/api/v1/session");
    csrf = (await res.json()).csrf;
  }
  return csrf;
}

// api calls the Lanlord API and returns the decoded JSON, or null for an
// empty reply. Errors throw APIError with the server's code.
export async function api(method, path, body) {
  const opts = { method, headers: {} };
  if (method !== "GET") opts.headers["X-Lanlord-CSRF"] = await token();
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  const res = await fetch("/api/v1" + path, opts);
  if (res.status === 204) return null;
  const data = await res.json().catch(() => null);
  if (!res.ok) throw new APIError(data?.error || res.statusText, data?.code, res.status);
  return data;
}
