/**
 * terminalFont is the CSS for a terminal in font. The icons of a prompt such
 * as starship's are in few fonts: those that have them fill in for it, when
 * the user has one installed.
 */
export const terminalFont = (font: string) =>
  `"${font}", "Symbols Nerd Font Mono", "Symbols Nerd Font", "JetBrains Mono", "JetBrains Mono NL", var(--font-mono)`;
