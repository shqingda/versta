import { createContext, useContext, type RefObject } from "react";

export interface ComposerActions {
  session: string;
  appendSelection(text: string): void;
  attachFiles(): void;
}

export const ComposerTarget = createContext<RefObject<ComposerActions | null> | null>(null);

export function useComposerActions(session?: string) {
  const target = useContext(ComposerTarget);
  return () => session && target?.current?.session === session ? target.current : undefined;
}
