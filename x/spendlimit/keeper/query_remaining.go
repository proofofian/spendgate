package keeper

import (
	"context"
	"errors"

	"spendgate/x/spendlimit/types"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Remaining returns today's remaining allowance for (owner, agent).
func (q queryServer) Remaining(ctx context.Context, req *types.QueryRemainingRequest) (*types.QueryRemainingResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}
	amt, err := q.k.Remaining(ctx, req.Owner, req.Agent)
	if errors.Is(err, types.ErrNoPolicy) {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	if errors.Is(err, types.ErrInvalidAddress) {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &types.QueryRemainingResponse{Amount: amt}, nil
}
