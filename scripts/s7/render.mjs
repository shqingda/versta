import { build } from "vite";
import { createServer } from "node:http";
import { readFileSync } from "node:fs";
import { spawn } from "node:child_process";
import { once } from "node:events";

if (process.env.OGMA_OFFLINE !== "1") throw Error("offline only");
const root = process.env.HOME + "/renderer";
const exercise = readFileSync(new URL("frames.js", import.meta.url), "utf8");
const fixture = JSON.parse(readFileSync("web/src/testdata/palette.json"));
fixture.palette = null;
fixture.current.state = "running";
fixture.items = fixture.items.filter(i => ["agent_message","user_message"].includes(i.kind));
await build({
  logLevel: "error", build: { outDir: root, emptyOutDir: true },
  plugins: [{
    name: "versta-s7", enforce: "pre",
    transform(code, id) {
      if (id.endsWith("/web/src/state/store.ts")) {
        const anchor = "export async function start(): Promise<void> {";
        if (!code.includes(anchor)) throw Error("store entry changed");
        return code.replace(anchor, anchor + `
          set(fromView(${JSON.stringify(fixture)}));
          (${exercise})(set, getState, applyPatch).catch(e=>window.webkit.messageHandlers.sample.postMessage({error:String(e)}));
          return;
        `);
      }
      if (id.endsWith("/web/src/mygo.ts"))
        return code + "\nfor(const k of Object.keys(Versta)) Versta[k]=async()=>[]";
    },
  }],
});
const server = createServer((req, res) => {
  const file = req.url === "/" ? "/index.html" : req.url;
  if (!/^\/(index\.html|assets\/[\w.-]+)$/.test(file)) return res.writeHead(404).end();
  res.setHeader("Content-Security-Policy","default-src 'self'; connect-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'");
  res.setHeader("Content-Type", file.endsWith(".js") ? "text/javascript" : file.endsWith(".css") ? "text/css" : "text/html");
  res.end(readFileSync(root+file));
});
server.listen(0,"127.0.0.1");
await once(server,"listening");
try {
  for(let i=0;i<3;i++) {
    const child=spawn(process.env.HOME+"/webkit",["http://127.0.0.1:"+server.address().port+"/"],{stdio:"inherit"});
    const [code]=await once(child,"exit");
    if(code!==0) throw Error("WebKit probe exit "+code);
  }
} finally { server.close(); }
