package app

import "database/sql"

// requireEncryptedConversations upgrades the write policy, not the contents.
// Existing ordinary messages remain readable and are never falsely relabeled
// as ciphertext. Existing strict rooms retain their independent trust policy.
// Held plaintext schedules remain private drafts; do not delete or deliver them.
func requireEncryptedConversations(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`CREATE TEMP TABLE gochat_legacy_to_encrypt (id TEXT PRIMARY KEY)`,
		`INSERT INTO gochat_legacy_to_encrypt SELECT c.id FROM conversations c WHERE NOT EXISTS (SELECT 1 FROM conversation_security s WHERE s.conversation_id=c.id)`,
		`INSERT INTO conversation_security SELECT id FROM gochat_legacy_to_encrypt`,
		`INSERT INTO conversation_first_contact SELECT id FROM gochat_legacy_to_encrypt`,
		`UPDATE scheduled_message_receipts SET status='blocked' WHERE status='queued' AND EXISTS (SELECT 1 FROM conversation_security c WHERE c.conversation_id=scheduled_message_receipts.conversation_id)`,
		`DROP TABLE gochat_legacy_to_encrypt`,
	} {
		if _, err = tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}
