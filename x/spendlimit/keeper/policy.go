package keeper

import (
	"context"
	"errors"
	"strconv"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"spendgate/x/spendlimit/types"
)

// blockClock returns the block time in unix seconds and the UTC day number it falls in.
func blockClock(ctx context.Context) (now uint64, day uint64) {
	t := sdk.UnwrapSDKContext(ctx).BlockTime().Unix()
	if t < 0 {
		t = 0
	}
	return uint64(t), uint64(t) / types.SecondsPerDay
}

// canonicalAddress checks that s is a valid address for this chain's prefix and
// returns its canonical string form.
func (k Keeper) canonicalAddress(s, field string) (string, sdk.AccAddress, error) {
	bz, err := k.addressCodec.StringToBytes(s)
	if err != nil {
		return "", nil, errorsmod.Wrapf(types.ErrInvalidAddress, "%s %q: %s", field, s, err)
	}
	out, err := k.addressCodec.BytesToString(bz)
	if err != nil {
		return "", nil, errorsmod.Wrapf(types.ErrInvalidAddress, "%s %q: %s", field, s, err)
	}
	return out, sdk.AccAddress(bz), nil
}

// expired reports whether a policy with this expiry is no longer valid at block time now.
// A policy expires at the exact second expires_at; 0 means it never expires.
func expired(expiresAt, now uint64) bool {
	return expiresAt != 0 && now >= expiresAt
}

// effective returns the policy as it stands at the given day: spent_today is reset
// to zero when the stored day is not today.
func effective(p types.Policy, today uint64) types.Policy {
	if p.Day != today {
		p.SpentToday = sdk.NewCoin(p.DailyCap.Denom, sdkmath.ZeroInt())
		p.Day = today
	}
	return p
}

// SetPolicy validates and stores a policy for (owner, agent), replacing any existing one
// and resetting spent_today.
func (k Keeper) SetPolicy(ctx context.Context, owner, agent string, perTxCap, dailyCap sdk.Coin, allowlist []string, expiresAt uint64) error {
	owner, _, err := k.canonicalAddress(owner, "owner")
	if err != nil {
		return err
	}
	agent, _, err = k.canonicalAddress(agent, "agent")
	if err != nil {
		return err
	}
	if !perTxCap.IsValid() || !perTxCap.IsPositive() {
		return errorsmod.Wrapf(types.ErrInvalidPolicy, "per_tx_cap must be a positive coin, got %s", perTxCap)
	}
	if !dailyCap.IsValid() || !dailyCap.IsPositive() {
		return errorsmod.Wrapf(types.ErrInvalidPolicy, "daily_cap must be a positive coin, got %s", dailyCap)
	}
	if perTxCap.Denom != dailyCap.Denom {
		return errorsmod.Wrapf(types.ErrInvalidPolicy, "per_tx_cap and daily_cap must use the same denom, got %s and %s", perTxCap.Denom, dailyCap.Denom)
	}
	if perTxCap.Amount.GT(dailyCap.Amount) {
		return errorsmod.Wrapf(types.ErrInvalidPolicy, "per_tx_cap %s is above daily_cap %s", perTxCap, dailyCap)
	}
	clean := make([]string, 0, len(allowlist))
	for _, a := range allowlist {
		c, bz, err := k.canonicalAddress(a, "allowlist entry")
		if err != nil {
			return errorsmod.Wrap(types.ErrInvalidPolicy, err.Error())
		}
		if k.bankKeeper.BlockedAddr(bz) {
			return errorsmod.Wrapf(types.ErrBlockedRecipient, "allowlist entry %s", c)
		}
		clean = append(clean, c)
	}
	now, today := blockClock(ctx)
	if expiresAt != 0 && expiresAt <= now {
		return errorsmod.Wrapf(types.ErrInvalidPolicy, "expires_at %d is not in the future (block time %d)", expiresAt, now)
	}

	p := types.Policy{
		PerTxCap:   perTxCap,
		DailyCap:   dailyCap,
		Allowlist:  clean,
		ExpiresAt:  expiresAt,
		SpentToday: sdk.NewCoin(dailyCap.Denom, sdkmath.ZeroInt()),
		Day:        today,
	}
	if err := k.Policies.Set(ctx, collections.Join(owner, agent), p); err != nil {
		return err
	}
	sdk.UnwrapSDKContext(ctx).EventManager().EmitEvent(sdk.NewEvent(types.EventTypePolicySet,
		sdk.NewAttribute(types.AttributeKeyOwner, owner),
		sdk.NewAttribute(types.AttributeKeyAgent, agent),
		sdk.NewAttribute(types.AttributeKeyPerTxCap, perTxCap.String()),
		sdk.NewAttribute(types.AttributeKeyDailyCap, dailyCap.String()),
		sdk.NewAttribute(types.AttributeKeyExpiresAt, strconv.FormatUint(expiresAt, 10)),
	))
	return nil
}

// RevokePolicy deletes the policy for (owner, agent).
func (k Keeper) RevokePolicy(ctx context.Context, owner, agent string) error {
	owner, _, err := k.canonicalAddress(owner, "owner")
	if err != nil {
		return err
	}
	agent, _, err = k.canonicalAddress(agent, "agent")
	if err != nil {
		return err
	}
	key := collections.Join(owner, agent)
	has, err := k.Policies.Has(ctx, key)
	if err != nil {
		return err
	}
	if !has {
		return errorsmod.Wrapf(types.ErrNoPolicy, "owner %s, agent %s", owner, agent)
	}
	if err := k.Policies.Remove(ctx, key); err != nil {
		return err
	}
	sdk.UnwrapSDKContext(ctx).EventManager().EmitEvent(sdk.NewEvent(types.EventTypePolicyRevoked,
		sdk.NewAttribute(types.AttributeKeyOwner, owner),
		sdk.NewAttribute(types.AttributeKeyAgent, agent),
	))
	return nil
}

// GetPolicy returns the policy for (owner, agent) as it stands at the current block
// (spent_today reset if the UTC day changed).
func (k Keeper) GetPolicy(ctx context.Context, owner, agent string) (types.Policy, error) {
	owner, _, err := k.canonicalAddress(owner, "owner")
	if err != nil {
		return types.Policy{}, err
	}
	agent, _, err = k.canonicalAddress(agent, "agent")
	if err != nil {
		return types.Policy{}, err
	}
	p, err := k.Policies.Get(ctx, collections.Join(owner, agent))
	if errors.Is(err, collections.ErrNotFound) {
		return types.Policy{}, errorsmod.Wrapf(types.ErrNoPolicy, "owner %s, agent %s", owner, agent)
	}
	if err != nil {
		return types.Policy{}, err
	}
	_, today := blockClock(ctx)
	return effective(p, today), nil
}

// Remaining returns how much the agent can still spend today for the owner.
// It is zero once the policy has expired.
func (k Keeper) Remaining(ctx context.Context, owner, agent string) (sdk.Coin, error) {
	p, err := k.GetPolicy(ctx, owner, agent)
	if err != nil {
		return sdk.Coin{}, err
	}
	now, _ := blockClock(ctx)
	if expired(p.ExpiresAt, now) || p.SpentToday.Amount.GTE(p.DailyCap.Amount) {
		return sdk.NewCoin(p.DailyCap.Denom, sdkmath.ZeroInt()), nil
	}
	return p.DailyCap.Sub(p.SpentToday), nil
}

// Spend moves amount from owner to recipient on behalf of agent, if the policy allows it.
// Rules are checked in this order: policy exists, not expired, recipient allowlisted,
// denom, per-payment cap, daily cap. spent_today and the bank send happen together:
// if the send fails, nothing is recorded.
func (k Keeper) Spend(ctx context.Context, agent, owner, recipient string, amount sdk.Coin) error {
	agent, _, err := k.canonicalAddress(agent, "agent")
	if err != nil {
		return err
	}
	owner, ownerAddr, err := k.canonicalAddress(owner, "owner")
	if err != nil {
		return err
	}
	recipient, recipientAddr, err := k.canonicalAddress(recipient, "recipient")
	if err != nil {
		return err
	}
	if !amount.IsValid() || !amount.IsPositive() {
		return errorsmod.Wrapf(types.ErrInvalidAmount, "amount must be a positive coin, got %s", amount)
	}

	key := collections.Join(owner, agent)
	p, err := k.Policies.Get(ctx, key)
	if errors.Is(err, collections.ErrNotFound) {
		return errorsmod.Wrapf(types.ErrNoPolicy, "owner %s, agent %s", owner, agent)
	}
	if err != nil {
		return err
	}
	now, today := blockClock(ctx)
	if expired(p.ExpiresAt, now) {
		return errorsmod.Wrapf(types.ErrPolicyExpired, "expired at %d, block time %d", p.ExpiresAt, now)
	}
	allowed := false
	for _, a := range p.Allowlist {
		if a == recipient {
			allowed = true
			break
		}
	}
	if !allowed {
		return errorsmod.Wrapf(types.ErrNotAllowlisted, "%s", recipient)
	}
	// Second check: an address can become blocked after the policy was set.
	if k.bankKeeper.BlockedAddr(recipientAddr) {
		return errorsmod.Wrapf(types.ErrBlockedRecipient, "%s", recipient)
	}
	if amount.Denom != p.PerTxCap.Denom {
		return errorsmod.Wrapf(types.ErrWrongDenom, "policy uses %s, got %s", p.PerTxCap.Denom, amount.Denom)
	}
	if amount.Amount.GT(p.PerTxCap.Amount) {
		return errorsmod.Wrapf(types.ErrOverPerTxCap, "%s is above %s", amount, p.PerTxCap)
	}
	p = effective(p, today)
	newSpent := p.SpentToday.Add(amount)
	if newSpent.Amount.GT(p.DailyCap.Amount) {
		return errorsmod.Wrapf(types.ErrOverDailyCap, "spent today %s + %s would exceed %s", p.SpentToday, amount, p.DailyCap)
	}

	// Record and send in a cache so that a failed send leaves no trace, even outside a tx.
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	cacheCtx, write := sdkCtx.CacheContext()
	p.SpentToday = newSpent
	if err := k.Policies.Set(cacheCtx, key, p); err != nil {
		return err
	}
	if err := k.bankKeeper.SendCoins(cacheCtx, ownerAddr, recipientAddr, sdk.NewCoins(amount)); err != nil {
		return err
	}
	write()
	sdkCtx.EventManager().EmitEvent(sdk.NewEvent(types.EventTypeSpendAllowed,
		sdk.NewAttribute(types.AttributeKeyOwner, owner),
		sdk.NewAttribute(types.AttributeKeyAgent, agent),
		sdk.NewAttribute(types.AttributeKeyRecipient, recipient),
		sdk.NewAttribute(types.AttributeKeyAmount, amount.String()),
		sdk.NewAttribute(types.AttributeKeySpentToday, newSpent.String()),
	))
	return nil
}
