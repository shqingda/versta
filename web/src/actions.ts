// actions: the page's calls to Go. A call's failure is already in the view
// (app.error), which Go sets; here it is only kept from being unhandled.

/** act runs a call to Go for what the user did. */
export function act(call: Promise<unknown>): void {
  call.catch((e: unknown) => {
    if (import.meta.env.DEV) console.debug("versta:", e);
  });
}
