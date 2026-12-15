import { useEffect, useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { Versta, type LoginEntry, type ProviderRow } from "../mygo";
import { messages as t } from "../locales";
import { Button, Field, Sheet, usePresence } from "@versta/ui";
import { bi } from "../prefs";
import { act } from "../actions";
import { FormBones } from "./Bones";

/**
 * AddAccount is the sheet an account is added from: pick a provider, then
 * sign in or paste a key. While a sign-in runs it says what to do in the
 * browser, and closing it gives the sign-in up.
 */
export function AddAccount({ open, s, onClose }: { open: boolean; s: LoginEntry & { accounts?: unknown[] }; onClose: () => void }) {
  const [pick, setPick] = useState<ProviderRow | null>(null);
  const [key, setKey] = useState("");
  const sheet = usePresence(open ? true : null);
  const accounts = s.accounts?.length ?? 0;
  const [had, setHad] = useState(accounts);
  // A new account closes the sheet.
  useEffect(() => {
    if (accounts > had && open) close();
    setHad(accounts);
  }, [accounts]);
  const close = () => {
    if (s.signIn) act(Versta.cancelLogin());
    setPick(null);
    setKey("");
    onClose();
  };
  if (!sheet.shown) return null;
  const subs = s.providers.filter((p) => p.logins.length > 0);
  const keys = s.providers.filter((p) => p.logins.length === 0);
  const list = (head: string, ps: ProviderRow[]) => (
    <>
      <div className="lbl">{head}</div>
      <div className="form plist">
        {ps.map((p) => (
          <button key={p.id} className="fr" onClick={() => setPick(p)}>
            <span className="t">{p.name}</span>
            <span className="grow" />
            <ChevronRight />
          </button>
        ))}
      </div>
    </>
  );
  const url = s.signIn?.codeUrl || s.signIn?.url || "";
  const body = s.signIn ? (
    <div className="signin">
      <p className="t">{t.signingIn(s.signIn.name)}</p>
      <SignInLink key={url} url={url} code={s.signIn.code} />
      {s.signIn.err && <p className="s bad">{t.signInFailed(s.signIn.err)}</p>}
    </div>
  ) : pick ? (
    <>
      <button className="back" onClick={() => setPick(null)}>
        <ChevronLeft />
        {pick.name}
      </button>
      {pick.logins.length > 0 && (
        <div className="form plist">
          {pick.logins.map((m) => (
            <button key={m.id} className="fr" onClick={() => act(Versta.login(pick.id, m.id, "", false))}>
              <span className="t">{m.name}</span>
            </button>
          ))}
          {pick.device && (
            <button className="fr" onClick={() => act(Versta.login(pick.id, pick.logins[0].id, "", true))}>
              <span className="t">{t.withDeviceCode()}</span>
            </button>
          )}
        </div>
      )}
      {pick.key && (
        <form
          className="keyrow"
          onSubmit={(e) => {
            e.preventDefault();
            if (key.trim() || pick.local) act(Versta.login(pick.id, "", key, false));
          }}
        >
          <Field type="password" autoComplete="off" placeholder={pick.local ? t.localKeyOptional() : t.pasteKey()} value={key} onChange={(e) => setKey(e.target.value)} />
          <Button primary disabled={!key.trim() && !pick.local}>
            {pick.local && !key.trim() ? t.connectIt() : t.addIt()}
          </Button>
          {pick.keyUrl && (
            <button type="button" className="link" onClick={() => act(Versta.openLink(pick.keyUrl ?? ""))}>
              {t.getKey()}
            </button>
          )}
        </form>
      )}
    </>
  ) : (
    <>
      <p className="note">{t.addAccountNote()}</p>
      {!s.providers.length && <FormBones />}
      {!!subs.length && list(t.subscriptions(), subs)}
      {!!keys.length && list(t.apiKeys(), keys)}
    </>
  );
  return (
    <Sheet wide className="addacct" ref={sheet.ref} hidden={sheet.hidden} onDismiss={close} aria-label={t.addAccountTitle()}>
      <h4>{t.addAccountTitle()}</h4>
      <div className="addbody">{body}</div>
      <div className="sbtns">
        <Button onClick={close}>
          {t.cancel()}
        </Button>
      </div>
    </Sheet>
  );
}

function signInLabel(url: string, showPath: boolean) {
  try {
    const { host, pathname } = new URL(url);
    return host ? host + (showPath ? pathname : "") : url;
  } catch {
    return url;
  }
}

function SignInLink({ url, code }: { url: string; code?: string }) {
  const [command, setCommand] = useState(false);
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!url) return;
    const update = (e: KeyboardEvent) => setCommand(e.metaKey);
    const reset = () => setCommand(false);
    window.addEventListener("keydown", update);
    window.addEventListener("keyup", update);
    window.addEventListener("blur", reset);
    return () => {
      window.removeEventListener("keydown", update);
      window.removeEventListener("keyup", update);
      window.removeEventListener("blur", reset);
    };
  }, [url]);
  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(false), 1500);
    return () => clearTimeout(timer);
  }, [copied]);

  const open = () => act(Versta.openLink(url));
  const [before, after] = code && url ? t.enterCode("{url}").split("{url}") : [t.signInBrowser() + " "];
  return (
    <>
      <p className="s">
        {before}
        {url && (
          <a href={url} draggable={false} className={command ? "command" : undefined}
            onClick={(e) => {
              e.preventDefault();
              if (window.getSelection()?.isCollapsed !== false) open();
            }}>
            {signInLabel(url, !!code)}
          </a>
        )}
        {after}
      </p>
      {code && <div className="code">{code}</div>}
      {url && (
        <div className="signin-actions">
          <Button small onClick={open}>{t.openAgain()}</Button>
          <Button small onClick={() => act(navigator.clipboard.writeText(url).then(() => setCopied(true)))}>
            {copied ? bi("已复制", "Copied") : bi("复制链接", "Copy link")}
          </Button>
        </div>
      )}
    </>
  );
}
