import { Versta } from "./mygo";
import { useView } from "./hooks";

export function App() {
  const app = useView((s) => s.app);
  const sessions = useView((s) => s.sessions);
  return (
    <main>
      <h1>Versta</h1>
      <p>{app?.connection}</p>
      <button onClick={() => void Versta.newSession("")}>新会话</button>
      <ul>
        {sessions?.order.map((id) => (
          <li key={id}>{sessions.byId[id]?.title}</li>
        ))}
      </ul>
    </main>
  );
}
