package store

import (
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// CreateIssueComment appends one user/admin reply to an issue conversation.
func (s *Store) CreateIssueComment(issueID, userID string, admin bool, content string) (models.IssueComment, error) {
	if _, err := s.getIssue(issueID); err != nil {
		return models.IssueComment{}, err
	}
	var author string
	_ = s.db.QueryRow(`SELECT COALESCE(name, '') FROM users WHERE id = ?`, userID).Scan(&author)
	c := models.IssueComment{
		ID: newID(), IssueID: issueID, UserID: userID, AuthorName: author,
		Admin: admin, Content: content, CreatedAt: time.Now().UTC(),
	}
	_, err := s.db.Exec(
		`INSERT INTO issue_comments (id, issue_id, user_id, author_name, admin, content, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.IssueID, c.UserID, c.AuthorName, c.Admin, c.Content, timeStr(c.CreatedAt),
	)
	if err != nil {
		return models.IssueComment{}, err
	}
	_, _ = s.db.Exec(`UPDATE issues SET updated_at = ? WHERE id = ?`, timeStr(c.CreatedAt), issueID)
	return c, nil
}

// ListIssueComments returns the full conversation oldest-first.
func (s *Store) ListIssueComments(issueID string) ([]models.IssueComment, error) {
	rows, err := s.db.Query(
		`SELECT id, issue_id, user_id, author_name, admin, content, created_at FROM issue_comments WHERE issue_id = ? ORDER BY created_at ASC`,
		issueID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.IssueComment{}
	for rows.Next() {
		var c models.IssueComment
		var adminInt int
		var created string
		if err := rows.Scan(&c.ID, &c.IssueID, &c.UserID, &c.AuthorName, &adminInt, &c.Content, &created); err != nil {
			return nil, err
		}
		c.Admin = adminInt != 0
		c.CreatedAt = parseTime(created)
		out = append(out, c)
	}
	return out, rows.Err()
}
