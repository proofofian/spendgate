package keeper

import (
	"context"

	"spendgate/x/spendlimit/types"

	errorsmod "cosmossdk.io/errors"
)

// RevokePolicy deletes a spending policy. The signer (creator) is the owner.
func (k msgServer) RevokePolicy(ctx context.Context, msg *types.MsgRevokePolicy) (*types.MsgRevokePolicyResponse, error) {
	if _, err := k.addressCodec.StringToBytes(msg.Creator); err != nil {
		return nil, errorsmod.Wrap(err, "invalid owner address")
	}
	if err := k.Keeper.RevokePolicy(ctx, msg.Creator, msg.Agent); err != nil {
		return nil, err
	}
	return &types.MsgRevokePolicyResponse{}, nil
}
