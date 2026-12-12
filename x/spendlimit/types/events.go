package types

// Event types and attribute keys emitted by the spendlimit module.
const (
	EventTypePolicySet     = "policy_set"
	EventTypePolicyRevoked = "policy_revoked"
	EventTypeSpendAllowed  = "spend_allowed"

	AttributeKeyOwner      = "owner"
	AttributeKeyAgent      = "agent"
	AttributeKeyRecipient  = "recipient"
	AttributeKeyAmount     = "amount"
	AttributeKeyPerTxCap   = "per_tx_cap"
	AttributeKeyDailyCap   = "daily_cap"
	AttributeKeyExpiresAt  = "expires_at"
	AttributeKeySpentToday = "spent_today"
)
