import { bi } from "../../prefs";
import { Ellipsis, Minus, Plus } from "lucide-react";
import { useState } from "react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { type SettingsView, Versta } from "../../mygo";
import { Button, GlassTabs, IconButton, Row, Toggle, ToolButton, ToolGroup } from "@versta/ui";
import { Group } from "./common";
import { type ExtensionForm, ExtensionSheet } from "./ExtensionSheet";

/** 当前页签和弹窗里正在填的表单都只影响显示，所以留在页面，不进 Go。 */
type ExtTab = "mcp" | "skills" | "agents" | "hooks" | "plugins";

export function Extensions({ s }: { s: SettingsView }) {
  const [tab, setTab] = useState<ExtTab>("mcp");
  const [form, setForm] = useState<ExtensionForm | null>(null);
  const tabs: { id: ExtTab; name: string }[] = [
    { id: "mcp", name: "MCP" },
    { id: "skills", name: t.skills() },
    { id: "agents", name: t.agentsTab() },
    { id: "hooks", name: t.hooksTab() },
    { id: "plugins", name: t.pluginsTab() },
  ];
  const adds: Partial<Record<ExtTab, ExtensionForm["kind"]>> = { mcp: "mcp", hooks: "hook", plugins: "plugin" };
  const add = adds[tab];
  const scoped = (name: string, scope: string) => (
    <>
      {name} <span className="l2" style={{ fontSize: 12 }}>{scope}</span>
    </>
  );
  return (
    <>
      <ExtensionSheet form={form} s={s} onClose={() => setForm(null)} />
      <div className="exttabs">
        <GlassTabs tabs={tabs} active={tab} onSelect={setTab} />
        {add && (
          <ToolGroup>
            <ToolButton title={add === "mcp" ? t.addServer() : add === "hook" ? t.addHook() : t.installPlugin()} onClick={() => setForm({ kind: add })}>
              <Plus />
            </ToolButton>
          </ToolGroup>
        )}
      </div>
      {tab === "mcp" && (
        <Group foot={t.mcpNote()}>
          {s.mcp.length === 0 && <Row title={<span className="l2">{t.noServers()}</span>} />}
          {s.mcp.map((m) => (
            <Row key={m.name + m.scope} title={scoped(m.name, m.scope)} sub={<span className="mono ell" style={{ display: "block" }}>{m.target}</span>}>
              {m.failed ? (
                <details className="mcp-failure">
                  <summary>{bi("连接失败", "Connection failed")}</summary>
                  <div>{m.status}</div>
                </details>
              ) : <span className={`stat ${m.tone ?? ""}`}>{m.status}</span>}
              {m.login && (
                <Button small onClick={() => act(Versta.loginMCP(m.name))}>
                  {t.mcpSignIn()}
                </Button>
              )}
              {m.loginUrl && (
                <Button small onClick={() => act(Versta.openLink(m.loginUrl ?? ""))}>
                  {t.openSignInPage()}
                </Button>
              )}
              {(m.idle || m.failed) && (
                <Button small onClick={() => act(Versta.retryMCP(m.name))}>
                  {m.idle ? t.connectIt() : t.retry()}
                </Button>
              )}
              {m.untrusted ? (
                <Button small onClick={() => act(Versta.trustMCP(m.name, true))}>
                  {t.trustServer()}
                </Button>
              ) : (
                <span className="hov">
                  <button className="rm" title={t.removeServer()} onClick={() => act(Versta.removeMCP(m.name, !!m.project))}>
                    <Minus />
                  </button>
                </span>
              )}
            </Row>
          ))}
        </Group>
      )}
      {tab === "skills" && (
        <Group>
          {s.skills.length === 0 && <Row title={<span className="l2">{t.noSkills()}</span>} />}
          {s.skills.map((k) => (
            <Row key={k.name + k.scope} title={scoped(k.name, k.scope)} sub={k.description}>
              <Toggle on={k.enabled} label={k.name} onChange={(on) => act(Versta.toggleSkill(k.name, on))} />
            </Row>
          ))}
        </Group>
      )}
      {tab === "agents" && (
        <Group foot={t.agentsNote()}>
          {s.agents.length === 0 && <Row title={<span className="l2">{t.noAgents()}</span>} />}
          {s.agents.map((a) => (
            <Row key={a.name + a.scope} title={scoped(a.name, a.scope)} sub={a.description}>
              <span className="l2" style={{ fontSize: 12 }}>{a.model ? `${a.kind} · ${a.model}` : a.kind}</span>
            </Row>
          ))}
        </Group>
      )}
      {tab === "hooks" && (
        <Group foot={s.hooksError || t.hooksNote()}>
          {s.hooks.length === 0 && <Row title={<span className="l2">{t.noHooks()}</span>} />}
          {s.hooks.map((h, i) => (
            <Row
              key={i}
              title={scoped(h.matcher ? `${h.event} · ${h.matcher}` : h.event, h.scope)}
              sub={
                // 等用户同意的命令要完整显示，不能看不全就启用。
                <span className={h.untrusted ? "mono" : "mono ell"} style={h.untrusted ? { display: "block", whiteSpace: "pre-wrap", overflowWrap: "anywhere" } : { display: "block" }}>
                  {h.command}
                </span>
              }
            >
              {h.untrusted && (
                <>
                  <span className="stat warn">{t.mcpUntrusted()}</span>
                  <Button small onClick={() => act(Versta.trustHook(h.event, h.matcher ?? "", h.command))}>
                    {t.trustServer()}
                  </Button>
                </>
              )}
              {h.id && !h.untrusted && (
                <span className="hov">
                  <IconButton title={t.editHook()} onClick={() => setForm({ kind: "hook", hook: h })}>
                    <Ellipsis />
                  </IconButton>
                  <button className="rm" title={t.removeIt()} onClick={() => act(Versta.saveHook(h.id!, h.event, h.matcher ?? "", "", !!h.project))}>
                    <Minus />
                  </button>
                </span>
              )}
            </Row>
          ))}
        </Group>
      )}
      {tab === "plugins" && (
        <Group foot={s.pluginsError || t.pluginsNote()}>
          {s.plugins.length === 0 && <Row title={<span className="l2">{t.noPlugins()}</span>} />}
          {s.plugins.map((p) => (
            <Row
              key={p.name}
              title={scoped(p.version ? `${p.name} ${p.version}` : p.name, p.scope)}
              sub={[p.description, p.detail].filter(Boolean).join(" — ") || undefined}
            >
              <span className="hov">
                <button className="rm" title={t.removeIt()} onClick={() => act(Versta.removePlugin(p.name))}>
                  <Minus />
                </button>
              </span>
              <Toggle on={p.enabled} label={p.name} onChange={(on) => act(Versta.togglePlugin(p.name, on))} />
            </Row>
          ))}
        </Group>
      )}
    </>
  );
}
