package types

import (
	"fmt"

	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

// DefaultGenesis returns the default genesis state
func DefaultGenesis() *GenesisState {
	return &GenesisState{
		Params:   DefaultParams(),
		Policies: []PolicyEntry{},
	}
}

// Validate performs basic genesis state validation returning an error upon any
// failure. Addresses are checked against the chain's account prefix (spend).
func (gs GenesisState) Validate() error {
	if err := gs.Params.Validate(); err != nil {
		return err
	}
	codec := addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	checkAddr := func(i int, field, s string) (string, error) {
		bz, err := codec.StringToBytes(s)
		if err != nil {
			return "", fmt.Errorf("policies[%d]: invalid %s %q: %w", i, field, s, err)
		}
		return codec.BytesToString(bz)
	}

	seen := make(map[string]bool, len(gs.Policies))
	for i, e := range gs.Policies {
		owner, err := checkAddr(i, "owner", e.Owner)
		if err != nil {
			return err
		}
		agent, err := checkAddr(i, "agent", e.Agent)
		if err != nil {
			return err
		}
		key := owner + "/" + agent
		if seen[key] {
			return fmt.Errorf("policies[%d]: duplicate policy for owner %s and agent %s", i, owner, agent)
		}
		seen[key] = true

		p := e.Policy
		if !p.PerTxCap.IsValid() || !p.PerTxCap.IsPositive() {
			return fmt.Errorf("policies[%d]: per_tx_cap must be a positive coin, got %s", i, p.PerTxCap)
		}
		if !p.DailyCap.IsValid() || !p.DailyCap.IsPositive() {
			return fmt.Errorf("policies[%d]: daily_cap must be a positive coin, got %s", i, p.DailyCap)
		}
		if p.PerTxCap.Denom != p.DailyCap.Denom {
			return fmt.Errorf("policies[%d]: per_tx_cap and daily_cap use different denoms (%s, %s)", i, p.PerTxCap.Denom, p.DailyCap.Denom)
		}
		if p.PerTxCap.Amount.GT(p.DailyCap.Amount) {
			return fmt.Errorf("policies[%d]: per_tx_cap %s is above daily_cap %s", i, p.PerTxCap, p.DailyCap)
		}
		for j, a := range p.Allowlist {
			if _, err := codec.StringToBytes(a); err != nil {
				return fmt.Errorf("policies[%d]: invalid allowlist[%d] %q: %w", i, j, a, err)
			}
		}
	}
	return nil
}
