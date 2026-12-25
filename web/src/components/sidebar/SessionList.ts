import { type SessionRow } from "../../mygo";

export function groupSessions(rows: SessionRow[]) {
  const waiting = rows.filter((r) => r.group === "waiting");
  const recent = rows.filter((r) => r.group === "recent" || r.group === "running");
  const snoozed = rows.filter((r) => r.group === "snoozed");
  const archived = rows.filter((r) => r.group === "archived");
  // No-project conversations live in their own clean section; project sessions are grouped by folder.
  const general = recent.filter((r) => !r.project);
  const byProject: { project: string; cwd: string; rows: SessionRow[] }[] = [];
  for (const r of recent) {
    if (!r.project) continue;
    const at = byProject.find((g) => g.cwd === r.cwd);
    if (at) at.rows.push(r);
    else byProject.push({ project: r.project, cwd: r.cwd, rows: [r] });
  }
  return { waiting, snoozed, archived, general, byProject };
}
