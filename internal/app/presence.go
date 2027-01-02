package app

import (
	"context"
	"net/http"
	"strings"
)

type chatPresenceState struct {
	OnlineCount int `json:"onlineCount"`
	// IDs are returned only for the single opened member list.
	OnlineIDs []string `json:"onlineIds,omitempty"`
}

func (a *App) chatPresence(ctx context.Context, user string, ids []string, memberChat string) (map[string]chatPresenceState, error) {
	result := make(map[string]chatPresenceState)
	if len(ids) == 0 {
		return result, nil
	}
	args := make([]any, 0, len(ids)+1)
	args = append(args, user)
	for _, id := range ids {
		args = append(args, id)
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	rows, err := a.db.QueryContext(ctx, `SELECT c.id,c.kind,peer.user_id FROM conversations c
 JOIN members own ON own.conversation_id=c.id AND own.user_id=?
 JOIN members peer ON peer.conversation_id=c.id
 LEFT JOIN conversation_clears cc ON cc.conversation_id=c.id AND cc.user_id=own.user_id
 WHERE (COALESCE(cc.hidden,0)=0 OR EXISTS(SELECT 1 FROM messages z WHERE z.conversation_id=c.id AND z.id>cc.through))
 AND NOT EXISTS(SELECT 1 FROM account_state x WHERE x.user_id=peer.user_id)
 AND (c.kind<>'direct' OR peer.user_id=own.user_id OR NOT EXISTS(SELECT 1 FROM user_blocks b WHERE (b.blocker_id=own.user_id AND b.target_id=peer.user_id) OR (b.blocker_id=peer.user_id AND b.target_id=own.user_id)))
 AND c.id IN (`+marks+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	online := map[string]bool{}
	for rows.Next() {
		var id, kind, peer string
		if err := rows.Scan(&id, &kind, &peer); err != nil {
			return nil, err
		}
		state := result[id]
		if !seen[peer] {
			seen[peer] = true
			online[peer] = a.hub.online(peer)
		}
		if online[peer] {
			if kind == "group" || peer != user {
				state.OnlineCount++
			}
			if id == memberChat {
				state.OnlineIDs = append(state.OnlineIDs, peer)
			}
		}
		result[id] = state
	}
	return result, rows.Err()
}

func (a *App) getChatPresence(w http.ResponseWriter, r *http.Request, u User, _ string) {
	raw := r.URL.Query().Get("ids")
	memberChat := r.URL.Query().Get("memberChat")
	if len(raw) > 8300 || len(memberChat) > 80 {
		fail(w, 400, "invalid_input")
		return
	}
	ids := []string{}
	if raw != "" {
		ids = strings.Split(raw, ",")
	}
	if len(ids) > 101 {
		fail(w, 400, "invalid_input")
		return
	}
	for _, id := range ids {
		if len(id) == 0 || len(id) > 80 {
			fail(w, 400, "invalid_input")
			return
		}
	}
	states, err := a.chatPresence(r.Context(), u.ID, ids, memberChat)
	if err != nil {
		a.internal(w, err)
		return
	}
	reply(w, 200, states)
}
