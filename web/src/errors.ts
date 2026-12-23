export type FailureKind = "uncertain" | "permission" | "connection" | "business";

function stripAnsi(text: string): string {
  return text
    // Bounded OSC/DCS/SOS/PM/APC (7-bit ESC ]/P/X/^/_ and 8-bit C1):
    // terminate on BEL, ST (ESC \ or U+009C), and NEVER swallow across newlines.
    .replace(/(?:\x1b[\]PX^_]|[\u0090\u0098\u009d-\u009f])[^\x07\x1b\u009c\n]{0,4096}(?:\x07|\x1b\\|\u009c)?/g, "")
    // Bounded CSI (7-bit ESC [ and 8-bit U+009B):
    // parameter bytes 0x30-0x3f, intermediate bytes 0x20-0x2f, optional final byte 0x40-0x7e.
    .replace(/(?:\x1b\[|\u009b)[\x30-\x3f]*[\x20-\x2f]*[\x40-\x7e]?/g, "")
    // ESC intermediate sequences (e.g. \x1b(B, \x1b)0, \x1b#8) and 2-byte ESC sequences.
    .replace(/\x1b[\x20-\x2f]+[\x30-\x7e]?/g, "")
    .replace(/\x1b[\x30-\x7e]?/g, "");
}

export function redact(text: string): string {
  // Strip display escapes before masking credentials, including those
  // whose key and value were separated by terminal color sequences.
  return stripAnsi(text)
    .replace(/(authorization\s*:\s*(?:bearer|basic)\s+)[^\s,]+/gi, "$1•••")
    .replace(/(bearer\s+|\bsk-)[\w.+/=-]+/gi, "$1•••")
    .replace(/(["']?(?:api[_-]?key|access_token|refresh_token|token|password|secret|authorization)["']?\s*[:=]\s*)(?:"[^"]*"|'[^']*'|[^\s&,}]+)/gi, "$1•••")
    .replace(/(https?:\/\/)[^\s/]+@/gi, "$1•••@");
}

function classifyCode(code: string): FailureKind | null {
  switch (code.toLowerCase()) {
    case "uncertain":
    case "timeout":
      return "uncertain";
    case "permission":
    case "forbidden":
      return "permission";
    case "disconnected":
    case "offline":
    case "not_connected":
    case "connection":
      return "connection";
    default:
      return null;
  }
}

export function failure(error: unknown): { kind: FailureKind; message: string } {
  let raw: string;
  let message: string;
  let code = "";

  if (error instanceof Error) {
    raw = error.message;
    message = raw;
  } else if (typeof error === "object" && error !== null) {
    const obj = error as { code?: unknown; message?: unknown; error?: { code?: unknown; message?: unknown } };
    const inner = typeof obj.error === "object" && obj.error !== null ? obj.error : obj;
    if (typeof inner.code === "string") code = inner.code;
    message = typeof inner.message === "string" ? inner.message : String(error);
    raw = code ? `${code}: ${message}` : message;
  } else {
    raw = String(error);
    message = raw;
  }

  try {
    const data = JSON.parse(raw);
    if (typeof data?.error?.code === "string") code = data.error.code;
    else if (typeof data?.code === "string") code = data.code;
    if (typeof data?.error?.message === "string") message = data.error.message;
    else if (typeof data?.message === "string") message = data.message;
  } catch { /* plain bridge error */ }

  const kind: FailureKind =
    (code && classifyCode(code)) ||
    (/timeout|timed out|uncertain|unconfirmed|结果未知|结果待核对|未确认|不确定|超时/i.test(raw) ? "uncertain"
      : /permission|forbidden|\b403\b|权限/i.test(raw) ? "permission"
      : /not connected|offline|disconnect|connection\s+(?:closed|lost|reset|refused|dropped|interrupted)|network|bridge|未连接|连接中断|连接已断开|连接断开|已离线/i.test(raw) ? "connection"
      : "business");

  return { kind, message: redact(message) };
}
