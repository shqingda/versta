package proto

// BackupAccounts keeps the settings preview and the ACP fallback order identical.
// Ogma accepts at most four models, each qualified by its account.
func BackupAccounts(primary string, accounts []Account) []Account {
	if primary == "" && len(accounts) > 0 {
		primary = accounts[0].ID
	}
	out := make([]Account, 0, 4)
	seen := map[string]bool{primary: true}
	for _, a := range accounts {
		if a.ID == "" || a.Model == "" || seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		out = append(out, a)
		if len(out) == 4 {
			break
		}
	}
	return out
}
