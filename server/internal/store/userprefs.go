package store

import "database/sql"

// User preferences: one JSON blob per user, last-write-wins by the
// client-supplied RFC3339 updated_at (UTC, so lexicographic compare == time
// compare). The write is a single atomic conditional upsert — a stale writer
// can never clobber a newer blob, even racing.

// GetUserPrefs returns the user's synced preference blob and its timestamp,
// or ("", "") when the user has never stored preferences.
func (s *Store) GetUserPrefs(userID string) (data string, updatedAt string, err error) {
	row := s.db.QueryRow(
		`SELECT data, updated_at FROM user_prefs WHERE user_id = ?`, userID,
	)
	if err := row.Scan(&data, &updatedAt); err != nil {
		if err == sql.ErrNoRows {
			return "", "", nil
		}
		return "", "", err
	}
	return data, updatedAt, nil
}

// SetUserPrefs stores the blob if updatedAt is strictly newer than the stored
// row (or no row exists). It reports whether the write was applied; when
// applied=false the caller should return the current canonical row instead.
func (s *Store) SetUserPrefs(userID, data, updatedAt string) (applied bool, err error) {
	res, err := s.db.Exec(
		`INSERT INTO user_prefs (user_id, data, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(user_id) DO UPDATE
		   SET data = excluded.data, updated_at = excluded.updated_at
		   WHERE excluded.updated_at > user_prefs.updated_at`,
		userID, data, updatedAt,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
