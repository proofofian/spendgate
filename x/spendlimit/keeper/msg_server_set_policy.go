package keeper

import (
	"context"

	"spendgate/x/spendlimit/types"

	errorsmod "cosmossdk.io/errors"
)

// SetPolicy stores a spending policy. The signer (creator) is the owner.
func (k msgServer) SetPolicy(ctx context.Context, msg *types.MsgSetPolicy) (*types.MsgSetPolicyResponse, error) {
	if _, err := k.addressCodec.StringToBytes(msg.Creator); err != nil {
		return nil, errorsmod.Wrap(err, "invalid owner address")
	}
	if err := k.Keeper.SetPolicy(ctx, msg.Creator, msg.Agent, msg.PerTxCap, msg.DailyCap, msg.Allowlist, msg.ExpiresAt); err != nil {
		return nil, err
	}
	return &types.MsgSetPolicyResponse{}, nil
}
