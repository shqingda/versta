import { part } from "../part";

// Account and project rows only need the searchable list after a click.
export const AgentMenu = part(() => import("./AgentMenu").then(m => m.AgentMenu));
