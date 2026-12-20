export function redact(text: string) {
  return text
    .replace(/(authorization\s*:\s*(?:bearer|basic)\s+)[^\s,]+/gi, "$1•••")
    .replace(/(bearer\s+|\bsk-)[\w.+/=-]+/gi, "$1•••")
    .replace(/(["']?(?:api[_-]?key|access_token|refresh_token|token|password|secret|authorization)["']?\s*[:=]\s*)(?:"[^"]*"|'[^']*'|[^\s&,}]+)/gi, "$1•••")
    .replace(/(https?:\/\/)[^\s/]+@/gi, "$1•••@");
}

export function failure(error: unknown) {
  const raw = error instanceof Error ? error.message : String(error);
  let message = raw;
  try {
    const data = JSON.parse(raw);
    if (typeof data?.error?.message === "string") message = data.error.message;
  } catch { /* plain bridge error */ }
  const kind = /timeout|timed out|uncertain|超时|结果未知/i.test(raw) ? "uncertain"
    : /permission|forbidden|403|权限/i.test(raw) ? "permission"
    : /offline|disconnect|network|bridge|连接中断/i.test(raw) ? "connection" : "business";
  return { kind, message: redact(message) };
}
