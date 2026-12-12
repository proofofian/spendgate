package keeper

import (
	"context"

	"spendgate/x/spendlimit/types"

	errorsmod "cosmossdk.io/errors"
)

// Spend pays from the owner's account under the owner's policy. The signer (creator) is the agent.
func (k msgServer) Spend(ctx context.Context, msg *types.MsgSpend) (*types.MsgSpendResponse, error) {
	if _, err := k.addressCodec.StringToBytes(msg.Creator); err != nil {
		return nil, errorsmod.Wrap(err, "invalid agent address")
	}
	if err := k.Keeper.Spend(ctx, msg.Creator, msg.Owner, msg.To, msg.Amount); err != nil {
		return nil, err
	}
	return &types.MsgSpendResponse{}, nil
}
