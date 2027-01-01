package app

import (
	"fmt"
	"net/http"
	"testing"
)

func TestBoundedChatAndMessagePages(t *testing.T) {
	a, h, owner, member, ou, mu := adminFixture(t)
	tx, err := a.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := 1; i <= 205; i++ {
		id := fmt.Sprintf("page-%03d", i)
		if _, err = tx.Exec("INSERT INTO conversations(id,kind,title,created_at) VALUES(?,'group',?,?)", id, id, i); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec("INSERT INTO members(conversation_id,user_id,role) VALUES(?,?,'admin')", id, ou.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tx.Exec("INSERT INTO members(conversation_id,user_id,role) VALUES('page-001',?,'member')", mu.ID); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 205; i++ {
		if _, err = tx.Exec("INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES('page-001',?,?,?,?)", ou.ID, fmt.Sprintf("client-%03d", i), fmt.Sprintf("message-%03d", i), 1000+i); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	get := func(path string, c *http.Cookie) requestResult {
		r := do(t, h, "GET", "/api/v1/"+path, nil, c, "")
		want(t, r, 200)
		return r
	}
	c1 := read[[]Chat](t, get("chats", owner))
	c2 := read[[]Chat](t, get("chats?offset=100", owner))
	c3 := read[[]Chat](t, get("chats?offset=200", owner))
	if len(c1) != 100 || len(c2) != 100 || len(c3) != 5 {
		t.Fatalf("invalid pages: %d %d %d", len(c1), len(c2), len(c3))
	}
	seen := map[string]bool{}
	for _, page := range [][]Chat{c1, c2, c3} {
		for _, c := range page {
			if seen[c.ID] {
				t.Fatalf("duplicate %s", c.ID)
			}
			seen[c.ID] = true
		}
	}
	if c1[0].ID != "page-001" || c1[0].LastMessageID <= 0 {
		t.Fatal(c1[0])
	}
	if rows := read[[]Chat](t, get("chats?q=page-002&kind=group", owner)); len(rows) != 1 || rows[0].ID != "page-002" {
		t.Fatal(rows)
	}
	if rows := read[[]Chat](t, get("chats?id=page-002", member)); len(rows) != 0 {
		t.Fatal("unrelated conversation leaked")
	}
	path := "chats/page-001/messages"
	m1 := read[[]Message](t, get(path, member))
	m2 := read[[]Message](t, get(fmt.Sprintf("%s?before=%d", path, m1[0].ID), member))
	m3 := read[[]Message](t, get(fmt.Sprintf("%s?before=%d", path, m2[0].ID), member))
	if len(m1) != 100 || len(m2) != 100 || len(m3) != 5 || m1[0].ID != m2[len(m2)-1].ID+1 || m2[0].ID != m3[len(m3)-1].ID+1 {
		t.Fatalf("wrong message pages %d %d %d", len(m1), len(m2), len(m3))
	}
}
