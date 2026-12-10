package adminsettings

import "time"

// AdminSetting is one admin_settings row, a key/value pair. The value
// column is nullable, but nothing writes null, so it is a plain string
// here: empty when unset.
type AdminSetting struct {
	Key       string    `json:"key"       doc:"E.g. discord_webhook_se."`
	Value     string    `json:"value"     doc:"Empty when unset."`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// AdminSettingInput is a setting's new value.
type AdminSettingInput struct {
	Value string `json:"value"`
}
