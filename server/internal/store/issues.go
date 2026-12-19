package store

import (
	"database/sql"
	"errors"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// ErrIssueNotFound is returned when an issue id doesn't exist.
var ErrIssueNotFound = errors.New("issue not found")

// ErrImageNotFound is returned when an issue-image id doesn't exist.
var ErrImageNotFound = errors.New("issue image not found")

// Allowed issue type/status sets. Invalid values fall back to the defaults
// ("other"/"pending") rather than being rejected.
var (
	issueTypes    = map[string]bool{"bug": true, "feature": true, "billing": true, "other": true}
	issueStatuses = map[string]bool{"pending": true, "preparing": true, "done": true, "noplan": true}
)

func normalizeIssueType(t string) string {
	if issueTypes[t] {
		return t
	}
	return "other"
}

func normalizeIssueStatus(s string) string {
	if issueStatuses[s] {
		return s
	}
	return "pending"
}

// CreateIssue inserts a new feedback item for userID. Status defaults to
// "pending" and sort_order is set to (max pending sort_order)+1 so new issues
// append to the end of the pending column. type/status are validated against the
// allowed sets, defaulting to "other"/"pending".
func (s *Store) CreateIssue(userID, title, issueType, content string) (models.Issue, error) {
	return s.CreateIssueFrom(userID, "", title, issueType, content)
}

// CreateIssueFrom 与 CreateIssue 相同，另记下提交它的机器（机器令牌提交时非空）。
// 隔离机器只能看见、补附件到它自己提交的问题——账号里别的问题对它不可见。
func (s *Store) CreateIssueFrom(userID, machineID, title, issueType, content string) (models.Issue, error) {
	now := time.Now().UTC()
	iss := models.Issue{
		ID:          newID(),
		UserID:      userID,
		MachineID:   machineID,
		Title:       title,
		Type:        normalizeIssueType(issueType),
		Content:     content,
		Status:      "pending",
		CreatedAt:   now,
		UpdatedAt:   now,
		Images:      []models.IssueImageMeta{},
		Attachments: []models.IssueAttachmentMeta{},
	}

	// Append to the end of the pending column.
	var maxOrder sql.NullInt64
	if err := s.db.QueryRow(
		`SELECT MAX(sort_order) FROM issues WHERE status = 'pending'`,
	).Scan(&maxOrder); err != nil {
		return models.Issue{}, err
	}
	iss.SortOrder = int(maxOrder.Int64) + 1

	_, err := s.db.Exec(
		`INSERT INTO issues (id, user_id, machine_id, title, type, content, status, sort_order, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		iss.ID, iss.UserID, iss.MachineID, iss.Title, iss.Type, iss.Content, iss.Status, iss.SortOrder,
		timeStr(iss.CreatedAt), timeStr(iss.UpdatedAt),
	)
	if err != nil {
		return models.Issue{}, err
	}
	return iss, nil
}

// ListIssuesByUser returns a user's own issues, newest first.
func (s *Store) ListIssuesByUser(userID string) ([]models.Issue, error) {
	return s.listIssues(`WHERE user_id = ?`, userID)
}

// ListIssuesByMachine 只列出某台机器自己提交的问题（隔离机器看到的就是这些）。
func (s *Store) ListIssuesByMachine(userID, machineID string) ([]models.Issue, error) {
	return s.listIssues(`WHERE user_id = ? AND machine_id = ?`, userID, machineID)
}

func (s *Store) listIssues(where string, args ...any) ([]models.Issue, error) {
	rows, err := s.db.Query(
		`SELECT id, user_id, machine_id, title, type, content, status, sort_order, created_at, updated_at
		 FROM issues `+where+` ORDER BY created_at DESC`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Issue
	for rows.Next() {
		var iss models.Issue
		var content sql.NullString
		var ca, ua string
		if err := rows.Scan(&iss.ID, &iss.UserID, &iss.MachineID, &iss.Title, &iss.Type, &content,
			&iss.Status, &iss.SortOrder, &ca, &ua); err != nil {
			return nil, err
		}
		iss.Content = content.String
		iss.CreatedAt = parseTime(ca)
		iss.UpdatedAt = parseTime(ua)
		iss.Images = []models.IssueImageMeta{}
		out = append(out, iss)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachIssueImages(out); err != nil {
		return nil, err
	}
	return out, nil
}

// attachIssueImages populates the Images metadata slice on each issue in the
// list, leaving it as a non-nil empty slice when an issue has no images.
func (s *Store) attachIssueImages(issues []models.Issue) error {
	for i := range issues {
		metas, err := s.ListIssueImageMeta(issues[i].ID)
		if err != nil {
			return err
		}
		issues[i].Images = metas
		atts, err := s.ListIssueAttachmentMeta(issues[i].ID)
		if err != nil {
			return err
		}
		issues[i].Attachments = atts
	}
	return nil
}

// ListAllIssues returns every issue (admin board), joined to users for the
// submitter's name, ordered by status, then sort_order ASC, then created_at.
func (s *Store) ListAllIssues() ([]models.Issue, error) {
	rows, err := s.db.Query(
		`SELECT i.id, i.user_id, COALESCE(u.name, ''), i.machine_id, COALESCE(m.name, ''), i.title, i.type, i.content,
		        i.status, i.sort_order, i.created_at, i.updated_at
		 FROM issues i
		 LEFT JOIN users u ON u.id = i.user_id
		 LEFT JOIN machines m ON m.id = i.machine_id
		 ORDER BY i.status, i.sort_order ASC, i.created_at`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Issue
	for rows.Next() {
		var iss models.Issue
		var content sql.NullString
		var ca, ua string
		if err := rows.Scan(&iss.ID, &iss.UserID, &iss.SubmitterName, &iss.MachineID, &iss.MachineName, &iss.Title, &iss.Type, &content,
			&iss.Status, &iss.SortOrder, &ca, &ua); err != nil {
			return nil, err
		}
		iss.Content = content.String
		iss.CreatedAt = parseTime(ca)
		iss.UpdatedAt = parseTime(ua)
		iss.Images = []models.IssueImageMeta{}
		out = append(out, iss)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachIssueImages(out); err != nil {
		return nil, err
	}
	return out, nil
}

// getIssue reads a single issue by id (no submitter name). Returns
// ErrIssueNotFound when missing.
func (s *Store) getIssue(id string) (models.Issue, error) {
	var iss models.Issue
	var content sql.NullString
	var ca, ua string
	err := s.db.QueryRow(
		`SELECT id, user_id, machine_id, title, type, content, status, sort_order, created_at, updated_at
		 FROM issues WHERE id = ?`, id,
	).Scan(&iss.ID, &iss.UserID, &iss.MachineID, &iss.Title, &iss.Type, &content,
		&iss.Status, &iss.SortOrder, &ca, &ua)
	if err == sql.ErrNoRows {
		return models.Issue{}, ErrIssueNotFound
	}
	if err != nil {
		return models.Issue{}, err
	}
	iss.Content = content.String
	iss.CreatedAt = parseTime(ca)
	iss.UpdatedAt = parseTime(ua)
	metas, err := s.ListIssueImageMeta(iss.ID)
	if err != nil {
		return models.Issue{}, err
	}
	iss.Images = metas
	atts, err := s.ListIssueAttachmentMeta(iss.ID)
	if err != nil {
		return models.Issue{}, err
	}
	iss.Attachments = atts
	return iss, nil
}

// UpdateIssue updates whichever of status/sortOrder is non-nil, bumps
// updated_at, and returns the updated row. status is validated against the
// allowed set (invalid → "pending"). Returns ErrIssueNotFound if missing.
func (s *Store) UpdateIssue(id string, status *string, sortOrder *int) (models.Issue, error) {
	// Confirm existence first so we can return a clean sentinel.
	if _, err := s.getIssue(id); err != nil {
		return models.Issue{}, err
	}

	if status != nil {
		st := normalizeIssueStatus(*status)
		if _, err := s.db.Exec(`UPDATE issues SET status = ? WHERE id = ?`, st, id); err != nil {
			return models.Issue{}, err
		}
	}
	if sortOrder != nil {
		if _, err := s.db.Exec(`UPDATE issues SET sort_order = ? WHERE id = ?`, *sortOrder, id); err != nil {
			return models.Issue{}, err
		}
	}
	if _, err := s.db.Exec(`UPDATE issues SET updated_at = ? WHERE id = ?`, timeStr(time.Now().UTC()), id); err != nil {
		return models.Issue{}, err
	}

	return s.getIssue(id)
}

// DeleteIssue removes an issue by id, cascading to its attached images within a
// single transaction so they never linger in the DB.
func (s *Store) DeleteIssue(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM issue_images WHERE issue_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM issue_attachments WHERE issue_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM issue_comments WHERE issue_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM issues WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// GetIssueOwner returns the user_id that owns the given issue. Returns
// ErrIssueNotFound when the issue doesn't exist.
func (s *Store) GetIssueOwner(issueID string) (string, error) {
	userID, _, err := s.GetIssueSubmitter(issueID)
	return userID, err
}

// GetIssueSubmitter returns the owning user and the submitting machine ("" when
// it was not submitted with a machine token).
func (s *Store) GetIssueSubmitter(issueID string) (userID, machineID string, err error) {
	err = s.db.QueryRow(`SELECT user_id, machine_id FROM issues WHERE id = ?`, issueID).Scan(&userID, &machineID)
	if err == sql.ErrNoRows {
		return "", "", ErrIssueNotFound
	}
	if err != nil {
		return "", "", err
	}
	return userID, machineID, nil
}

// AddIssueImage stores a single image blob for an issue and returns its
// metadata (never the bytes).
func (s *Store) AddIssueImage(issueID, filename, mime string, data []byte) (models.IssueImageMeta, error) {
	meta := models.IssueImageMeta{
		ID:       newID(),
		Filename: filename,
		Mime:     mime,
	}
	_, err := s.db.Exec(
		`INSERT INTO issue_images (id, issue_id, filename, mime, size, data, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		meta.ID, issueID, filename, mime, len(data), data, timeStr(time.Now().UTC()),
	)
	if err != nil {
		return models.IssueImageMeta{}, err
	}
	return meta, nil
}

// ListIssueImageMeta returns the metadata (no bytes) for an issue's images,
// oldest first. Always returns a non-nil slice.
func (s *Store) ListIssueImageMeta(issueID string) ([]models.IssueImageMeta, error) {
	rows, err := s.db.Query(
		`SELECT id, filename, mime FROM issue_images WHERE issue_id = ? ORDER BY created_at`,
		issueID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.IssueImageMeta{}
	for rows.Next() {
		var m models.IssueImageMeta
		var filename sql.NullString
		if err := rows.Scan(&m.ID, &filename, &m.Mime); err != nil {
			return nil, err
		}
		m.Filename = filename.String
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetIssueImage returns the owning issue id, mime, and raw bytes for serving.
// Returns ErrImageNotFound when the image id doesn't exist.
func (s *Store) GetIssueImage(imageID string) (issueID string, mime string, data []byte, err error) {
	err = s.db.QueryRow(
		`SELECT issue_id, mime, data FROM issue_images WHERE id = ?`, imageID,
	).Scan(&issueID, &mime, &data)
	if err == sql.ErrNoRows {
		return "", "", nil, ErrImageNotFound
	}
	if err != nil {
		return "", "", nil, err
	}
	return issueID, mime, data, nil
}

// CountIssueImages returns how many images are attached to an issue.
func (s *Store) CountIssueImages(issueID string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM issue_images WHERE issue_id = ?`, issueID).Scan(&n)
	return n, err
}
