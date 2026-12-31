import { createContext } from "react";

export type Values = Record<string, number>;
export type Choice = { identity?: string; edited?: boolean; values: Values };
export type Selections = Map<string, Map<string, Choice>>;

export const PanelSelections = createContext<Selections | null>(null);
export const PanelIdentity = createContext<string | undefined>(undefined);
