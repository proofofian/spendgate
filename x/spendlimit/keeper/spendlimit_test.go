package keeper_test

import (
	"context"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/address"
	errorsmod "cosmossdk.io/errors"
	sdkmath "cosmossdk.io/math"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	"github.com/cosmos/cosmos-sdk/runtime"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	moduletestutil "github.com/cosmos/cosmos-sdk/types/module/testutil"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"spendgate/x/spendlimit/keeper"
	module "spendgate/x/spendlimit/module"
	"spendgate/x/spendlimit/types"
)

// fakeBank is an in-memory bank keeper: balances and blocked flags by address bytes.
type fakeBank struct {
	balances map[string]sdk.Coins
	blocked  map[string]bool
}

func (b *fakeBank) BlockedAddr(addr sdk.AccAddress) bool { return b.blocked[string(addr)] }

func (b *fakeBank) SpendableCoins(_ context.Context, addr sdk.AccAddress) sdk.Coins {
	return b.balances[string(addr)]
}

func (b *fakeBank) SendCoins(_ context.Context, from, to sdk.AccAddress, amt sdk.Coins) error {
	bal := b.balances[string(from)]
	if !bal.IsAllGTE(amt) {
		return errorsmod.Wrapf(sdkerrors.ErrInsufficientFunds, "%s is smaller than %s", bal, amt)
	}
	b.balances[string(from)] = bal.Sub(amt...)
	b.balances[string(to)] = b.balances[string(to)].Add(amt...)
	return nil
}

type slFixture struct {
	ctx    sdk.Context
	k      keeper.Keeper
	msg    types.MsgServer
	query  types.QueryServer
	bank   *fakeBank
	codec  address.Codec
	owner  string
	agent  string
	shop   string
	bob    string
	owner2 string
}

// base is 2026-12-12 12:00:00 UTC.
var base = time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

func newSL(t *testing.T) *slFixture {
	t.Helper()
	encCfg := moduletestutil.MakeTestEncodingConfig(module.AppModule{})
	codec := addresscodec.NewBech32Codec("spend")
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	ctx := testutil.DefaultContextWithDB(t, storeKey, storetypes.NewTransientStoreKey("transient_test")).Ctx
	bank := &fakeBank{balances: map[string]sdk.Coins{}, blocked: map[string]bool{}}
	k := keeper.NewKeeper(runtime.NewKVStoreService(storeKey), encCfg.Codec, codec,
		authtypes.NewModuleAddress(types.GovModuleName), bank)
	require.NoError(t, k.Params.Set(ctx, types.DefaultParams()))

	addr := func(b byte) string {
		bz := make([]byte, 20)
		for i := range bz {
			bz[i] = b
		}
		s, err := codec.BytesToString(bz)
		require.NoError(t, err)
		return s
	}
	f := &slFixture{
		ctx: ctx.WithBlockTime(base).WithEventManager(sdk.NewEventManager()),
		k:   k, msg: keeper.NewMsgServerImpl(k), query: keeper.NewQueryServerImpl(k),
		bank: bank, codec: codec,
		owner: addr(1), agent: addr(2), shop: addr(3), bob: addr(4), owner2: addr(5),
	}
	f.fund(f.owner, 100_000)
	return f
}

func (f *slFixture) fund(a string, amt int64) {
	bz, _ := f.codec.StringToBytes(a)
	f.bank.balances[string(bz)] = sdk.NewCoins(sdk.NewInt64Coin("stake", amt))
}

func (f *slFixture) balance(a string) int64 {
	bz, _ := f.codec.StringToBytes(a)
	return f.bank.balances[string(bz)].AmountOf("stake").Int64()
}

func (f *slFixture) at(t time.Time) { f.ctx = f.ctx.WithBlockTime(t) }

func stake(n int64) sdk.Coin { return sdk.NewInt64Coin("stake", n) }

func collectionsKey(owner, agent string) collections.Pair[string, string] {
	return collections.Join(owner, agent)
}

// setPolicy: per-tx 1000, daily 2500, allowlist [shop], expires in one hour.
func (f *slFixture) setPolicy(t *testing.T) {
	t.Helper()
	_, err := f.msg.SetPolicy(f.ctx, &types.MsgSetPolicy{
		Creator: f.owner, Agent: f.agent, PerTxCap: stake(1000), DailyCap: stake(2500),
		Allowlist: []string{f.shop}, ExpiresAt: uint64(f.ctx.BlockTime().Unix() + 3600),
	})
	require.NoError(t, err)
}

func (f *slFixture) spend(to string, amt sdk.Coin) error {
	_, err := f.msg.Spend(f.ctx, &types.MsgSpend{Creator: f.agent, Owner: f.owner, To: to, Amount: amt})
	return err
}

func (f *slFixture) remaining(t *testing.T) int64 {
	t.Helper()
	r, err := f.query.Remaining(f.ctx, &types.QueryRemainingRequest{Owner: f.owner, Agent: f.agent})
	require.NoError(t, err)
	return r.Amount.Amount.Int64()
}

func hasEvent(ctx sdk.Context, typ string) bool {
	for _, e := range ctx.EventManager().Events() {
		if e.Type == typ {
			return true
		}
	}
	return false
}

// ---------- SetPolicy ----------

func TestSetPolicyStoresAndEmitsEvent(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	p, err := f.query.Policy(f.ctx, &types.QueryPolicyRequest{Owner: f.owner, Agent: f.agent})
	require.NoError(t, err)
	require.Equal(t, stake(1000), p.PerTxCap)
	require.Equal(t, stake(2500), p.DailyCap)
	require.Equal(t, []string{f.shop}, p.Allowlist)
	require.Equal(t, uint64(base.Unix()+3600), p.ExpiresAt)
	require.True(t, p.SpentToday.IsZero())
	require.Equal(t, uint64(base.Unix())/86400, p.Day)
	require.True(t, hasEvent(f.ctx, types.EventTypePolicySet))
	require.Equal(t, int64(2500), f.remaining(t))
}

func TestSetPolicyValidation(t *testing.T) {
	f := newSL(t)
	now := uint64(base.Unix())
	cases := []struct {
		name string
		msg  types.MsgSetPolicy
	}{
		{"zero per-tx cap", types.MsgSetPolicy{PerTxCap: stake(0), DailyCap: stake(2500)}},
		{"negative per-tx cap", types.MsgSetPolicy{PerTxCap: sdk.Coin{Denom: "stake", Amount: sdkmath.NewInt(-1)}, DailyCap: stake(2500)}},
		{"zero daily cap", types.MsgSetPolicy{PerTxCap: stake(1000), DailyCap: stake(0)}},
		{"different denoms", types.MsgSetPolicy{PerTxCap: stake(1000), DailyCap: sdk.NewInt64Coin("token", 2500)}},
		{"per-tx above daily", types.MsgSetPolicy{PerTxCap: stake(3000), DailyCap: stake(2500)}},
		{"allowlist entry with wrong prefix", types.MsgSetPolicy{PerTxCap: stake(1000), DailyCap: stake(2500),
			Allowlist: []string{"cosmos1qypqxpq9qcrsszg2pvxq6rs0zqg3yyc5lzv7xu"}}},
		{"allowlist entry not an address", types.MsgSetPolicy{PerTxCap: stake(1000), DailyCap: stake(2500), Allowlist: []string{"shop"}}},
		{"expiry in the past", types.MsgSetPolicy{PerTxCap: stake(1000), DailyCap: stake(2500), ExpiresAt: now - 1}},
		{"expiry equal to block time", types.MsgSetPolicy{PerTxCap: stake(1000), DailyCap: stake(2500), ExpiresAt: now}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := tc.msg
			m.Creator, m.Agent = f.owner, f.agent
			if m.Allowlist == nil {
				m.Allowlist = []string{f.shop}
			}
			_, err := f.msg.SetPolicy(f.ctx, &m)
			require.ErrorIs(t, err, types.ErrInvalidPolicy)
			has, _ := f.k.Policies.Has(f.ctx, collectionsKey(f.owner, f.agent))
			require.False(t, has, "nothing stored on a rejected policy")
		})
	}

	t.Run("invalid agent address", func(t *testing.T) {
		_, err := f.msg.SetPolicy(f.ctx, &types.MsgSetPolicy{Creator: f.owner, Agent: "agent",
			PerTxCap: stake(1000), DailyCap: stake(2500), Allowlist: []string{f.shop}})
		require.ErrorIs(t, err, types.ErrInvalidAddress)
	})
	t.Run("expiry zero means never", func(t *testing.T) {
		_, err := f.msg.SetPolicy(f.ctx, &types.MsgSetPolicy{Creator: f.owner, Agent: f.agent,
			PerTxCap: stake(1000), DailyCap: stake(2500), Allowlist: []string{f.shop}, ExpiresAt: 0})
		require.NoError(t, err)
		f.at(base.Add(10 * 365 * 24 * time.Hour))
		require.NoError(t, f.spend(f.shop, stake(100)))
	})
	t.Run("per-tx equal to daily is allowed", func(t *testing.T) {
		_, err := f.msg.SetPolicy(f.ctx, &types.MsgSetPolicy{Creator: f.owner, Agent: f.agent,
			PerTxCap: stake(2500), DailyCap: stake(2500), Allowlist: []string{f.shop}})
		require.NoError(t, err)
	})
}

func TestSetPolicyOverwritesAndResetsSpent(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	require.NoError(t, f.spend(f.shop, stake(1000)))
	require.Equal(t, int64(1500), f.remaining(t))

	_, err := f.msg.SetPolicy(f.ctx, &types.MsgSetPolicy{Creator: f.owner, Agent: f.agent,
		PerTxCap: stake(500), DailyCap: stake(800), Allowlist: []string{f.bob}})
	require.NoError(t, err)
	p, err := f.k.GetPolicy(f.ctx, f.owner, f.agent)
	require.NoError(t, err)
	require.Equal(t, stake(500), p.PerTxCap)
	require.Equal(t, []string{f.bob}, p.Allowlist)
	require.True(t, p.SpentToday.IsZero(), "spent_today reset on overwrite")
	require.Equal(t, int64(800), f.remaining(t))
	require.ErrorIs(t, f.spend(f.shop, stake(100)), types.ErrNotAllowlisted, "old allowlist gone")
}

// ---------- RevokePolicy ----------

func TestRevokePolicy(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	_, err := f.msg.RevokePolicy(f.ctx, &types.MsgRevokePolicy{Creator: f.owner, Agent: f.agent})
	require.NoError(t, err)
	require.True(t, hasEvent(f.ctx, types.EventTypePolicyRevoked))

	require.ErrorIs(t, f.spend(f.shop, stake(100)), types.ErrNoPolicy, "revoked policy cannot be used")
	_, err = f.query.Remaining(f.ctx, &types.QueryRemainingRequest{Owner: f.owner, Agent: f.agent})
	require.Error(t, err)
	_, err = f.msg.RevokePolicy(f.ctx, &types.MsgRevokePolicy{Creator: f.owner, Agent: f.agent})
	require.ErrorIs(t, err, types.ErrNoPolicy, "revoking twice fails")
	require.Equal(t, int64(100_000), f.balance(f.owner))
}

func TestRevokeOnlyByOwner(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	// The agent signing a revoke looks up (agent, agent), which does not exist.
	_, err := f.msg.RevokePolicy(f.ctx, &types.MsgRevokePolicy{Creator: f.agent, Agent: f.agent})
	require.ErrorIs(t, err, types.ErrNoPolicy)
	require.NoError(t, f.spend(f.shop, stake(100)), "owner's policy still in place")
}

// ---------- Spend ----------

func TestSpendMovesFundsAndEmitsEvent(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	require.NoError(t, f.spend(f.shop, stake(1000)))
	require.Equal(t, int64(99_000), f.balance(f.owner))
	require.Equal(t, int64(1000), f.balance(f.shop))
	require.Equal(t, int64(1500), f.remaining(t))
	require.True(t, hasEvent(f.ctx, types.EventTypeSpendAllowed))
}

func TestSpendNoPolicyForOwner(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	f.fund(f.owner2, 100_000)
	_, err := f.msg.Spend(f.ctx, &types.MsgSpend{Creator: f.agent, Owner: f.owner2, To: f.shop, Amount: stake(100)})
	require.ErrorIs(t, err, types.ErrNoPolicy)
	require.Equal(t, int64(100_000), f.balance(f.owner2))
}

func TestSpendByOtherSignerUsesTheirOwnKey(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	// bob is not the agent, so (owner, bob) has no policy.
	_, err := f.msg.Spend(f.ctx, &types.MsgSpend{Creator: f.bob, Owner: f.owner, To: f.shop, Amount: stake(100)})
	require.ErrorIs(t, err, types.ErrNoPolicy)
}

func TestSpendExpiryAtExactSecond(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t) // expires at base + 3600
	f.at(base.Add(3599 * time.Second))
	require.NoError(t, f.spend(f.shop, stake(100)), "one second before expiry is fine")
	f.at(base.Add(3600 * time.Second))
	require.ErrorIs(t, f.spend(f.shop, stake(100)), types.ErrPolicyExpired, "expired at the exact second")
	require.Equal(t, int64(0), f.remaining(t), "remaining is zero once expired")
}

func TestSpendRecipientNotAllowlisted(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	require.ErrorIs(t, f.spend(f.bob, stake(500)), types.ErrNotAllowlisted)
	require.Equal(t, int64(0), f.balance(f.bob))
	require.Equal(t, int64(2500), f.remaining(t))
}

func TestSpendWrongDenom(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	require.ErrorIs(t, f.spend(f.shop, sdk.NewInt64Coin("token", 10)), types.ErrWrongDenom)
}

func TestSpendOverPerTxCap(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	require.ErrorIs(t, f.spend(f.shop, stake(1001)), types.ErrOverPerTxCap)
	require.NoError(t, f.spend(f.shop, stake(1000)), "exactly the per-tx cap is allowed")
}

func TestSpendOverDailyCap(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	require.NoError(t, f.spend(f.shop, stake(1000)))
	require.NoError(t, f.spend(f.shop, stake(1000)))
	require.ErrorIs(t, f.spend(f.shop, stake(1000)), types.ErrOverDailyCap)
	require.NoError(t, f.spend(f.shop, stake(500)), "exactly up to the daily cap is allowed")
	require.Equal(t, int64(0), f.remaining(t))
	require.ErrorIs(t, f.spend(f.shop, stake(1)), types.ErrOverDailyCap)
	require.Equal(t, int64(2500), f.balance(f.shop))
}

func TestSpendInvalidAmount(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	require.ErrorIs(t, f.spend(f.shop, stake(0)), types.ErrInvalidAmount)
}

func TestDailyCapResetsAtUTCMidnight(t *testing.T) {
	f := newSL(t)
	f.at(time.Date(2026, 12, 12, 23, 0, 0, 0, time.UTC))
	f.setPolicy(t) // expires 2026-12-13 00:00:00, too soon; reset with a longer expiry
	_, err := f.msg.SetPolicy(f.ctx, &types.MsgSetPolicy{Creator: f.owner, Agent: f.agent,
		PerTxCap: stake(1000), DailyCap: stake(2500), Allowlist: []string{f.shop},
		ExpiresAt: uint64(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC).Unix())})
	require.NoError(t, err)

	f.at(time.Date(2026, 12, 12, 23, 59, 59, 0, time.UTC))
	require.NoError(t, f.spend(f.shop, stake(1000)))
	require.NoError(t, f.spend(f.shop, stake(1000)))
	require.ErrorIs(t, f.spend(f.shop, stake(1000)), types.ErrOverDailyCap)
	require.Equal(t, int64(500), f.remaining(t))

	f.at(time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	require.Equal(t, int64(2500), f.remaining(t), "new UTC day, full allowance")
	require.NoError(t, f.spend(f.shop, stake(1000)))
	require.Equal(t, int64(1500), f.remaining(t))
	p, err := f.k.GetPolicy(f.ctx, f.owner, f.agent)
	require.NoError(t, err)
	require.Equal(t, uint64(time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC).Unix())/86400, p.Day)
	require.Equal(t, stake(1000), p.SpentToday)
}

func TestSpendOwnerBalanceTooLowRecordsNothing(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	f.fund(f.owner, 300)
	err := f.spend(f.shop, stake(1000))
	require.ErrorIs(t, err, sdkerrors.ErrInsufficientFunds)
	require.Equal(t, int64(300), f.balance(f.owner))
	require.Equal(t, int64(0), f.balance(f.shop))
	require.Equal(t, int64(2500), f.remaining(t), "spent_today unchanged after failed send")
	require.False(t, hasEvent(f.ctx, types.EventTypeSpendAllowed))
}

// ---------- Blocked recipients ----------

func (f *slFixture) block(a string) {
	bz, _ := f.codec.StringToBytes(a)
	f.bank.blocked[string(bz)] = true
}

func TestSetPolicyRejectsBlockedModuleAccount(t *testing.T) {
	f := newSL(t)
	dist, err := f.codec.BytesToString(authtypes.NewModuleAddress("distribution"))
	require.NoError(t, err)
	f.block(dist)
	_, err = f.msg.SetPolicy(f.ctx, &types.MsgSetPolicy{Creator: f.owner, Agent: f.agent,
		PerTxCap: stake(1000), DailyCap: stake(2500), Allowlist: []string{f.shop, dist}})
	require.ErrorIs(t, err, types.ErrBlockedRecipient)
	has, _ := f.k.Policies.Has(f.ctx, collectionsKey(f.owner, f.agent))
	require.False(t, has, "nothing stored when an allowlist entry is blocked")
}

func TestSpendToBlockedRecipientRecordsNothing(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	f.block(f.shop) // shop becomes blocked after the policy was set
	require.ErrorIs(t, f.spend(f.shop, stake(500)), types.ErrBlockedRecipient)
	require.Equal(t, int64(100_000), f.balance(f.owner))
	require.Equal(t, int64(0), f.balance(f.shop))
	require.Equal(t, int64(2500), f.remaining(t), "spent_today unchanged")
	require.False(t, hasEvent(f.ctx, types.EventTypeSpendAllowed))
}

// ---------- Genesis ----------

func TestGenesisPolicyRoundTrip(t *testing.T) {
	f := newSL(t)
	f.setPolicy(t)
	require.NoError(t, f.spend(f.shop, stake(700)))
	_, err := f.msg.SetPolicy(f.ctx, &types.MsgSetPolicy{Creator: f.owner2, Agent: f.agent,
		PerTxCap: stake(10), DailyCap: stake(50), Allowlist: []string{f.bob, f.shop}, ExpiresAt: 0})
	require.NoError(t, err)

	exported, err := f.k.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Len(t, exported.Policies, 2)

	g := newSL(t)
	require.NoError(t, g.k.InitGenesis(g.ctx, *exported))
	again, err := g.k.ExportGenesis(g.ctx)
	require.NoError(t, err)
	require.Equal(t, exported.Policies, again.Policies, "export, import, export gives the same policies")

	p, err := g.k.Policies.Get(g.ctx, collectionsKey(f.owner, f.agent))
	require.NoError(t, err)
	require.Equal(t, stake(700), p.SpentToday, "spent_today survives the round trip")
	require.Equal(t, []string{f.shop}, p.Allowlist)
}

func TestQueriesWithoutPolicy(t *testing.T) {
	f := newSL(t)
	_, err := f.query.Policy(f.ctx, &types.QueryPolicyRequest{Owner: f.owner, Agent: f.agent})
	require.Error(t, err)
	_, err = f.query.Remaining(f.ctx, &types.QueryRemainingRequest{Owner: f.owner, Agent: f.agent})
	require.Error(t, err)
	_, err = f.query.Remaining(f.ctx, &types.QueryRemainingRequest{Owner: "nope", Agent: f.agent})
	require.Error(t, err)
}
