package store

import (
	"database/sql"
	"errors"
	"time"
)

// 官方搜索的检索渠道（管理员在「搜索计费」页配置；上游请求格式见 internal/searchchan）。
// 内置渠道（start-hub.ps1 注入的 VANTALOOM_HUB_SEARCH_URL / _KEY）不在表里：没有哪一行
// active = 1 时就用它。

// SearchChannel 是一个管理员配置的检索渠道。APIKey 只在服务端用，绝不原样回给界面。
type SearchChannel struct {
	ID        string
	Name      string
	Provider  string
	Endpoint  string
	APIKey    string
	Active    bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ErrSearchChannelNotFound：没有这个渠道。
var ErrSearchChannelNotFound = errors.New("search channel not found")

const searchChannelColumns = `id, name, provider, endpoint, api_key, active, created_at, updated_at`

func scanSearchChannel(row interface{ Scan(...any) error }) (SearchChannel, error) {
	var ch SearchChannel
	var active int
	var created, updated string
	if err := row.Scan(&ch.ID, &ch.Name, &ch.Provider, &ch.Endpoint, &ch.APIKey, &active, &created, &updated); err != nil {
		return ch, err
	}
	ch.Active = active != 0
	ch.CreatedAt = parseTime(created)
	ch.UpdatedAt = parseTime(updated)
	return ch, nil
}

// ListSearchChannels 按创建先后列出全部渠道。
func (s *Store) ListSearchChannels() ([]SearchChannel, error) {
	rows, err := s.db.Query(`SELECT ` + searchChannelColumns + ` FROM search_channels ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SearchChannel{}
	for rows.Next() {
		ch, err := scanSearchChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ch)
	}
	return out, rows.Err()
}

// GetSearchChannel 按 id 取一个渠道。
func (s *Store) GetSearchChannel(id string) (SearchChannel, error) {
	ch, err := scanSearchChannel(s.db.QueryRow(`SELECT `+searchChannelColumns+` FROM search_channels WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return ch, ErrSearchChannelNotFound
	}
	return ch, err
}

// ActiveSearchChannel 返回正在用的渠道；没有（= 用内置渠道）时 ok=false。
func (s *Store) ActiveSearchChannel() (SearchChannel, bool, error) {
	ch, err := scanSearchChannel(s.db.QueryRow(`SELECT ` + searchChannelColumns + ` FROM search_channels WHERE active = 1 ORDER BY updated_at DESC LIMIT 1`))
	if errors.Is(err, sql.ErrNoRows) {
		return ch, false, nil
	}
	if err != nil {
		return ch, false, err
	}
	return ch, true, nil
}

// CreateSearchChannel 新建一个渠道（不启用）。
func (s *Store) CreateSearchChannel(name, provider, endpoint, apiKey string) (SearchChannel, error) {
	now := time.Now().UTC()
	ch := SearchChannel{ID: newID(), Name: name, Provider: provider, Endpoint: endpoint, APIKey: apiKey, CreatedAt: now, UpdatedAt: now}
	_, err := s.db.Exec(`INSERT INTO search_channels (`+searchChannelColumns+`) VALUES (?, ?, ?, ?, ?, 0, ?, ?)`,
		ch.ID, ch.Name, ch.Provider, ch.Endpoint, ch.APIKey, timeStr(now), timeStr(now))
	return ch, err
}

// UpdateSearchChannel 改一个渠道。apiKey 为 nil 表示 Key 不变。
func (s *Store) UpdateSearchChannel(id, name, provider, endpoint string, apiKey *string) (SearchChannel, error) {
	current, err := s.GetSearchChannel(id)
	if err != nil {
		return current, err
	}
	current.Name, current.Provider, current.Endpoint = name, provider, endpoint
	if apiKey != nil {
		current.APIKey = *apiKey
	}
	current.UpdatedAt = time.Now().UTC()
	_, err = s.db.Exec(`UPDATE search_channels SET name = ?, provider = ?, endpoint = ?, api_key = ?, updated_at = ? WHERE id = ?`,
		current.Name, current.Provider, current.Endpoint, current.APIKey, timeStr(current.UpdatedAt), id)
	return current, err
}

// DeleteSearchChannel 删一个渠道；删的是正在用的那个，就退回内置渠道。
func (s *Store) DeleteSearchChannel(id string) error {
	res, err := s.db.Exec(`DELETE FROM search_channels WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrSearchChannelNotFound
	}
	return nil
}

// SetActiveSearchChannel 选用一个渠道；id 为空 = 用内置渠道。一条语句改完，任何时刻至多一行 active。
func (s *Store) SetActiveSearchChannel(id string) error {
	if id != "" {
		if _, err := s.GetSearchChannel(id); err != nil {
			return err
		}
	}
	_, err := s.db.Exec(`UPDATE search_channels SET active = CASE WHEN id = ? THEN 1 ELSE 0 END`, id)
	return err
}
