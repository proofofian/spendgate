package types_test

import (
	"testing"

	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"spendgate/x/spendlimit/types"
)

// The app sets the account prefix to "spend" at startup; do the same for these tests.
func init() {
	cfg := sdk.GetConfig()
	cfg.SetBech32PrefixForAccount("spend", "spendpub")
}

func spendAddr(t *testing.T, b byte) string {
	t.Helper()
	bz := make([]byte, 20)
	for i := range bz {
		bz[i] = b
	}
	s, err := addresscodec.NewBech32Codec("spend").BytesToString(bz)
	require.NoError(t, err)
	return s
}

func validEntry(t *testing.T, owner, agent byte) types.PolicyEntry {
	return types.PolicyEntry{
		Owner: spendAddr(t, owner),
		Agent: spendAddr(t, agent),
		Policy: types.Policy{
			PerTxCap:   sdk.NewInt64Coin("stake", 1000),
			DailyCap:   sdk.NewInt64Coin("stake", 2500),
			Allowlist:  []string{spendAddr(t, 9)},
			SpentToday: sdk.NewInt64Coin("stake", 0),
		},
	}
}

func TestGenesisValidatePolicies(t *testing.T) {
	gen := func(entries ...types.PolicyEntry) *types.GenesisState {
		g := types.DefaultGenesis()
		g.Policies = entries
		return g
	}
	t.Run("valid policies", func(t *testing.T) {
		require.NoError(t, gen(validEntry(t, 1, 2), validEntry(t, 1, 3), validEntry(t, 4, 2)).Validate())
	})
	t.Run("duplicate owner and agent pair", func(t *testing.T) {
		err := gen(validEntry(t, 1, 2), validEntry(t, 1, 2)).Validate()
		require.ErrorContains(t, err, "duplicate")
	})
	t.Run("bad owner address", func(t *testing.T) {
		e := validEntry(t, 1, 2)
		e.Owner = "spend1notanaddress"
		require.ErrorContains(t, gen(e).Validate(), "invalid owner")
	})
	t.Run("address with the wrong prefix", func(t *testing.T) {
		e := validEntry(t, 1, 2)
		bz := make([]byte, 20)
		cosmos, err := addresscodec.NewBech32Codec("cosmos").BytesToString(bz)
		require.NoError(t, err)
		e.Agent = cosmos
		require.ErrorContains(t, gen(e).Validate(), "invalid agent")
	})
	t.Run("bad allowlist entry", func(t *testing.T) {
		e := validEntry(t, 1, 2)
		e.Policy.Allowlist = []string{"shop"}
		require.ErrorContains(t, gen(e).Validate(), "allowlist")
	})
	t.Run("zero cap", func(t *testing.T) {
		e := validEntry(t, 1, 2)
		e.Policy.PerTxCap = sdk.NewInt64Coin("stake", 0)
		require.ErrorContains(t, gen(e).Validate(), "per_tx_cap")
	})
	t.Run("different denoms", func(t *testing.T) {
		e := validEntry(t, 1, 2)
		e.Policy.DailyCap = sdk.NewInt64Coin("token", 2500)
		require.ErrorContains(t, gen(e).Validate(), "different denoms")
	})
	t.Run("per-tx above daily", func(t *testing.T) {
		e := validEntry(t, 1, 2)
		e.Policy.PerTxCap = sdk.NewInt64Coin("stake", 3000)
		require.ErrorContains(t, gen(e).Validate(), "above daily_cap")
	})
}
