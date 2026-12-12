// keys: who a key press is for.

/**
 * composing is the input method taking the key. WebKit ends a composition
 * before the key that ended it, which then says isComposing: false; its
 * keyCode still says so.
 */
export function composing(e: { isComposing: boolean; keyCode: number }): boolean {
  return e.isComposing || e.keyCode === 229;
}

/** covered is a sheet, the palette or a menu being open over the page. */
export function covered(): boolean {
  return !!document.querySelector(".scrim:not([hidden]), .pop:not([hidden]):not([role=status])");
}
