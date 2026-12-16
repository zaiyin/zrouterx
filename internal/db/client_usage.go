// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import "fmt"

// ClientUsageSummary is one (client key, client IP) pair's token spend in a
// window: who called, from where, how much, and when last. ClientKey is the
// masked ledger value; ClientName is the key label stamped at request time.
type ClientUsageSummary struct {
	ClientKey        string `json:"clientKey"`
	ClientName       string `json:"clientName"`
	ClientIP         string `json:"clientIp"`
	Requests         int    `json:"requests"`
	PromptTokens     int64  `json:"promptTokens"`
	CompletionTokens int64  `json:"completionTokens"`
	TotalTokens      int64  `json:"totalTokens"`
	LastUsedAt       string `json:"lastUsedAt"`
}

// RecentClientUsage is one ledger row for token tracking: the destination
// (provider/model/combo that actually served), the caller (key label +
// masked key + IP), and the tokens the upstream reported.
type RecentClientUsage struct {
	Timestamp        string `json:"timestamp"`
	ClientKey        string `json:"clientKey"`
	ClientName       string `json:"clientName"`
	ClientIP         string `json:"clientIp"`
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	ComboName        string `json:"comboName"`
	Endpoint         string `json:"endpoint"`
	PromptTokens     int    `json:"promptTokens"`
	CompletionTokens int    `json:"completionTokens"`
	TotalTokens      int    `json:"totalTokens"`
	Status           string `json:"status"`
}

// GetClientUsageSummary groups the window's ledger by caller and address,
// most tokens first. Rows written before clientIp existed group under an
// empty IP rather than disappearing. Empty result (not an error) on a
// ledger without the tracking columns.
func (r *Repo) GetClientUsageSummary(since string, limit int) ([]ClientUsageSummary, error) {
	out := []ClientUsageSummary{}
	if !r.usageClientColumnsPresent() {
		return out, nil
	}
	if limit < 1 {
		limit = 1
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := r.db.Query( //nolint:noctx,rowserrcheck
		`SELECT COALESCE(clientKey, ''), COALESCE(MAX(clientName), ''), COALESCE(clientIp, ''),
		        COUNT(*), COALESCE(SUM(promptTokens), 0), COALESCE(SUM(completionTokens), 0),
		        COALESCE(MAX(timestamp), '')
		   FROM usageHistory
		  WHERE timestamp >= ? AND COALESCE(clientKey, '') != ''
		  GROUP BY clientKey, clientIp
		  ORDER BY SUM(promptTokens + completionTokens) DESC LIMIT ?`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("client usage summary: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var s ClientUsageSummary
		if err := rows.Scan(&s.ClientKey, &s.ClientName, &s.ClientIP, &s.Requests,
			&s.PromptTokens, &s.CompletionTokens, &s.LastUsedAt); err != nil {
			return nil, fmt.Errorf("scan client usage summary: %w", err)
		}
		s.TotalTokens = s.PromptTokens + s.CompletionTokens
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read client usage summary: %w", err)
	}
	return out, nil
}

// GetRecentClientUsage returns the newest ledger rows in the window,
// optionally filtered to one masked client key and/or one client IP
// (exact match; empty means no filter).
func (r *Repo) GetRecentClientUsage(since, clientKey, clientIP string, limit int) ([]RecentClientUsage, error) {
	out := []RecentClientUsage{}
	if !r.usageClientColumnsPresent() {
		return out, nil
	}
	if limit < 1 {
		limit = 1
	}
	if limit > 200 {
		limit = 200
	}
	combo := "''"
	if r.usageComboColumnPresent() {
		combo = "COALESCE(comboName, '')"
	}
	rows, err := r.db.Query( //nolint:noctx,rowserrcheck
		`SELECT timestamp, COALESCE(clientKey, ''), COALESCE(clientName, ''), COALESCE(clientIp, ''),
		        COALESCE(provider, ''), COALESCE(model, ''), `+combo+`, COALESCE(endpoint, ''),
		        COALESCE(promptTokens, 0), COALESCE(completionTokens, 0), COALESCE(status, '')
		   FROM usageHistory
		  WHERE timestamp >= ?
		    AND (? = '' OR clientKey = ?)
		    AND (? = '' OR clientIp = ?)
		  ORDER BY timestamp DESC, id DESC LIMIT ?`,
		since, clientKey, clientKey, clientIP, clientIP, limit)
	if err != nil {
		return nil, fmt.Errorf("recent client usage: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var u RecentClientUsage
		if err := rows.Scan(&u.Timestamp, &u.ClientKey, &u.ClientName, &u.ClientIP,
			&u.Provider, &u.Model, &u.ComboName, &u.Endpoint,
			&u.PromptTokens, &u.CompletionTokens, &u.Status); err != nil {
			return nil, fmt.Errorf("scan recent client usage: %w", err)
		}
		u.TotalTokens = u.PromptTokens + u.CompletionTokens
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read recent client usage: %w", err)
	}
	return out, nil
}
