package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Channel 是一个上游渠道。
type Channel struct {
	ID           int64
	Name         string
	BaseURL      string
	APIKey       string
	SystemPrompt string // 前置系统提示词，转发时注入到请求的系统消息最前面
	Priority     int
	Enabled      bool
	CreatedAt    time.Time
}

var channelCols = "id, name, base_url, api_key, system_prompt, priority, enabled, created_at"

func scanChannel(row interface{ Scan(...any) error }) (*Channel, error) {
	var (
		c  Channel
		ct time.Time
	)
	if err := row.Scan(&c.ID, &c.Name, &c.BaseURL, &c.APIKey, &c.SystemPrompt, &c.Priority, &c.Enabled, &ct); err != nil {
		return nil, err
	}
	c.CreatedAt = ct.UTC()
	return &c, nil
}

// MaskKey 返回打码后的 key（保留首尾各 4 位），供列表展示。
func MaskKey(k string) string {
	if len(k) <= 8 {
		return "****"
	}
	return k[:4] + "****" + k[len(k)-4:]
}

// CreateChannel 新建渠道。
func (s *Store) CreateChannel(ctx context.Context, name, baseURL, apiKey, systemPrompt string, priority int) (*Channel, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO channels (name, base_url, api_key, system_prompt, priority) VALUES (?, ?, ?, ?, ?)`,
		name, baseURL, apiKey, systemPrompt, priority)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetChannel(ctx, id)
}

// GetChannel 按 id 查询。
func (s *Store) GetChannel(ctx context.Context, id int64) (*Channel, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+channelCols+` FROM channels WHERE id = ?`, id)
	c, err := scanChannel(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// ListChannels 按 priority 降序、id 升序返回全部渠道（api_key 打码，不回显明文）。
func (s *Store) ListChannels(ctx context.Context) ([]Channel, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+channelCols+` FROM channels ORDER BY priority DESC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Channel
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		c.APIKey = MaskKey(c.APIKey)
		list = append(list, *c)
	}
	return list, rows.Err()
}

// UpdateChannel 更新渠道（apiKey 为空表示保持不变）。
func (s *Store) UpdateChannel(ctx context.Context, c *Channel) error {
	// apiKey 为空 → 保留原值
	var apiKey string
	if c.APIKey != "" {
		apiKey = c.APIKey
	} else {
		row := s.db.QueryRowContext(ctx, `SELECT api_key FROM channels WHERE id = ?`, c.ID)
		if err := row.Scan(&apiKey); err != nil {
			return err
		}
	}
	res, err := s.db.ExecContext(ctx, `UPDATE channels SET name=?, base_url=?, api_key=?, system_prompt=?, priority=?, enabled=? WHERE id=?`,
		c.Name, c.BaseURL, apiKey, c.SystemPrompt, c.Priority, c.Enabled, c.ID)
	if err != nil {
		return err
	}
	return notFoundIfNoRows(res)
}

// DeleteChannel 删除渠道（模型关联随外键级联删除）。
func (s *Store) DeleteChannel(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM channels WHERE id=?`, id)
	if err != nil {
		return err
	}
	return notFoundIfNoRows(res)
}

// ChannelModelEntry 是渠道下的一个模型条目：Model 为上游真实名，Alias 为对下游暴露的名（空 = 与上游同名）。
type ChannelModelEntry struct {
	Model string `json:"model"`
	Alias string `json:"alias"`
}

// ListChannelModels 返回渠道下已配置的模型条目列表。
func (s *Store) ListChannelModels(ctx context.Context, channelID int64) ([]ChannelModelEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT model, model_alias FROM channel_models WHERE channel_id = ? ORDER BY model`, channelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ChannelModelEntry
	for rows.Next() {
		var e ChannelModelEntry
		if err := rows.Scan(&e.Model, &e.Alias); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

// SetChannelModels 全量替换渠道的模型列表（空切片清空）。
func (s *Store) SetChannelModels(ctx context.Context, channelID int64, models []ChannelModelEntry) error {
	// 去重去空：同上游名只保留第一条
	seen := map[string]bool{}
	clean := make([]ChannelModelEntry, 0, len(models))
	for _, m := range models {
		m.Model = strings.TrimSpace(m.Model)
		m.Alias = strings.TrimSpace(m.Alias)
		if m.Model == "" || seen[m.Model] {
			continue
		}
		seen[m.Model] = true
		clean = append(clean, m)
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM channel_models WHERE channel_id = ?`, channelID); err != nil {
			return err
		}
		for _, m := range clean {
			if _, err := tx.ExecContext(ctx, `INSERT INTO channel_models (channel_id, model, model_alias) VALUES (?, ?, ?)`, channelID, m.Model, m.Alias); err != nil {
				return err
			}
		}
		return nil
	})
}

// ChannelModel 是「渠道 + 模型」组合，转发时的候选单元。
type ChannelModel struct {
	ChannelID    int64
	ChannelName  string
	BaseURL      string
	APIKey       string
	SystemPrompt string // 该渠道的前置系统提示词
	Priority     int
	Model        string // 上游真实模型名
}

// matchesModel 已内联进 SelectCandidates 的 SQL 条件。

// SelectCandidates 按下游模型名挑选可用候选：渠道启用 + 别名或本名精确匹配，按渠道优先级降序。
func (s *Store) SelectCandidates(ctx context.Context, model string) ([]ChannelModel, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT c.id, c.name, c.base_url, c.api_key, c.system_prompt, c.priority, cm.model
FROM channel_models cm
JOIN channels c ON c.id = cm.channel_id
WHERE (cm.model_alias = ? OR (cm.model_alias = '' AND cm.model = ?)) AND c.enabled = 1
ORDER BY c.priority DESC, c.id ASC`, model, model)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ChannelModel
	for rows.Next() {
		var m ChannelModel
		if err := rows.Scan(&m.ChannelID, &m.ChannelName, &m.BaseURL, &m.APIKey, &m.SystemPrompt, &m.Priority, &m.Model); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// ListAllModels 返回去重后的全部下游可见模型名（渠道启用），供 /v1/models。
// 有别名的条目只暴露别名，不再暴露上游本名。
func (s *Store) ListAllModels(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT DISTINCT CASE WHEN cm.model_alias != '' THEN cm.model_alias ELSE cm.model END
FROM channel_models cm
JOIN channels c ON c.id = cm.channel_id
WHERE c.enabled = 1
ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}
