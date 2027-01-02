CREATE TABLE IF NOT EXISTS users (
 id TEXT PRIMARY KEY, username TEXT NOT NULL UNIQUE COLLATE NOCASE,
 name TEXT NOT NULL, password TEXT NOT NULL, role TEXT NOT NULL CHECK(role IN ('owner','member')),
 created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
 token_hash TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 expires_at INTEGER NOT NULL, created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_user_idx ON sessions(user_id);
CREATE TABLE IF NOT EXISTS invites (
 token_hash TEXT PRIMARY KEY, created_by TEXT NOT NULL REFERENCES users(id),
 expires_at INTEGER NOT NULL, used_by TEXT REFERENCES users(id)
);
CREATE TABLE IF NOT EXISTS conversations (
 id TEXT PRIMARY KEY, kind TEXT NOT NULL CHECK(kind IN ('direct','group')), title TEXT NOT NULL DEFAULT '',
 direct_key TEXT UNIQUE, created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS members (
 conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 role TEXT NOT NULL CHECK(role IN ('admin','member')), last_read INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(conversation_id,user_id)
);
CREATE INDEX IF NOT EXISTS members_user_idx ON members(user_id);
CREATE TABLE IF NOT EXISTS messages (
 id INTEGER PRIMARY KEY AUTOINCREMENT, conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
 sender_id TEXT NOT NULL REFERENCES users(id), client_id TEXT NOT NULL,
 body TEXT NOT NULL, created_at INTEGER NOT NULL,
 UNIQUE(conversation_id,sender_id,client_id)
);
CREATE INDEX IF NOT EXISTS message_conversation_idx ON messages(conversation_id,id);
-- Additive, idempotent migrations. Existing messages retain their IDs and bodies.
CREATE TABLE IF NOT EXISTS message_details (
 message_id INTEGER PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE,
 reply_to INTEGER REFERENCES messages(id),
 original_hash TEXT NOT NULL,
 edited_at INTEGER NOT NULL DEFAULT 0,
 deleted_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS message_reactions (
 message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 emoji TEXT NOT NULL,
 PRIMARY KEY(message_id,user_id,emoji)
);
CREATE TABLE IF NOT EXISTS conversation_revisions (
 conversation_id TEXT PRIMARY KEY REFERENCES conversations(id) ON DELETE CASCADE,
 revision INTEGER NOT NULL
);
-- v0.3: small, bounded attachment payloads live in the durable SQLite database.
-- The message, attachment and retry fingerprint commit atomically.
CREATE TABLE IF NOT EXISTS message_attachments (
 id TEXT PRIMARY KEY,
 message_id INTEGER NOT NULL UNIQUE REFERENCES messages(id) ON DELETE CASCADE,
 filename TEXT NOT NULL, mime TEXT NOT NULL, kind TEXT NOT NULL CHECK(kind IN ('file','image','voice')),
 size INTEGER NOT NULL CHECK(size>0 AND size<=12582912), digest TEXT NOT NULL,
 content BLOB
);
CREATE TABLE IF NOT EXISTS user_profiles (
 user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 bio TEXT NOT NULL DEFAULT ''
);
-- v0.4 owner-only administration. Defaults preserve existing data/behavior.
CREATE TABLE IF NOT EXISTS account_state (
 user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 disabled_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS server_settings (
 id INTEGER PRIMARY KEY CHECK(id=1),
 user_quota_mib INTEGER NOT NULL CHECK(user_quota_mib BETWEEN 12 AND 1048576),
 server_quota_mib INTEGER NOT NULL CHECK(server_quota_mib BETWEEN 12 AND 1048576),
 retention_days INTEGER NOT NULL CHECK(retention_days=0 OR retention_days BETWEEN 7 AND 3650)
);
INSERT OR IGNORE INTO server_settings(id,user_quota_mib,server_quota_mib,retention_days) VALUES(1,1024,4096,0);
CREATE TABLE IF NOT EXISTS invite_labels (
 token_hash TEXT PRIMARY KEY REFERENCES invites(token_hash) ON DELETE CASCADE,
 id TEXT NOT NULL UNIQUE
);
DELETE FROM invite_labels WHERE NOT EXISTS(SELECT 1 FROM invites i WHERE i.token_hash=invite_labels.token_hash);
INSERT OR IGNORE INTO invite_labels(token_hash,id) SELECT token_hash,lower(hex(randomblob(16))) FROM invites;
CREATE TABLE IF NOT EXISTS admin_events (
 id INTEGER PRIMARY KEY AUTOINCREMENT, actor_id TEXT NOT NULL, action TEXT NOT NULL,
 target TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS admin_events_time_idx ON admin_events(id);
-- v0.5 opt-in end-to-end encrypted conversations. Existing conversations remain unchanged.
CREATE TABLE IF NOT EXISTS conversation_security (
 conversation_id TEXT PRIMARY KEY REFERENCES conversations(id) ON DELETE CASCADE
);
-- Newly created encrypted chats can provision provisional first-contact trust.
-- Legacy strict-verification conversations deliberately have no corresponding row.
CREATE TABLE IF NOT EXISTS conversation_first_contact (
 conversation_id TEXT PRIMARY KEY REFERENCES conversation_security(conversation_id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS crypto_devices (
 id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 label TEXT NOT NULL, encryption_jwk TEXT NOT NULL, signing_jwk TEXT NOT NULL,
 created_at INTEGER NOT NULL, revoked_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS crypto_devices_user_idx ON crypto_devices(user_id);
CREATE TABLE IF NOT EXISTS message_ciphertexts (
 message_id INTEGER PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE,
 sender_device TEXT NOT NULL REFERENCES crypto_devices(id),
 envelope TEXT, digest TEXT NOT NULL, size INTEGER NOT NULL CHECK(size>0 AND size<=16777216)
);

UPDATE message_attachments SET content=NULL WHERE content IS NOT NULL AND EXISTS(SELECT 1 FROM message_details d WHERE d.message_id=message_attachments.message_id AND d.deleted_at>0);

-- Game records are independent of message contents, including when launched from E2EE chats.
CREATE TABLE IF NOT EXISTS game_rooms (
 id TEXT PRIMARY KEY, conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
 kind TEXT NOT NULL, creator_id TEXT NOT NULL REFERENCES users(id),
 status TEXT NOT NULL CHECK(status IN ('invited','active','finished','cancelled')),
 state BLOB, winners TEXT, revision INTEGER NOT NULL DEFAULT 1,
 created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS game_rooms_chat_idx ON game_rooms(conversation_id,updated_at DESC);
CREATE TABLE IF NOT EXISTS game_players (
 game_id TEXT NOT NULL REFERENCES game_rooms(id) ON DELETE CASCADE,
 user_id TEXT NOT NULL REFERENCES users(id),
 seat INTEGER NOT NULL, accepted INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(game_id,user_id), UNIQUE(game_id,seat)
);
CREATE INDEX IF NOT EXISTS game_players_user_idx ON game_players(user_id,game_id);

-- Per-viewer history cutoffs survive restart; membership is not removed.
CREATE TABLE IF NOT EXISTS conversation_clears (
 conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 through INTEGER NOT NULL DEFAULT 0 CHECK(through>=0),
 hidden INTEGER NOT NULL DEFAULT 1 CHECK(hidden IN (0,1)),
 PRIMARY KEY(conversation_id,user_id)
);

-- A game invitation is a server-managed timeline event, not a plaintext chat payload.
CREATE TABLE IF NOT EXISTS game_invitation_messages (
 message_id INTEGER PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE,
 game_id TEXT NOT NULL UNIQUE REFERENCES game_rooms(id) ON DELETE CASCADE
);

-- v0.7 durable bounded upload checkpoints, scoped to a current member.
CREATE TABLE IF NOT EXISTS resumable_uploads (
 conversation_id TEXT NOT NULL, user_id TEXT NOT NULL, client_id TEXT NOT NULL,
 kind TEXT NOT NULL CHECK(kind IN ('files','encrypted')),
 digest TEXT NOT NULL CHECK(length(digest)=64),
 total INTEGER NOT NULL CHECK(total>0 AND total<=16785408),
 received INTEGER NOT NULL DEFAULT 0 CHECK(received>=0 AND received<=total),
 expires_at INTEGER NOT NULL,
 complete INTEGER NOT NULL DEFAULT 0 CHECK(complete IN (0,1)),
 PRIMARY KEY(conversation_id,user_id,client_id),
 FOREIGN KEY(conversation_id,user_id) REFERENCES members(conversation_id,user_id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS resumable_parts (
 conversation_id TEXT NOT NULL, user_id TEXT NOT NULL, client_id TEXT NOT NULL,
 offset INTEGER NOT NULL CHECK(offset>=0), content BLOB NOT NULL CHECK(length(content)>0 AND length(content)<=524288),
 PRIMARY KEY(conversation_id,user_id,client_id,offset),
 FOREIGN KEY(conversation_id,user_id,client_id) REFERENCES resumable_uploads(conversation_id,user_id,client_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS resumable_expiry ON resumable_uploads(expires_at);
CREATE TABLE IF NOT EXISTS member_deliveries (
 conversation_id TEXT NOT NULL, user_id TEXT NOT NULL, through INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(conversation_id,user_id),
 FOREIGN KEY(conversation_id,user_id) REFERENCES members(conversation_id,user_id) ON DELETE CASCADE
);

-- v0.8 forwarding identifies a newly sent copy, not the source conversation.
CREATE TABLE IF NOT EXISTS message_forwards (
 message_id INTEGER PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS conversation_pins (
 conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
 message_id INTEGER NOT NULL UNIQUE REFERENCES messages(id) ON DELETE CASCADE,
 pinned_by TEXT NOT NULL REFERENCES users(id), pinned_at INTEGER NOT NULL,
 PRIMARY KEY(conversation_id,message_id)
);

-- v0.9 descriptive session metadata, not IP addresses or browser fingerprints.
CREATE TABLE IF NOT EXISTS session_labels (
 token_hash TEXT PRIMARY KEY REFERENCES sessions(token_hash) ON DELETE CASCADE,
 label TEXT NOT NULL
);

-- v1.0 automatic, verified local backups. Manual snapshots are never pruned.
CREATE TABLE IF NOT EXISTS backup_schedule (
 id INTEGER PRIMARY KEY CHECK(id=1),
 interval_hours INTEGER NOT NULL CHECK(interval_hours IN (0,6,12,24,48,168)),
 keep_count INTEGER NOT NULL CHECK(keep_count BETWEEN 1 AND 10),
 next_due INTEGER NOT NULL,
 last_attempt INTEGER NOT NULL DEFAULT 0,
 last_success INTEGER NOT NULL DEFAULT 0,
 last_error TEXT NOT NULL DEFAULT ''
);
INSERT OR IGNORE INTO backup_schedule(id,interval_hours,keep_count,next_due)
 VALUES(1,24,7,unixepoch()+86400);

-- v1.1 spectators are opt-in per game, and rematches are uniquely linked.
CREATE TABLE IF NOT EXISTS game_room_options (
 game_id TEXT PRIMARY KEY REFERENCES game_rooms(id) ON DELETE CASCADE,
 allow_spectators INTEGER NOT NULL DEFAULT 0 CHECK(allow_spectators IN (0,1)),
 rematch_of TEXT UNIQUE REFERENCES game_rooms(id) ON DELETE SET NULL
);
-- v1.3 user-scoped chat organization and notifications.
CREATE TABLE IF NOT EXISTS member_chat_preferences (
 conversation_id TEXT NOT NULL, user_id TEXT NOT NULL,
 folder TEXT NOT NULL DEFAULT '' CHECK(length(folder)<=48),
 archived INTEGER NOT NULL DEFAULT 0 CHECK(archived IN (0,1)),
 notifications TEXT NOT NULL DEFAULT 'all' CHECK(notifications IN ('all','mentions','none')),
 PRIMARY KEY(conversation_id,user_id),
 FOREIGN KEY(conversation_id,user_id) REFERENCES members(conversation_id,user_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS member_chat_preferences_idx ON member_chat_preferences(user_id,archived,folder);
-- Scheduled plain messages are private drafts; deletion/leave cascades before sending.
CREATE TABLE IF NOT EXISTS scheduled_messages (
 conversation_id TEXT NOT NULL, user_id TEXT NOT NULL, client_id TEXT NOT NULL,
 body TEXT NOT NULL, due_at INTEGER NOT NULL, created_at INTEGER NOT NULL,
 PRIMARY KEY(conversation_id,user_id,client_id),
 FOREIGN KEY(conversation_id,user_id) REFERENCES members(conversation_id,user_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS scheduled_messages_due ON scheduled_messages(due_at);
-- Poll events are ordinary-chat records and never written in encrypted chats.
CREATE TABLE IF NOT EXISTS message_polls (
 message_id INTEGER PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE,
 options TEXT NOT NULL, closed INTEGER NOT NULL DEFAULT 0 CHECK(closed IN (0,1))
);
CREATE TABLE IF NOT EXISTS poll_votes (
 message_id INTEGER NOT NULL REFERENCES message_polls(message_id) ON DELETE CASCADE,
 voter_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 choice INTEGER NOT NULL CHECK(choice BETWEEN 0 AND 7),
 PRIMARY KEY(message_id,voter_id)
);
-- Mentions are parsed only for ordinary messages; encrypted metadata is untouched.
CREATE TABLE IF NOT EXISTS message_mentions (
 message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 PRIMARY KEY(message_id,user_id)
);
CREATE INDEX IF NOT EXISTS message_mentions_user ON message_mentions(user_id,message_id);
-- Delivery receipts make scheduled POST retries idempotent even after dispatch.
CREATE TABLE IF NOT EXISTS scheduled_message_receipts (
 conversation_id TEXT NOT NULL, user_id TEXT NOT NULL, client_id TEXT NOT NULL,
 body_hash TEXT NOT NULL, due_at INTEGER NOT NULL, created_at INTEGER NOT NULL,
 status TEXT NOT NULL CHECK(status IN ('queued','sent','canceled','blocked')),
 completed_at INTEGER,
 message_id INTEGER REFERENCES messages(id) ON DELETE SET NULL,
 PRIMARY KEY(conversation_id,user_id,client_id),
 FOREIGN KEY(conversation_id,user_id) REFERENCES members(conversation_id,user_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS scheduled_receipts_completed ON scheduled_message_receipts(completed_at);

CREATE INDEX IF NOT EXISTS scheduled_receipts_user ON scheduled_message_receipts(user_id,status);

-- v1.6 voluntary safety preferences and metadata-only moderation reports.
CREATE TABLE IF NOT EXISTS user_blocks (
 blocker_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 target_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 created_at INTEGER NOT NULL,
 PRIMARY KEY(blocker_id,target_id), CHECK(blocker_id<>target_id)
);
CREATE INDEX IF NOT EXISTS user_blocks_target ON user_blocks(target_id,blocker_id);
CREATE TABLE IF NOT EXISTS moderation_reports (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 reporter_id TEXT NOT NULL REFERENCES users(id),
 target_id TEXT NOT NULL REFERENCES users(id),
 conversation_id TEXT NOT NULL, message_id INTEGER NOT NULL DEFAULT 0,
 category TEXT NOT NULL CHECK(category IN ('spam','harassment','threats','impersonation','other')),
 encrypted INTEGER NOT NULL CHECK(encrypted IN (0,1)),
 status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','reviewed','resolved','dismissed')),
 created_at INTEGER NOT NULL, reviewed_at INTEGER NOT NULL DEFAULT 0,
 reviewer_id TEXT REFERENCES users(id),
 CHECK(reporter_id<>target_id)
);
CREATE INDEX IF NOT EXISTS moderation_reports_status ON moderation_reports(status,id DESC);
CREATE UNIQUE INDEX IF NOT EXISTS moderation_open_report ON moderation_reports(reporter_id,target_id,conversation_id,message_id) WHERE status IN ('open','reviewed');
CREATE TABLE IF NOT EXISTS user_quota_overrides (
 user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 quota_mib INTEGER NOT NULL CHECK(quota_mib BETWEEN 12 AND 1048576)
);
CREATE TABLE IF NOT EXISTS health_samples (
 at INTEGER PRIMARY KEY, db_bytes INTEGER NOT NULL, wal_bytes INTEGER NOT NULL,
 payload_bytes INTEGER NOT NULL, free_disk_bytes INTEGER, heap_bytes INTEGER NOT NULL,
 goroutines INTEGER NOT NULL, sockets INTEGER NOT NULL,
 requests INTEGER NOT NULL, errors INTEGER NOT NULL, avg_micros INTEGER NOT NULL
);

-- v1.7 competition records: opt-in and scoped to an existing conversation.
-- Waiting queue entries expire; matched entries point only to their own room.
CREATE TABLE IF NOT EXISTS game_matchmaking (
 conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 kind TEXT NOT NULL,
 queued_at INTEGER NOT NULL,
 expires_at INTEGER NOT NULL,
 game_id TEXT REFERENCES game_rooms(id) ON DELETE SET NULL,
 PRIMARY KEY(conversation_id,user_id)
);
CREATE INDEX IF NOT EXISTS game_matchmaking_wait_idx ON game_matchmaking(conversation_id,kind,queued_at)
 WHERE game_id IS NULL;

CREATE TABLE IF NOT EXISTS game_tournaments (
 id TEXT PRIMARY KEY,
 conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
 organizer_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 title TEXT NOT NULL,
 kind TEXT NOT NULL,
 status TEXT NOT NULL CHECK(status IN ('invited','active','finished','cancelled')),
 seats INTEGER NOT NULL CHECK(seats IN (2,4,8)),
 round_count INTEGER NOT NULL CHECK(round_count BETWEEN 1 AND 3),
 champion_id TEXT REFERENCES users(id) ON DELETE SET NULL,
 reason TEXT NOT NULL DEFAULT '',
 revision INTEGER NOT NULL DEFAULT 1,
 created_at INTEGER NOT NULL,
 updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS game_tournaments_chat_idx ON game_tournaments(conversation_id,updated_at DESC);
CREATE TABLE IF NOT EXISTS game_tournament_players (
 tournament_id TEXT NOT NULL REFERENCES game_tournaments(id) ON DELETE CASCADE,
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 position INTEGER NOT NULL CHECK(position BETWEEN 0 AND 7),
 accepted INTEGER NOT NULL DEFAULT 0 CHECK(accepted IN (0,1)),
 show_score INTEGER NOT NULL DEFAULT 0 CHECK(show_score IN (0,1)),
 PRIMARY KEY(tournament_id,user_id),
 UNIQUE(tournament_id,position)
);
CREATE INDEX IF NOT EXISTS game_tournament_players_user_idx ON game_tournament_players(user_id,tournament_id);
CREATE TABLE IF NOT EXISTS game_tournament_matches (
 tournament_id TEXT NOT NULL REFERENCES game_tournaments(id) ON DELETE CASCADE,
 round INTEGER NOT NULL CHECK(round BETWEEN 1 AND 3),
 slot INTEGER NOT NULL CHECK(slot BETWEEN 0 AND 3),
 player_a TEXT REFERENCES users(id) ON DELETE SET NULL,
 player_b TEXT REFERENCES users(id) ON DELETE SET NULL,
 winner_id TEXT REFERENCES users(id) ON DELETE SET NULL,
 status TEXT NOT NULL CHECK(status IN ('waiting','playing','blocked','won','draw','cancelled')),
 game_id TEXT UNIQUE REFERENCES game_rooms(id) ON DELETE SET NULL,
 draws INTEGER NOT NULL DEFAULT 0 CHECK(draws BETWEEN 0 AND 3),
 attempts INTEGER NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 6),
 PRIMARY KEY(tournament_id,round,slot)
);
CREATE TABLE IF NOT EXISTS game_tournament_match_games (
 game_id TEXT PRIMARY KEY REFERENCES game_rooms(id) ON DELETE CASCADE,
 tournament_id TEXT NOT NULL,
 round INTEGER NOT NULL,
 slot INTEGER NOT NULL,
 attempt INTEGER NOT NULL CHECK(attempt BETWEEN 1 AND 6),
 FOREIGN KEY(tournament_id,round,slot) REFERENCES game_tournament_matches(tournament_id,round,slot) ON DELETE CASCADE,
 UNIQUE(tournament_id,round,slot,attempt)
);
