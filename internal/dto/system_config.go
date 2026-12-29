package dto

type SystemConfigResp struct {
	Email  EmailConfig      `json:"email"`
	Bark   BarkConfig       `json:"bark"`
	Config PanelSettings    `json:"config"`
	Log    LogConfig        `json:"log"`
	Backup BackupConfigResp `json:"backup"`
}

type UpdateSystemConfigReq struct {
	Email  EmailConfig   `json:"email"`
	Bark   *BarkConfig   `json:"bark"`
	Config PanelSettings `json:"config"`
	Log    LogConfig     `json:"log"`
	Backup BackupConfig  `json:"backup"`
}

type PublicSystemConfigResp struct {
	PanelSettings
	Host          string `json:"host"`
	Version       string `json:"version"`
	DaemonVersion string `json:"daemonVersion,omitempty"`
}

type EmailConfig struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	FromEmail string `json:"fromEmail"`
}

type BarkConfig struct {
	ServerURL string `json:"serverUrl"`
	DeviceKey string `json:"deviceKey"`
}

type PanelSettings struct {
	SiteTitle string `json:"siteTitle"`
	LogoURL   string `json:"logoUrl"`
	Copyright string `json:"copyright"`
}

type LogConfig struct {
	RetentionDays int    `json:"retentionDays"`
	Level         string `json:"level"`
}

type BackupConfigResp struct {
	BackupConfig
	Supported bool `json:"supported"`
}

type BackupConfig struct {
	AutoBackup     bool `json:"autoBackup"`
	RetentionCount int  `json:"retentionCount"`
}
