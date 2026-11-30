export function redactText(value: string): string {
  return value.replace(/\bBearer\s+[^\s"'<>]+/gi, 'Bearer [REDACTED]')
    .replace(/((?:api[_-]?key|access[_-]?token|refresh[_-]?token|password|client[_-]?secret|authorization|cookie)["']?\s*[=:]\s*["']?)[^\s,"';&<>]+/gi, '$1[REDACTED]')
    .replace(/\bsk-[A-Za-z0-9_-]{12,}\b/g, '[REDACTED]')
    .replace(/([?&](?:token|api_key|key|password|secret|access_token)=)[^&#\s"']+/gi, '$1[REDACTED]')
}
export function redact<T>(value: T): T {
  if (typeof value === 'string') return redactText(value) as T
  if (Array.isArray(value)) return value.map(redact) as T
  if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([key, child]) => [key,
    /^(authorization|proxyauthorization|cookie|setcookie|password|passwd|apikey|xapikey|token|accesstoken|refreshtoken|clientsecret|secret|signingkey)$/.test(key.toLowerCase().replace(/[-_.]/g, '')) ? '[REDACTED]' : redact(child)])) as T
  return value
}
export function errorInfo(value: unknown) {
  const error = value as Error & { status?: number; request_id?: string; body?: unknown }
  return redact({ type: error?.name || typeof value, message: error?.message || String(value), stacktrace: error?.stack,
    httpStatus: error?.status, requestId: error?.request_id, details: error?.body, cause: error?.cause ? String(error.cause) : undefined })
}
