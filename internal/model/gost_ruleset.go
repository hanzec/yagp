package model

import "time"

// GostRuleset stores a subscription and its last successful conversion.
type GostRuleset struct {
	ID        uint       `gorm:"primaryKey" json:"id"`
	Name      string     `gorm:"size:100" json:"name"`
	URL       string     `gorm:"type:text" json:"url"`
	NodeIDs   []uint     `gorm:"serializer:json;type:text" json:"node_ids"`
	Matchers  []string   `gorm:"serializer:json;type:longtext" json:"matchers"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

type GostRulesetSummary struct {
	ID           uint       `json:"id"`
	Name         string     `json:"name"`
	URL          string     `json:"url"`
	MatcherCount int        `json:"matcher_count"`
	UpdatedAt    *time.Time `json:"updated_at"`
}

func (r *GostRuleset) Summary() GostRulesetSummary {
	return GostRulesetSummary{ID: r.ID, Name: r.Name, URL: r.URL, MatcherCount: len(r.Matchers), UpdatedAt: r.UpdatedAt}
}
