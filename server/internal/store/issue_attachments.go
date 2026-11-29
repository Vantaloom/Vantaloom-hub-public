package store

import (
	"database/sql"
	"errors"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// ErrAttachmentNotFound is returned when an issue-attachment id doesn't exist.
var ErrAttachmentNotFound = errors.New("issue attachment not found")

// 问题上报的文本附件（2026-10，#187）：小助手排错时把「近期对话 / 工具报错 /
// 初步排查」导出成文本随报告上传。图片仍走 issue_images；这里只放文本。
func (s *Store) migrateIssueAttachments() error {
	// 提交它的机器（机器令牌提交时非空）；旧行为空。
	s.db.Exec(`ALTER TABLE issues ADD COLUMN machine_id TEXT NOT NULL DEFAULT ''`)
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS issue_attachments (
			id TEXT PRIMARY KEY,
			issue_id TEXT NOT NULL,
			filename TEXT NOT NULL,
			mime TEXT NOT NULL,
			size INTEGER NOT NULL,
			data BLOB NOT NULL,
			created_at TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_issue_attachments_issue ON issue_attachments(issue_id)`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// AddIssueAttachment stores one text attachment and returns its metadata.
func (s *Store) AddIssueAttachment(issueID, filename, mime string, data []byte) (models.IssueAttachmentMeta, error) {
	meta := models.IssueAttachmentMeta{ID: newID(), Filename: filename, Mime: mime, Size: len(data)}
	_, err := s.db.Exec(
		`INSERT INTO issue_attachments (id, issue_id, filename, mime, size, data, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		meta.ID, issueID, filename, mime, len(data), data, timeStr(time.Now().UTC()),
	)
	if err != nil {
		return models.IssueAttachmentMeta{}, err
	}
	return meta, nil
}

// ListIssueAttachmentMeta returns an issue's attachment metadata, oldest first.
// Always non-nil.
func (s *Store) ListIssueAttachmentMeta(issueID string) ([]models.IssueAttachmentMeta, error) {
	rows, err := s.db.Query(
		`SELECT id, filename, mime, size FROM issue_attachments WHERE issue_id = ? ORDER BY created_at`,
		issueID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.IssueAttachmentMeta{}
	for rows.Next() {
		var m models.IssueAttachmentMeta
		if err := rows.Scan(&m.ID, &m.Filename, &m.Mime, &m.Size); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// IssueAttachmentUsage reports how many attachments an issue has and their
// total size, for the per-issue limits.
func (s *Store) IssueAttachmentUsage(issueID string) (count, totalBytes int, err error) {
	var total sql.NullInt64
	err = s.db.QueryRow(
		`SELECT COUNT(*), SUM(size) FROM issue_attachments WHERE issue_id = ?`, issueID,
	).Scan(&count, &total)
	return count, int(total.Int64), err
}

// GetIssueAttachment returns the owning issue id, metadata and bytes.
func (s *Store) GetIssueAttachment(attachmentID string) (issueID string, meta models.IssueAttachmentMeta, data []byte, err error) {
	err = s.db.QueryRow(
		`SELECT issue_id, id, filename, mime, size, data FROM issue_attachments WHERE id = ?`, attachmentID,
	).Scan(&issueID, &meta.ID, &meta.Filename, &meta.Mime, &meta.Size, &data)
	if err == sql.ErrNoRows {
		return "", models.IssueAttachmentMeta{}, nil, ErrAttachmentNotFound
	}
	if err != nil {
		return "", models.IssueAttachmentMeta{}, nil, err
	}
	return issueID, meta, data, nil
}
