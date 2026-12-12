import { useEffect, useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { Versta, type LoginEntry, type ProviderRow } from "../mygo";
import { messages as t } from "../locales";
import { usePresence } from "../motion";
import { act } from "../actions";
import { Button, Field, Sheet } from "./UI";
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

  useEffect(() => {
    if (!open) return;
    const escape = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        close();
      }
    };
    window.addEventListener("keydown", escape, true);
    return () => window.removeEventListener("keydown", escape, true);
  }, [open, s.signIn]);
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
  const body = s.signIn ? (
    <div className="signin">
      <p className="t">{t.signingIn(s.signIn.name)}</p>
      {s.signIn.code ? (
        <>
          <p className="s">{t.enterCode(s.signIn.codeUrl ?? "")}</p>
          <div className="code">{s.signIn.code}</div>
        </>
      ) : (
        <p className="s">{t.signInBrowser()}</p>
      )}
      {s.signIn.err && <p className="s bad">{t.signInFailed(s.signIn.err)}</p>}
      {(s.signIn.url || s.signIn.codeUrl) && (
        <Button small onClick={() => act(Versta.openLink(s.signIn?.codeUrl || s.signIn?.url || ""))}>
          {t.openAgain()}
        </Button>
      )}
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
            if (key.trim()) act(Versta.login(pick.id, "", key, false));
          }}
        >
          <Field type="password" autoComplete="off" placeholder={t.pasteKey()} value={key} onChange={(e) => setKey(e.target.value)} />
          <Button primary disabled={!key.trim()}>
            {t.addIt()}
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
    <>
      <div className="scrim m-scrim" hidden={sheet.hidden} onPointerDown={close} />
      <Sheet wide className="addacct" ref={sheet.ref} hidden={sheet.hidden} role="dialog" aria-label={t.addAccountTitle()}>
        <h4>{t.addAccountTitle()}</h4>
        <div className="addbody">{body}</div>
        <div className="sbtns">
          <Button onClick={close}>
            {t.cancel()}
          </Button>
        </div>
      </Sheet>
    </>
  );
}
