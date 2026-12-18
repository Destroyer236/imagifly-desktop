package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"imagiflydesk/internal/imagiapi"
)

// An expired cookie (upstream answers 200 with user:null) must mark the
// account expired but keep its profile so the login form can prefill email.
func TestHandleSessionRetainsExpiredAccount(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth/me" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"user":null,"billing":null}`))
	}))
	defer upstream.Close()

	client := imagiapi.New()
	client.Base = upstream.URL

	s := &Server{API: client}
	book := &accountBook{}
	book.upsert(testUser("u1", "Alpha", "wish@example.com"), nil, "dead-session", true)
	if err := saveAccountBook(book); err != nil {
		t.Fatalf("seed account book: %v", err)
	}

	res, err := s.handleSession(context.Background(), httptest.NewRequest(http.MethodGet, "/local/session", nil))
	if err != nil {
		t.Fatalf("handleSession: %v", err)
	}
	data, ok := res.(map[string]any)
	if !ok || data["user"] != nil {
		t.Fatalf("expected anonymous session, got %#v", res)
	}

	stored := loadAccountBook()
	if len(stored.Accounts) != 1 {
		t.Fatalf("expired account was deleted: %#v", stored.Accounts)
	}
	a := stored.Accounts[0]
	if !a.Expired || a.Email != "wish@example.com" {
		t.Fatalf("account should be retained as expired with email: %#v", a)
	}
	if s.API.Session() != "" {
		t.Fatalf("client session should be cleared after all accounts fail, got len=%d", len(s.API.Session()))
	}

	// The accounts endpoint still exposes the saved email for prefill.
	view, err := s.handleAccounts(context.Background(), httptest.NewRequest(http.MethodGet, "/local/accounts", nil))
	if err != nil {
		t.Fatalf("handleAccounts: %v", err)
	}
	raw, _ := json.Marshal(view)
	if !strings.Contains(string(raw), "wish@example.com") {
		t.Fatalf("accounts view missing email: %s", raw)
	}
}
