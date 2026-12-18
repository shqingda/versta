import { part } from "../part";

/**
 * LazyReply loads Reply (and marked) on demand so empty-session startup and
 * the initial entry chunk stay lean.
 */
export const Reply = part(() => import("./Reply").then((m) => m.Reply));
