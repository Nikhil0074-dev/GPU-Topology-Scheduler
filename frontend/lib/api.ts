export async function api<T>(url: string, body?: unknown): Promise<T> {
  const token = sessionStorage.getItem('token');
  const r = await fetch(url, {
    method: body ? 'POST' : 'GET',
    body: body ? JSON.stringify(body) : undefined,
    headers: token ? { Authorization: `Bearer ${token}` } : {},
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}
