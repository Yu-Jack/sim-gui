export function extractApiError(err: unknown, fallback: string): string {
  if (err && typeof err === 'object' && 'response' in err) {
    const resp = (err as { response?: { data?: unknown } }).response;
    if (typeof resp?.data === 'string' && resp.data.trim() !== '') {
      return resp.data;
    }
  }
  return fallback;
}
