// Run at packaging time against the same Ogma checkout as the binary.
// Only public sign-in methods belong in the app, never credentials or state.
const { builtinProviders } = await import(process.argv[2] + "/packages/provider/src/providers.ts");
interface Provider {
  id: string;
  name: string;
  oauth?: unknown;
  apiKey?: unknown;
}
const rows = Object.values<Provider>(builtinProviders)
  .map(p => ({ id: p.id, name: p.name, signIn: !!p.oauth, key: !!p.apiKey }))
  .sort((a, b) => a.name.localeCompare(b.name));
if (!rows.length || rows.some(p => !p.id || !p.name)) throw Error("Invalid Ogma catalog");
console.log(JSON.stringify(rows));
