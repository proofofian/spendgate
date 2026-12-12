package types

// DONTCOVER

import (
	"cosmossdk.io/errors"
)

// x/spendlimit module sentinel errors
var (
	ErrInvalidSigner    = errors.Register(ModuleName, 1100, "expected gov account as only signer for proposal message")
	ErrInvalidPolicy    = errors.Register(ModuleName, 1101, "invalid policy")
	ErrNoPolicy         = errors.Register(ModuleName, 1102, "no policy for this owner and agent")
	ErrPolicyExpired    = errors.Register(ModuleName, 1103, "policy expired")
	ErrNotAllowlisted   = errors.Register(ModuleName, 1104, "recipient not on the allowlist")
	ErrWrongDenom       = errors.Register(ModuleName, 1105, "wrong denom")
	ErrOverPerTxCap     = errors.Register(ModuleName, 1106, "amount over per-payment cap")
	ErrOverDailyCap     = errors.Register(ModuleName, 1107, "amount over daily cap")
	ErrInvalidAmount    = errors.Register(ModuleName, 1108, "invalid amount")
	ErrInvalidAddress   = errors.Register(ModuleName, 1109, "invalid address")
	ErrBlockedRecipient = errors.Register(ModuleName, 1110, "recipient is a blocked address")
)
