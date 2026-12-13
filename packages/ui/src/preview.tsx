import { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { Ellipsis, Pencil, Pin, RotateCcw, Trash2 } from "lucide-react";
import {
  Button, Field, GlassTabs, IconButton, Menu, MenuItem, Row, Segmented, Select,
  Sheet, TabTrack, Toggle, ToolButton, ToolGroup, usePresence,
} from "./index";
import "../styles/index.css";
import "./preview.css";

// 示例状态只驱动预览，不连接桌面服务。
const themes = [{ id: "system", name: "自动" }, { id: "light", name: "浅色" }, { id: "dark", name: "深色" }];
const panels = ["变更", "文件", "终端", "浏览器"].map(name => ({ id: name, name }));
const tabs = ["main.go", "README.md", "go.mod"].map(name => ({ id: name, name }));

function Preview() {
  const [theme, setTheme] = useState("system");
  const [panel, setPanel] = useState("文件");
  const [enabled, setEnabled] = useState(true);
  const [open, setOpen] = useState(tabs);
  const [active, setActive] = useState(tabs[0]!.id);
  const [layer, setLayer] = useState<"menu" | "sheet" | null>(null);
  const menu = usePresence(layer === "menu" ? true : null);
  const sheet = usePresence(layer === "sheet" ? true : null);
  const close = () => setLayer(null);
  useEffect(() => { document.documentElement.dataset.theme = theme; }, [theme]);
  useEffect(() => {
    if (!layer) return;
    const escape = (e: KeyboardEvent) => { if (e.key === "Escape") close(); };
    window.addEventListener("keydown", escape);
    window.addEventListener("pointerdown", close);
    return () => {
      window.removeEventListener("keydown", escape);
      window.removeEventListener("pointerdown", close);
    };
  }, [layer]);
  return (
    <main>
      <header>
        <h1>Versta UI</h1>
        <Segmented value={theme} options={themes} onChange={setTheme} />
      </header>
      <h2>工具栏</h2>
      <section>
        <GlassTabs tabs={panels} active={panel} onSelect={setPanel} />
        <ToolGroup>
          <ToolButton title="更多" aria-expanded={layer === "menu"} onPointerDown={e => e.stopPropagation()}
            onClick={() => setLayer(layer === "menu" ? null : "menu")}><Ellipsis /></ToolButton>
        </ToolGroup>
        {menu.shown && (
          <Menu ref={menu.ref} hidden={menu.hidden} motion onPointerDown={e => e.stopPropagation()}>
            <MenuItem onClick={close}><Pencil />改名</MenuItem>
            <MenuItem onClick={close}><Pin />置顶</MenuItem>
            <hr />
            <MenuItem danger onClick={() => setLayer("sheet")}><Trash2 />删除…</MenuItem>
          </Menu>
        )}
      </section>
      <h2>标签页</h2>
      <section>
        {open.length > 0 && <TabTrack tabs={open} active={active} closeTitle="关闭" onSelect={setActive}
          onClose={id => {
            const next = open.filter(tab => tab.id !== id);
            setOpen(next);
            if (id === active && next.length) setActive(next[0]!.id);
          }} />}
        <IconButton title="恢复标签页" onClick={() => setOpen(tabs)}><RotateCcw /></IconButton>
      </section>
      <h2>表单与弹窗</h2>
      <div className="form">
        <Row title="名称"><Field aria-label="名称" defaultValue="Versta" /></Row>
        <Row title="面板"><Select label="面板" value={panel} options={panels} onChange={setPanel} /></Row>
        <Row title="启用"><Toggle label="启用" on={enabled} onChange={setEnabled} /></Row>
        <Row title="操作"><Button primary disabled={!enabled} onClick={() => setLayer("sheet")}>打开确认框</Button></Row>
      </div>
      {sheet.shown && <>
        <div className="scrim m-scrim" hidden={sheet.hidden} />
        <Sheet role="alertdialog" aria-label="删除示例" ref={sheet.ref} hidden={sheet.hidden} onPointerDown={e => e.stopPropagation()}>
          <h3>删除示例？</h3>
          <p>仅预览确认框，不会删除任何数据。</p>
          <div className="sbtns">
            <Button autoFocus onClick={close}>取消</Button>
            <Button danger onClick={close}>删除</Button>
          </div>
        </Sheet>
      </>}
    </main>
  );
}

createRoot(document.getElementById("root")!).render(<Preview />);
