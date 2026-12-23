package ogma

import (
	"encoding/json"
	"testing"
)

func TestOgmaProvidersAccountsEmailDecoding(t *testing.T) {
	raw := `{
		"providers": [
			{
				"id": "openai",
				"name": "OpenAI",
				"configured": true,
				"credentialType": "oauth",
				"defaultModel": "openai/gpt-5",
				"email": "  Alice@Example.com  "
			},
			{
				"id": "anthropic",
				"name": "Anthropic",
				"configured": true,
				"credentialType": "api_key",
				"defaultModel": "anthropic/claude-sonnet"
			},
			{
				"id": "xai",
				"name": "xAI",
				"configured": false,
				"credentialType": "oauth",
				"email": "unconfigured@example.com"
			}
		],
		"accounts": [
			{
				"providerId": "openai",
				"account": "work",
				"credentialType": "oauth",
				"email": "  work@corp.example  "
			},
			{
				"providerId": "openai",
				"account": "blank-email",
				"credentialType": "api_key",
				"email": "   "
			},
			{
				"providerId": "anthropic",
				"account": "team",
				"credentialType": "api_key"
			}
		]
	}`

	var got ogmaProviders
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("unmarshal ogmaProviders: %v", err)
	}
	accounts := got.accounts()
	if len(accounts) != 5 {
		t.Fatalf("got %d accounts, want 5: %+v", len(accounts), accounts)
	}

	byID := map[string]int{}
	for i, a := range accounts {
		byID[a.ID] = i
	}

	oa := accounts[byID["openai"]]
	if oa.Email != "Alice@Example.com" || !oa.Subscription || oa.Model != "openai/gpt-5" {
		t.Errorf("default openai account = %+v", oa)
	}
	work := accounts[byID["openai/work"]]
	if work.Email != "work@corp.example" || !work.Subscription || work.Name != "OpenAI (work)" {
		t.Errorf("openai/work account = %+v", work)
	}
	blank := accounts[byID["openai/blank-email"]]
	if blank.Email != "" || blank.Subscription {
		t.Errorf("openai/blank-email account = %+v", blank)
	}
	anth := accounts[byID["anthropic"]]
	if anth.Email != "" || anth.Subscription {
		t.Errorf("default anthropic account = %+v", anth)
	}
	team := accounts[byID["anthropic/team"]]
	if team.Email != "" || team.Subscription || team.Model != "anthropic/claude-sonnet" {
		t.Errorf("anthropic/team account = %+v", team)
	}
	if _, ok := byID["xai"]; ok {
		t.Fatalf("unconfigured provider xai must not appear in accounts: %+v", accounts)
	}
}
