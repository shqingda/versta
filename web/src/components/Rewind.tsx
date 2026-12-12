import { useState } from "react";
import { messages as t } from "../locales";
import { Versta, type RewindView } from "../mygo";
import { act } from "../actions";
import { Button, Sheet } from "./UI";
import { Row, Select } from "./Controls";

export function Rewind({ value, session }: { value: RewindView; session: string }) {
  const [choice, setChoice] = useState("conversation");
  const [text, setText] = useState(value.prompt);
  const apply = (action: string) => act(Versta.applyRewind(session, value.seq, action, text));
  return (
    <>
      <div className="scrim" onClick={() => apply("cancel")} />
      <Sheet role="dialog" wide aria-label={t.rewind()} onKeyDown={e => { if (e.key === "Escape") apply("cancel"); }}>
        <h4>{t.rewind()}</h4>
        <div className="form">
          <Row title={t.rewindTo()}>
            <Select value={String(value.seq)} options={value.turns} onChange={id => act(Versta.rewindTurn(Number(id)))} />
          </Row>
          <Row title={t.rewind()}>
            <Select value={choice} options={value.actions} onChange={setChoice} />
          </Row>
        </div>
        {choice === "edit" ? (
          <div className="prompt">
            <textarea autoFocus value={text} aria-label={t.editAndResend()} onChange={e => setText(e.target.value)} />
          </div>
        ) : <p className="sel">{value.prompt}</p>}
        {(choice === "both" || choice === "code") && <p>{t.rewindShell()}</p>}
        <div className="sbtns">
          <Button onClick={() => apply("cancel")}>{t.cancel()}</Button>
          <Button primary disabled={choice === "edit" && !text.trim()} onClick={() => apply(choice)}>
            {value.actions.find(option => option.id === choice)?.name}
          </Button>
        </div>
      </Sheet>
    </>
  );
}
