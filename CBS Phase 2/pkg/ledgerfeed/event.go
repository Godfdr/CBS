package ledgerfeed

import (
	"time"

	"github.com/google/uuid"
)

// EntryEvent is the wire format broadcast to dashboard clients whenever a
// ledger entry settles.
type EntryEvent struct {
	Type          string    `json:"type"` // always "entry_settled"
	ID            uuid.UUID `json:"id"`
	TransactionID uuid.UUID `json:"transaction_id"`
	AccountID     uuid.UUID `json:"account_id"`
	Direction     string    `json:"direction"`
	AmountKobo    int64     `json:"amount_kobo"`
	Currency      string    `json:"currency"`
	EntryCode     string    `json:"entry_code,omitempty"`
	Description   string    `json:"description,omitempty"`
	SettledAt     time.Time `json:"settled_at"`
}
