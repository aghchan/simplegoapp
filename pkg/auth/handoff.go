package auth

import "time"

// Handoff is one phone sign-in between its callback and its redemption. An app
// that lists app.AppSignIn registers it in its models.
type Handoff struct {
	CodeHash  []byte    `gorm:"primaryKey;type:bytea"` // SHA-256 of the id inside the one-time code
	Subject   string    `gorm:"type:varchar(255);not null;index"`
	Email     string    `gorm:"type:varchar(320);not null;default:''"`
	Challenge string    `gorm:"type:varchar(43);not null"` // the app's, checked against its verifier
	ExpiresAt time.Time `gorm:"not null;index"`
}

func (Handoff) TableName() string { return "auth_handoffs" }
