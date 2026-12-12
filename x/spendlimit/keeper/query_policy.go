package keeper

import (
	"context"
	"errors"

	"spendgate/x/spendlimit/types"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Policy returns the policy for (owner, agent) as it stands at the current block.
func (q queryServer) Policy(ctx context.Context, req *types.QueryPolicyRequest) (*types.QueryPolicyResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}
	p, err := q.k.GetPolicy(ctx, req.Owner, req.Agent)
	if errors.Is(err, types.ErrNoPolicy) {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	if errors.Is(err, types.ErrInvalidAddress) {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &types.QueryPolicyResponse{
		PerTxCap:   p.PerTxCap,
		DailyCap:   p.DailyCap,
		Allowlist:  p.Allowlist,
		ExpiresAt:  p.ExpiresAt,
		SpentToday: p.SpentToday,
		Day:        p.Day,
	}, nil
}
