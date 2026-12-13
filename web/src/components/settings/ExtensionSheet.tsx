import { useEffect, useState } from "react";
import { messages as t } from "../../locales";
import { usePresence } from "../../motion";
import { type HookRow, type SettingsView, Versta } from "../../mygo";
import { Segmented } from "../Controls";
import { Button, Field, SheetForm } from "../UI";

export type ExtensionForm = { kind: "mcp" | "hook" | "plugin"; hook?: HookRow };

/**
 * 添加 MCP 服务、添加或编辑 Hook、安装插件，共用一个弹窗。
 * a、b 的含义随类型变：MCP 是名称和地址，Hook 是匹配规则和命令，插件只用 a 存来源。
 */
export function ExtensionSheet({ form, s, onClose }: { form: ExtensionForm | null; s: SettingsView; onClose: () => void }) {
  const sheet = usePresence<ExtensionForm, HTMLFormElement>(form);
  const f = sheet.shown;
  const [a, setA] = useState("");
  const [b, setB] = useState("");
  const [event, setEvent] = useState("PreToolUse");
  const [project, setProject] = useState(false);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!form) return;
    setA(form.hook?.matcher ?? "");
    setB(form.hook?.command ?? "");
    setEvent(form.hook?.event ?? "PreToolUse");
    setProject(!!form.hook?.project);
    setErr("");
    setBusy(false);
  }, [form]);
  if (!f) return null;
  const title = f.kind === "mcp" ? t.addServer() : f.kind === "plugin" ? t.installPlugin() : f.hook ? t.editHook() : t.addHook();
  const ready = f.kind === "mcp" ? a.trim() && b.trim() : f.kind === "hook" ? b.trim() : a.trim();
  const submit = () => {
    if (!ready || busy) return;
    const call =
      f.kind === "mcp"
        ? Versta.addMCP(a, b, project)
        : f.kind === "plugin"
          ? Versta.installPlugin(a, project)
          : Versta.saveHook(f.hook?.id ?? "", event, a, b, project);
    setBusy(true);
    call.then(onClose, (e: unknown) => {
      setBusy(false);
      setErr(e instanceof Error ? e.message : String(e));
    });
  };
  return (
    <SheetForm
      wide className="extform"
      ref={sheet.ref}
      hidden={sheet.hidden}
      onDismiss={onClose}
      aria-label={title}
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <h4>{title}</h4>
      {f.kind === "mcp" && (
        <>
          <div className="lbl">{t.nameLabel()}</div>
          <Field className="name" autoFocus value={a} onChange={(e) => setA(e.target.value)} placeholder="github" />
          <div className="lbl">{t.serverTarget()}</div>
          <Field className="name mono" value={b} onChange={(e) => setB(e.target.value)} placeholder={t.serverTargetHint()} />
        </>
      )}
      {f.kind === "hook" && (
        <>
          <div className="lbl">{t.hookEvent()}</div>
          <div className="name">
            <Segmented value={event} options={s.hookEvents} onChange={setEvent} />
          </div>
          <div className="lbl">{t.hookMatcher()}</div>
          <Field className="name mono" value={a} onChange={(e) => setA(e.target.value)} placeholder="shell" />
          <div className="lbl">{t.hookCommand()}</div>
          <Field className="name mono" autoFocus value={b} onChange={(e) => setB(e.target.value)} />
        </>
      )}
      {f.kind === "plugin" && (
        <>
          <div className="lbl">{t.pluginSource()}</div>
          <Field className="name mono" autoFocus value={a} onChange={(e) => setA(e.target.value)} placeholder={t.pluginSourceHint()} />
        </>
      )}
      {!f.hook && (
        <label className="chk">
          <input type="checkbox" checked={project} onChange={(e) => setProject(e.target.checked)} />
          {t.forThisProject()}
        </label>
      )}
      <div className="sbtns">
        {err && <span className="hint bad">{err}</span>}
        <Button type="button" onClick={onClose}>
          {t.cancel()}
        </Button>
        <Button type="submit" primary disabled={!ready || busy}>
          {f.kind === "plugin" ? t.installIt() : f.kind === "hook" && f.hook ? t.saveIt() : t.addIt()}
        </Button>
      </div>
    </SheetForm>
  );
}
