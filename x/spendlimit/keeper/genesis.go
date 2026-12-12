package keeper

import (
	"context"

	"cosmossdk.io/collections"

	"spendgate/x/spendlimit/types"
)

// InitGenesis initializes the module's state from a provided genesis state.
func (k Keeper) InitGenesis(ctx context.Context, genState types.GenesisState) error {
	if err := k.Params.Set(ctx, genState.Params); err != nil {
		return err
	}
	for _, e := range genState.Policies {
		owner, _, err := k.canonicalAddress(e.Owner, "owner")
		if err != nil {
			return err
		}
		agent, _, err := k.canonicalAddress(e.Agent, "agent")
		if err != nil {
			return err
		}
		if err := k.Policies.Set(ctx, collections.Join(owner, agent), e.Policy); err != nil {
			return err
		}
	}
	return nil
}

// ExportGenesis returns the module's exported genesis, including every policy.
func (k Keeper) ExportGenesis(ctx context.Context) (*types.GenesisState, error) {
	var err error

	genesis := types.DefaultGenesis()
	genesis.Params, err = k.Params.Get(ctx)
	if err != nil {
		return nil, err
	}

	err = k.Policies.Walk(ctx, nil, func(key collections.Pair[string, string], p types.Policy) (bool, error) {
		genesis.Policies = append(genesis.Policies, types.PolicyEntry{
			Owner:  key.K1(),
			Agent:  key.K2(),
			Policy: p,
		})
		return false, nil
	})
	if err != nil {
		return nil, err
	}

	return genesis, nil
}
