package app

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestMessagingMore(t *testing.T) {
	a, h, owner, member, _, _ := adminFixture(t)
	post := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	get := func(path string, c *http.Cookie) requestResult { return do(t, h, "GET", path, nil, c, "") }
	result := post("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{"member"}}, owner)
	want(t, result, 201)
	id := read[map[string]string](t, result)["id"]
	path := "/api/v1/chats/" + id
	prefs := ChatPreferences{Folder: "Family", Archived: true, Notifications: "mentions"}
	want(t, post(path+"/preferences", prefs, owner), 200)
	if folders := read[[]string](t, get("/api/v1/chat-folders", owner)); len(folders) != 1 || folders[0] != "Family" {
		t.Fatal(folders)
	}
	if folders := read[[]string](t, get("/api/v1/chat-folders", member)); len(folders) != 0 {
		t.Fatal("folder leaked", folders)
	}
	due := time.Now().Add(time.Hour)
	v := ScheduledMessage{ClientID: "scheduled-item-0001", Body: "future message", DueAt: due.UnixMilli()}
	want(t, post(path+"/scheduled", v, owner), 409)
	legacyFixtureSchedule(t, a, h, path, owner, v, "blocked")
	if list := read[[]ScheduledMessage](t, get(path+"/scheduled", member)); len(list) != 0 {
		t.Fatal("private draft exposed", list)
	}
	if rows := read[[]Message](t, get(path+"/messages", member)); len(rows) != 0 {
		t.Fatal("draft sent early", rows)
	}
	if err := a.runScheduledMessages(context.Background(), due); err != nil {
		t.Fatal(err)
	}
	if err := a.runScheduledMessages(context.Background(), due); err != nil {
		t.Fatal(err)
	}
	if rows := read[[]Message](t, get(path+"/messages", member)); len(rows) != 0 {
		t.Fatal(rows)
	}
	v.ClientID = "scheduled-item-0002"
	legacyFixtureSchedule(t, a, h, path, owner, v, "blocked")
	want(t, post(path+"/scheduled/"+v.ClientID+"/cancel", map[string]any{}, member), 404)
	want(t, post(path+"/scheduled/"+v.ClientID+"/cancel", map[string]any{}, owner), 200)
	poll := map[string]any{"question": "Which game?", "options": []string{"Chess", "Ludo"}, "clientId": "poll-client-test-01"}
	want(t, post(path+"/polls", poll, owner), 409)
	mid := legacyFixturePoll(t, a, h, path, owner, "poll-client-test-01", "Which game?", []string{"Chess", "Ludo"})
	act := fmt.Sprintf("%s/polls/%d/action", path, mid)
	want(t, post(act, map[string]any{"action": "vote", "choice": 0}, member), 200)
	want(t, post(act, map[string]any{"action": "vote", "choice": 1}, member), 200)
	if polls := read[[]Poll](t, get(path+"/polls", owner)); len(polls) != 1 || polls[0].Counts[0] != 0 || polls[0].Counts[1] != 1 || polls[0].MyChoice != -1 {
		t.Fatal(polls)
	}
	want(t, post(act, map[string]any{"action": "close"}, member), 403)
	want(t, post(act, map[string]any{"action": "close"}, owner), 200)
	want(t, post(act, map[string]any{"action": "vote", "choice": 0}, member), 409)
	want(t, post(fmt.Sprintf("%s/messages/%d/action", path, mid), map[string]any{"action": "delete"}, owner), 200)
	if polls := read[[]Poll](t, get(path+"/polls", member)); len(polls) != 0 {
		t.Fatal(polls)
	}
}

func TestFoldersMentionsAndNotificationCursor(t *testing.T) {
	a, h, owner, member, ou, mu := adminFixture(t)
	post := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	get := func(path string, c *http.Cookie) requestResult {
		r := do(t, h, "GET", path, nil, c, "")
		want(t, r, 200)
		return r
	}
	r := post("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{mu.ID}}, owner)
	want(t, r, 201)
	id := read[map[string]string](t, r)["id"]
	route := "/api/v1/chats/" + id
	prefs := ChatPreferences{Folder: "Family", Archived: true, Notifications: "none"}
	want(t, post(route+"/preferences", prefs, owner), 200)
	if list := read[[]Chat](t, get("/api/v1/chats", owner)); len(list) != 0 {
		t.Fatal("archived in active list")
	}
	if list := read[[]Chat](t, get("/api/v1/chats?archive=1&folder=Family", owner)); len(list) != 1 || list[0].Preferences != prefs {
		t.Fatal(list)
	}
	if list := read[[]Chat](t, get("/api/v1/chats?archive=1&folder=Other", owner)); len(list) != 0 {
		t.Fatal(list)
	}
	if list := read[[]Chat](t, get("/api/v1/chats?id="+id, owner)); len(list) != 1 || list[0].ID != id {
		t.Fatal("exact archived lookup")
	}
	if list := read[[]Chat](t, get("/api/v1/chats", member)); len(list) != 1 || list[0].Preferences.Archived || list[0].Preferences.Folder != "" {
		t.Fatal("private preference leaked", list)
	}
	cursor := func(c *http.Cookie) int64 {
		return read[map[string]int64](t, get("/api/v1/chat-notifications", c))["latest"]
	}
	send := func(i int) Message {
		r := encryptedFixtureSend(t, a, h, route, member, fmt.Sprintf("mention-test-%06d", i), 0)
		want(t, r, 200)
		return read[Message](t, r)
	}
	_ = send(1)
	if cursor(owner) != 0 {
		t.Fatal("muted encrypted message advanced cursor")
	}
	prefs.Notifications = "mentions"
	want(t, post(route+"/preferences", prefs, owner), 200)
	if cursor(owner) != 0 {
		t.Fatal("encrypted content leaked into mention cursor")
	}
	// Previously persisted mentions are still readable metadata on legacy history.
	mid := legacyFixtureMessage(t, a, h, route, member, "legacy-mention-old01", "@owner", 0)
	if _, e := a.db.Exec("INSERT INTO message_mentions(message_id,user_id) VALUES(?,?)", mid, ou.ID); e != nil {
		t.Fatal(e)
	}
	if cursor(owner) != mid {
		t.Fatal("legacy mention lost")
	}
	_ = send(2)
	if cursor(owner) != mid {
		t.Fatal("encrypted message created server-visible mention")
	}
	if cursor(member) != 0 {
		t.Fatal("sender notified")
	}
	want(t, post(fmt.Sprintf("%s/messages/%d/action", route, mid), map[string]any{"action": "edit", "body": "clear edit refused"}, member), 409)
	prefs.Notifications = "all"
	want(t, post(route+"/preferences", prefs, owner), 200)
	m := send(4)
	if cursor(owner) != m.ID {
		t.Fatal("ordinary cursor")
	}
	want(t, post(route+"/delete", map[string]string{"scope": "self"}, owner), 200)
	if cursor(owner) != 0 {
		t.Fatal("cleared history leaks")
	}
	// Mandatory encryption never accepts server search, plaintext scheduling or polls.
	epath := route
	want(t, do(t, h, "GET", epath+"/messages?q=never-upload", nil, owner, ""), 409)
	want(t, post(epath+"/scheduled", ScheduledMessage{ClientID: "secure-schedule-000", Body: "must not be saved", DueAt: time.Now().Add(time.Hour).UnixMilli()}, owner), 409)
	want(t, post(epath+"/polls", map[string]any{"clientId": "secure-poll-test-00", "question": "must not be saved", "options": []string{"A", "B"}}, owner), 409)
}

func TestPollEmbeddedPagesAndScheduledReceipts(t *testing.T) {
	a, h, owner, member, ou, mu := adminFixture(t)
	post := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	get := func(path string, c *http.Cookie) requestResult {
		r := do(t, h, "GET", path, nil, c, "")
		want(t, r, 200)
		return r
	}
	r := post("/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{mu.ID}}, owner)
	want(t, r, 201)
	id := read[map[string]string](t, r)["id"]
	route := "/api/v1/chats/" + id
	payload := map[string]any{"clientId": "poll-page-test-0001", "question": "Old poll", "options": []string{"A", "B", "C"}}
	want(t, post(route+"/polls", payload, owner), 409)
	mid := legacyFixturePoll(t, a, h, route, owner, "poll-page-test-0001", "Old poll", []string{"A", "B", "C"})
	want(t, post(route+"/messages", sendInput{ClientID: "poll-page-test-0001", Body: "Old poll"}, owner), 409)
	act := fmt.Sprintf("%s/polls/%d/action", route, mid)
	want(t, post(act, map[string]any{"action": "vote"}, member), 400)
	want(t, post(act, map[string]any{"action": "vote", "choice": 2}, member), 200)
	tx, err := a.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 101; i++ {
		if _, err = tx.Exec("INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES(?,?,?,?,?)", id, ou.ID, fmt.Sprintf("later-poll-%03d", i), "later", time.Now().UnixMilli()); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	rows := read[[]Message](t, get(route+"/messages", member))
	if len(rows) != 100 || rows[0].Poll != nil {
		t.Fatal("bad latest")
	}
	rows = read[[]Message](t, get(fmt.Sprintf("%s/messages?before=%d", route, rows[0].ID), member))
	if len(rows) != 2 || rows[0].Poll == nil || rows[0].Poll.MyChoice != 2 || rows[0].Poll.Counts[2] != 1 || rows[0].Poll.CanClose {
		t.Fatal("old poll omitted", rows)
	}
	want(t, post(fmt.Sprintf("%s/messages/%d/action", route, mid), map[string]any{"action": "edit", "body": "Changed"}, owner), 409)
	want(t, post(fmt.Sprintf("%s/messages/%d/action", route, mid), map[string]any{"action": "delete"}, owner), 200)
	if out := read[[]Poll](t, get(route+"/polls", member)); len(out) != 0 {
		t.Fatal("deleted poll visible")
	}
	var opts string
	var votes int
	if err = a.db.QueryRow("SELECT options FROM message_polls WHERE message_id=?", mid).Scan(&opts); err != nil || opts != "[]" {
		t.Fatal("poll content retained")
	}
	if err = a.db.QueryRow("SELECT count(*) FROM poll_votes WHERE message_id=?", mid).Scan(&votes); err != nil || votes != 0 {
		t.Fatal("poll votes retained")
	}
	want(t, post(route+"/polls", payload, owner), 409)
	want(t, post(route+"/messages", sendInput{ClientID: "poll-page-test-0001", Body: "Old poll"}, owner), 409)
	due := time.Now().Add(time.Hour)
	v := ScheduledMessage{ClientID: "schedule-page-0001", Body: "scheduled @member", DueAt: due.UnixMilli()}
	want(t, post(route+"/scheduled", v, owner), 409)
	legacyFixtureSchedule(t, a, h, route, owner, v, "blocked")
	want(t, post(route+"/messages", sendInput{ClientID: v.ClientID, Body: v.Body}, owner), 409)
	if err = a.runScheduledMessages(context.Background(), due); err != nil {
		t.Fatal(err)
	}
	held := read[[]ScheduledMessage](t, get(route+"/scheduled", owner))
	if len(held) != 1 || held[0].Status != "blocked" || held[0].Body != v.Body {
		t.Fatal(held)
	}
	want(t, post(route+"/scheduled/"+v.ClientID+"/cancel", map[string]any{}, owner), 200)
	want(t, post(route+"/scheduled/"+v.ClientID+"/cancel", map[string]any{}, owner), 200)
	v.ClientID = "schedule-page-0003"
	legacyFixtureSchedule(t, a, h, route, owner, v, "blocked")
	want(t, post(route+"/delete", map[string]string{"scope": "self"}, owner), 200)
	if out := read[[]ScheduledMessage](t, get(route+"/scheduled", owner)); len(out) != 0 {
		t.Fatal("clear didn't cancel")
	}
	v.ClientID = "schedule-page-0004"
	legacyFixtureSchedule(t, a, h, route, member, v, "blocked")
	closedID := legacyFixturePoll(t, a, h, route, owner, "closed-tally-000001", "Stable closed tally", []string{"A", "B"})
	closedAct := fmt.Sprintf("%s/polls/%d/action", route, closedID)
	want(t, post(closedAct, map[string]any{"action": "vote", "choice": 1}, member), 200)
	want(t, post(closedAct, map[string]any{"action": "close"}, owner), 200)
	openID := legacyFixturePoll(t, a, h, route, owner, "open-tally-test-001", "Open tally", []string{"A", "B"})
	openAct := fmt.Sprintf("%s/polls/%d/action", route, openID)
	want(t, post(openAct, map[string]any{"action": "vote", "choice": 1}, member), 200)
	var beforeRevision int64
	if err = a.db.QueryRow("SELECT revision FROM conversation_revisions WHERE conversation_id=?", id).Scan(&beforeRevision); err != nil {
		t.Fatal(err)
	}
	want(t, post("/api/v1/admin/users/"+mu.ID+"/action", map[string]any{"action": "disable"}, owner), 200)
	if err = a.runScheduledMessages(context.Background(), due); err != nil {
		t.Fatal(err)
	}
	var status string
	if err = a.db.QueryRow("SELECT status FROM scheduled_message_receipts WHERE conversation_id=? AND user_id=? AND client_id=?", id, mu.ID, v.ClientID).Scan(&status); err != nil || status != "blocked" {
		t.Fatal("disable didn't block scheduled", status, err)
	}
	if polls := read[[]Poll](t, get(route+"/polls", owner)); len(polls) != 2 || polls[0].Closed || polls[0].Counts[1] != 0 || !polls[1].Closed || polls[1].Counts[1] != 1 {
		t.Fatal("closed vote tally changed or open vote not cleared on later account disable", polls)
	}
	var afterRevision int64
	if err = a.db.QueryRow("SELECT revision FROM conversation_revisions WHERE conversation_id=?", id).Scan(&afterRevision); err != nil || afterRevision <= beforeRevision {
		t.Fatal("open poll revision not invalidated", err, beforeRevision, afterRevision)
	}
}

func TestScheduledLoopHoldsLegacyPlaintext(t *testing.T) {
	a, h, owner, member, _, mu := adminFixture(t)
	r := do(t, h, "POST", "/api/v1/chats", chatInput{Encrypted: true, Kind: "direct", Members: []string{mu.ID}}, owner, testOrigin)
	want(t, r, 201)
	route := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	v := ScheduledMessage{ClientID: "actual-worker-0001", Body: "legacy hold", DueAt: time.Now().Add(1500 * time.Millisecond).UnixMilli()}
	want(t, do(t, h, "POST", route+"/scheduled", v, owner, testOrigin), 409)
	// Defensive worker guard even if a queued legacy receipt is found.
	legacyFixtureSchedule(t, a, h, route, owner, v, "queued")
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		rows := read[[]Message](t, do(t, h, "GET", route+"/messages", nil, member, ""))
		if len(rows) != 0 {
			t.Fatal("legacy draft transmitted", rows)
		}
		held := read[[]ScheduledMessage](t, do(t, h, "GET", route+"/scheduled", nil, owner, ""))
		if len(held) == 1 && held[0].Status == "blocked" && held[0].Body == v.Body {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("background worker did not hold legacy plaintext")
}

func TestOpenPollVoteInvalidatedOnRemoval(t *testing.T) {
	a, h, owner, member, _, mu := adminFixture(t)
	p := func(path string, data any, c *http.Cookie) requestResult {
		return do(t, h, "POST", path, data, c, testOrigin)
	}
	r := p("/api/v1/chats", chatInput{Encrypted: true, Kind: "group", Title: "Poll group", Members: []string{mu.ID}}, owner)
	want(t, r, 201)
	route := "/api/v1/chats/" + read[map[string]string](t, r)["id"]
	mid := legacyFixturePoll(t, a, h, route, owner, "poll-removal-test01", "Remove vote", []string{"A", "B"})
	want(t, p(fmt.Sprintf("%s/polls/%d/action", route, mid), map[string]any{"action": "vote", "choice": 1}, member), 200)
	want(t, p(route+"/members", map[string]any{"action": "remove", "username": mu.ID}, owner), 200)
	want(t, do(t, h, "GET", route+"/polls", nil, member, ""), 404)
	want(t, p(route+"/members", map[string]any{"action": "add", "username": mu.ID}, owner), 200)
	r = do(t, h, "GET", route+"/polls", nil, member, "")
	want(t, r, 200)
	if polls := read[[]Poll](t, r); len(polls) != 1 || polls[0].Counts[1] != 0 || polls[0].MyChoice != -1 {
		t.Fatal("removed vote resurrected", polls)
	}
}
