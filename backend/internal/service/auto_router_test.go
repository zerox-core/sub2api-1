//go:build unit

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Stubs：只实现 auto 需要的两个收窄接口
// ---------------------------------------------------------------------------

type autoGroupStub struct {
	group *Group
	err   error
	calls int
}

func (s *autoGroupStub) GetByIDLite(context.Context, int64) (*Group, error) {
	s.calls++
	return s.group, s.err
}

type autoAccountStub struct {
	accounts []Account
	err      error
	calls    int
}

func (s *autoAccountStub) ListSchedulableByGroupID(context.Context, int64) ([]Account, error) {
	s.calls++
	return s.accounts, s.err
}

// accountWithMapping 构造一个带 model_mapping 的账号（映射键即客户端可书写的模型名）。
func accountWithMapping(pairs ...string) Account {
	mapping := make(map[string]any, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		mapping[pairs[i]] = pairs[i+1]
	}
	return Account{
		Platform:    PlatformOpenAI,
		Status:      StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"model_mapping": mapping},
	}
}

func autoGroup(id int64, models ...string) *Group {
	return &Group{
		ID:       id,
		Platform: PlatformOpenAI,
		ModelAllowlist: GroupModelAllowlist{
			Enabled: true,
			Models:  models,
		},
	}
}

func newAutoRouterForTest(t *testing.T, group *Group, accounts []Account, rdb *redis.Client) (*AutoRouter, *autoGroupStub, *autoAccountStub) {
	t.Helper()
	groupStub := &autoGroupStub{group: group}
	accountStub := &autoAccountStub{accounts: accounts}
	return NewAutoRouter(accountStub, groupStub, rdb), groupStub, accountStub
}

func newMiniRedis(t *testing.T) *redis.Client {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

// ---------------------------------------------------------------------------
// sentinel 解析
// ---------------------------------------------------------------------------

func TestParseAutoSentinel(t *testing.T) {
	cases := []struct {
		name         string
		entry        string
		wantModel    string
		wantStrategy AutoStrategy
		wantOK       bool
	}{
		{name: "轮询", entry: "auto::rr", wantModel: "auto", wantStrategy: AutoStrategyRoundRobin, wantOK: true},
		{name: "随机", entry: "auto::rand", wantModel: "auto", wantStrategy: AutoStrategyRandom, wantOK: true},
		{name: "自定义名", entry: "smart::rr", wantModel: "smart", wantStrategy: AutoStrategyRoundRobin, wantOK: true},
		{name: "大小写与空格", entry: "  AUTO::RR  ", wantModel: "AUTO", wantStrategy: AutoStrategyRoundRobin, wantOK: true},
		{name: "长策略名", entry: "auto::round_robin", wantModel: "auto", wantStrategy: AutoStrategyRoundRobin, wantOK: true},
		{name: "普通模型不命中", entry: "glm-5.3", wantOK: false},
		{name: "裸 auto 不命中", entry: "auto", wantOK: false},
		{name: "无名字不命中", entry: "::rr", wantOK: false},
		{name: "未知策略不命中", entry: "auto::fast", wantOK: false},
		{name: "空串不命中", entry: "   ", wantOK: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model, strategy, ok := ParseAutoSentinel(tc.entry)
			require.Equal(t, tc.wantOK, ok)
			if !tc.wantOK {
				return
			}
			require.Equal(t, tc.wantModel, model)
			require.Equal(t, tc.wantStrategy, strategy)
		})
	}
}

func TestParseAutoSpec_FirstSentinelWins(t *testing.T) {
	spec, ok := ParseAutoSpec([]string{"glm-5.3", "auto::rr", "auto::rand"})
	require.True(t, ok)
	require.Equal(t, "auto", spec.Model)
	require.Equal(t, AutoStrategyRoundRobin, spec.Strategy)

	_, ok = ParseAutoSpec([]string{"glm-5.3", "kimi-k3"})
	require.False(t, ok)
}

// ---------------------------------------------------------------------------
// 未开启 auto：行为必须与改动前完全一致
// ---------------------------------------------------------------------------

func TestAutoRouter_DisabledWithoutSentinel(t *testing.T) {
	router, groupStub, accountStub := newAutoRouterForTest(t, autoGroup(14, "glm-5.3", "kimi-k3"), []Account{accountWithMapping("glm-5.3", "glm-5.3")}, newMiniRedis(t))

	picked, ok := router.Resolve(context.Background(), 14, "auto")
	require.False(t, ok, "白名单没有 sentinel 时不得改写")
	require.Empty(t, picked)
	require.Equal(t, 1, groupStub.calls)
	require.Zero(t, accountStub.calls, "未开启 auto 时不应查账号")
}

func TestAutoRouter_DisabledWhenAllowlistDisabled(t *testing.T) {
	group := autoGroup(14, AutoRoundRobinSentinel, "glm-5.3")
	group.ModelAllowlist.Enabled = false
	router, _, accountStub := newAutoRouterForTest(t, group, []Account{accountWithMapping("glm-5.3", "glm-5.3")}, newMiniRedis(t))

	_, ok := router.Resolve(context.Background(), 14, "auto")
	require.False(t, ok)
	require.Zero(t, accountStub.calls)
}

func TestAutoRouter_RequestedModelMustMatchAutoName(t *testing.T) {
	router, _, _ := newAutoRouterForTest(t, autoGroup(14, AutoRoundRobinSentinel, "glm-5.3", "kimi-k3"),
		[]Account{accountWithMapping("glm-5.3", "glm-5.3", "kimi-k3", "kimi-k3")}, newMiniRedis(t))

	// 具体模型请求不受 auto 影响
	picked, ok := router.Resolve(context.Background(), 14, "glm-5.3")
	require.False(t, ok)
	require.Empty(t, picked)

	// 大小写不敏感地命中 auto
	picked, ok = router.Resolve(context.Background(), 14, "AUTO")
	require.True(t, ok)
	require.Contains(t, []string{"glm-5.3", "kimi-k3"}, picked)
}

// ---------------------------------------------------------------------------
// 候选池
// ---------------------------------------------------------------------------

func TestAutoRouter_PoolIsAllowlistIntersectAccountMappings(t *testing.T) {
	accounts := []Account{
		accountWithMapping("glm-5.3", "glm-5.3", "kimi-k3", "kimi-k3", "not-in-allowlist", "not-in-allowlist"),
		accountWithMapping("sensenova-6.8-flash-lite", "sensenova-6.8-flash-lite"),
	}
	router, _, _ := newAutoRouterForTest(t, autoGroup(14, AutoRoundRobinSentinel, "glm-5.3", "kimi-k3", "sensenova-6.8-flash-lite"),
		accounts, newMiniRedis(t))

	got := make([]string, 0, 3)
	for i := 0; i < 3; i++ {
		picked, ok := router.Resolve(context.Background(), 14, "auto")
		require.True(t, ok)
		got = append(got, picked)
	}
	// 候选池按名排序后严格轮询：glm-5.3 → kimi-k3 → sensenova-6.8-flash-lite
	require.Equal(t, []string{"glm-5.3", "kimi-k3", "sensenova-6.8-flash-lite"}, got)
}

func TestAutoRouter_ExcludesSentinelAndAutoName(t *testing.T) {
	// 白名单里同时写了 sentinel 与裸 auto，二者都不能成为选中目标
	router, _, _ := newAutoRouterForTest(t, autoGroup(14, AutoRoundRobinSentinel, "auto", "glm-5.3"),
		[]Account{accountWithMapping("auto", "auto", "auto::rr", "auto::rr", "glm-5.3", "glm-5.3")}, newMiniRedis(t))

	for i := 0; i < 3; i++ {
		picked, ok := router.Resolve(context.Background(), 14, "auto")
		require.True(t, ok)
		require.Equal(t, "glm-5.3", picked)
	}
}

func TestAutoRouter_EmptyPoolFallsBack(t *testing.T) {
	// 账号能服务的模型都不在白名单里 → 候选池为空 → 不改写
	router, _, _ := newAutoRouterForTest(t, autoGroup(14, AutoRoundRobinSentinel, "glm-5.3"),
		[]Account{accountWithMapping("kimi-k3", "kimi-k3")}, newMiniRedis(t))

	_, ok := router.Resolve(context.Background(), 14, "auto")
	require.False(t, ok)
}

func TestAutoRouter_NoSchedulableAccountsFallsBack(t *testing.T) {
	router, _, _ := newAutoRouterForTest(t, autoGroup(14, AutoRoundRobinSentinel, "glm-5.3"), nil, newMiniRedis(t))
	_, ok := router.Resolve(context.Background(), 14, "auto")
	require.False(t, ok)
}

func TestAutoRouter_UnrestrictedAccountUsesAllowlistAsPool(t *testing.T) {
	// 无映射账号（= 白名单内模型都可用）→ 候选池取白名单条目（去掉 sentinel）
	unrestricted := Account{Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true}
	router, _, _ := newAutoRouterForTest(t, autoGroup(14, AutoRoundRobinSentinel, "glm-5.3", "kimi-k3"),
		[]Account{unrestricted}, newMiniRedis(t))

	got := make([]string, 0, 2)
	for i := 0; i < 2; i++ {
		picked, ok := router.Resolve(context.Background(), 14, "auto")
		require.True(t, ok)
		got = append(got, picked)
	}
	require.Equal(t, []string{"glm-5.3", "kimi-k3"}, got)
}

func TestAutoRouter_WildcardAllowlistEntryKeepsModel(t *testing.T) {
	router, _, _ := newAutoRouterForTest(t, autoGroup(14, AutoRoundRobinSentinel, "glm-*"),
		[]Account{accountWithMapping("glm-5.3", "glm-5.3", "kimi-k3", "kimi-k3")}, newMiniRedis(t))

	picked, ok := router.Resolve(context.Background(), 14, "auto")
	require.True(t, ok)
	require.Equal(t, "glm-5.3", picked, "通配白名单条目应保留其覆盖的模型")
}

// ---------------------------------------------------------------------------
// 策略
// ---------------------------------------------------------------------------

func TestAutoRouter_SingleCandidateAlwaysPicked(t *testing.T) {
	router, _, _ := newAutoRouterForTest(t, autoGroup(14, AutoRoundRobinSentinel, "glm-5.3"),
		[]Account{accountWithMapping("glm-5.3", "glm-5.3")}, newMiniRedis(t))

	for i := 0; i < 3; i++ {
		picked, ok := router.Resolve(context.Background(), 14, "auto")
		require.True(t, ok)
		require.Equal(t, "glm-5.3", picked)
	}
}

func TestAutoRouter_RoundRobinIsStrictAndSharedAcrossInstances(t *testing.T) {
	rdb := newMiniRedis(t)
	group := autoGroup(14, AutoRoundRobinSentinel, "a-model", "b-model")
	accounts := []Account{accountWithMapping("a-model", "a-model", "b-model", "b-model")}

	// 两个实例（模拟多实例部署）共享同一个 Redis 计数
	instA, _, _ := newAutoRouterForTest(t, group, accounts, rdb)
	instB, _, _ := newAutoRouterForTest(t, group, accounts, rdb)

	got := make([]string, 0, 4)
	for i := 0; i < 4; i++ {
		router := instA
		if i%2 == 1 {
			router = instB
		}
		picked, ok := router.Resolve(context.Background(), 14, "auto")
		require.True(t, ok)
		got = append(got, picked)
	}
	require.Equal(t, []string{"a-model", "b-model", "a-model", "b-model"}, got)
}

func TestAutoRouter_RandomStrategyStaysInPool(t *testing.T) {
	router, _, _ := newAutoRouterForTest(t, autoGroup(14, AutoRandomSentinel, "a-model", "b-model"),
		[]Account{accountWithMapping("a-model", "a-model", "b-model", "b-model")}, newMiniRedis(t))

	seen := map[string]int{}
	for i := 0; i < 40; i++ {
		picked, ok := router.Resolve(context.Background(), 14, "auto")
		require.True(t, ok)
		require.Contains(t, []string{"a-model", "b-model"}, picked)
		seen[picked]++
	}
	require.Len(t, seen, 2, "随机策略应能覆盖候选池全部模型")
}

func TestAutoRouter_RoundRobinFallsBackToRandomWithoutRedis(t *testing.T) {
	router, _, _ := newAutoRouterForTest(t, autoGroup(14, AutoRoundRobinSentinel, "a-model", "b-model"),
		[]Account{accountWithMapping("a-model", "a-model", "b-model", "b-model")}, nil)

	for i := 0; i < 6; i++ {
		picked, ok := router.Resolve(context.Background(), 14, "auto")
		require.True(t, ok)
		require.Contains(t, []string{"a-model", "b-model"}, picked)
	}
}

// ---------------------------------------------------------------------------
// 缓存与异常回退
// ---------------------------------------------------------------------------

func TestAutoRouter_CachesPerGroup(t *testing.T) {
	router, groupStub, accountStub := newAutoRouterForTest(t, autoGroup(14, AutoRoundRobinSentinel, "glm-5.3"),
		[]Account{accountWithMapping("glm-5.3", "glm-5.3")}, newMiniRedis(t))

	for i := 0; i < 5; i++ {
		_, ok := router.Resolve(context.Background(), 14, "auto")
		require.True(t, ok)
	}
	require.Equal(t, 1, groupStub.calls, "TTL 内应复用分组缓存")
	require.Equal(t, 1, accountStub.calls, "TTL 内应复用候选池缓存")
}

func TestAutoRouter_ErrorFallsBackToPassthrough(t *testing.T) {
	groupStub := &autoGroupStub{err: errors.New("db down")}
	accountStub := &autoAccountStub{}
	router := NewAutoRouter(accountStub, groupStub, newMiniRedis(t))

	_, ok := router.Resolve(context.Background(), 14, "auto")
	require.False(t, ok, "查库失败必须回退透传，不能改写请求")

	groupStub.err = nil
	groupStub.group = autoGroup(14, AutoRoundRobinSentinel, "glm-5.3")
	accountStub.err = errors.New("db down")
	picked, ok := router.Resolve(context.Background(), 14, "auto")
	require.False(t, ok)
	require.Empty(t, picked)
}

func TestAutoRouter_IgnoresInvalidGroupIDAndNilDeps(t *testing.T) {
	router, groupStub, _ := newAutoRouterForTest(t, autoGroup(14, AutoRoundRobinSentinel, "glm-5.3"),
		[]Account{accountWithMapping("glm-5.3", "glm-5.3")}, newMiniRedis(t))

	_, ok := router.Resolve(context.Background(), 0, "auto")
	require.False(t, ok)
	require.Zero(t, groupStub.calls)

	nilRouter := NewAutoRouter(nil, nil, nil)
	_, ok = nilRouter.Resolve(context.Background(), 14, "auto")
	require.False(t, ok)

	var typedNil *AutoRouter
	_, ok = typedNil.Resolve(context.Background(), 14, "auto")
	require.False(t, ok, "nil AutoRouter 必须安全")
}

// ---------------------------------------------------------------------------
// 与 ChannelService / 白名单准入的集成
// ---------------------------------------------------------------------------

func TestChannelService_AutoRouteRewritesModelForBilling(t *testing.T) {
	gid := int64(14)
	router, _, _ := newAutoRouterForTest(t, autoGroup(gid, AutoRoundRobinSentinel, "glm-5.3", "kimi-k3"),
		[]Account{accountWithMapping("glm-5.3", "glm-5.3", "kimi-k3", "kimi-k3")}, newMiniRedis(t))

	svc := NewChannelService(&mockChannelRepository{}, nil, nil, nil, nil)
	svc.SetAutoRouter(router)

	result, restricted := svc.ResolveChannelMappingAndRestrict(context.Background(), &gid, "auto")
	require.False(t, restricted)
	require.True(t, result.Mapped, "auto 命中后必须标记为已映射（否则计费会按 auto 计）")
	require.Contains(t, []string{"glm-5.3", "kimi-k3"}, result.MappedModel)
	require.Equal(t, BillingModelSourceChannelMapped, result.BillingModelSource)

	fields := result.ToUsageFields("auto", result.MappedModel)
	require.Equal(t, "auto", fields.OriginalModel)
	require.Equal(t, result.MappedModel, fields.ChannelMappedModel)
	require.Equal(t, "auto→"+result.MappedModel, fields.ModelMappingChain)
}

func TestChannelService_WithoutAutoRouterBehaviorUnchanged(t *testing.T) {
	gid := int64(14)
	svc := NewChannelService(&mockChannelRepository{}, nil, nil, nil, nil)

	result, restricted := svc.ResolveChannelMappingAndRestrict(context.Background(), &gid, "auto")
	require.False(t, restricted)
	require.False(t, result.Mapped)
	require.Equal(t, "auto", result.MappedModel)

	result, _ = svc.ResolveChannelMappingAndRestrict(context.Background(), nil, "auto")
	require.Equal(t, "auto", result.MappedModel)
}

func TestGroupModelAllowlist_AllowsSentinelBaseName(t *testing.T) {
	allowlist := GroupModelAllowlist{Enabled: true, Models: []string{AutoRoundRobinSentinel, "glm-5.3"}}

	require.True(t, allowlist.Allows("auto"), "开启 auto 后必须放行 auto 本身")
	require.True(t, allowlist.Allows("AUTO"))
	require.True(t, allowlist.Allows("glm-5.3"))
	require.False(t, allowlist.Allows("gpt-4o-mini"), "其余模型仍应被白名单拦住")
	require.False(t, allowlist.Allows("auto::rand"))

	// 自定义书写名同样放行
	custom := GroupModelAllowlist{Enabled: true, Models: []string{"smart::rand", "glm-5.3"}}
	require.True(t, custom.Allows("smart"))
	require.False(t, custom.Allows("auto"))
}

// ---------------------------------------------------------------------------
// 账号级 auto 排除表（credentials.auto_exclude_models）
// ---------------------------------------------------------------------------

// accountWithMappingAndExcludes 构造一个同时声明映射与 auto 排除表的账号。
func accountWithMappingAndExcludes(excludes []string, pairs ...string) Account {
	account := accountWithMapping(pairs...)
	account.Credentials["auto_exclude_models"] = excludes
	return account
}

func TestAccountGetAutoExcludeModels(t *testing.T) {
	cases := []struct {
		name  string
		creds map[string]any
		want  int
	}{
		{name: "nil credentials", creds: nil, want: 0},
		{name: "missing key", creds: map[string]any{}, want: 0},
		{name: "empty slice", creds: map[string]any{"auto_exclude_models": []string{}}, want: 0},
		{name: "string slice", creds: map[string]any{"auto_exclude_models": []string{"kimi-k3"}}, want: 1},
		{name: "any slice from jsonb", creds: map[string]any{"auto_exclude_models": []any{"Kimi-K3", " hy4 "}}, want: 2},
		{name: "wrong type ignored", creds: map[string]any{"auto_exclude_models": "kimi-k3"}, want: 0},
		{name: "blank entries dropped", creds: map[string]any{"auto_exclude_models": []any{"  ", ""}}, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			account := Account{Credentials: tc.creds}
			require.Len(t, account.GetAutoExcludeModels(), tc.want)
		})
	}

	// 大小写与空格都不敏感，命中判定与集合内容一致。
	account := Account{Credentials: map[string]any{
		"auto_exclude_models": []any{"Kimi-K3.1-Pro", " hy3 "},
	}}
	require.True(t, account.IsAutoPoolExcluded("kimi-k3.1-pro"))
	require.True(t, account.IsAutoPoolExcluded("  KIMI-K3.1-PRO "))
	require.True(t, account.IsAutoPoolExcluded("hy3"))
	require.False(t, account.IsAutoPoolExcluded("kimi-k3"), "前缀相同的其它模型不得误伤")
	require.False(t, account.IsAutoPoolExcluded("hy4"))

	// nil 账号与空配置必须安全且不排除任何模型。
	var nilAccount *Account
	require.False(t, nilAccount.IsAutoPoolExcluded("kimi-k3"))
	require.False(t, (&Account{}).IsAutoPoolExcluded("kimi-k3"))
}

func TestBuildPool_ExcludesAccountOptOutModels(t *testing.T) {
	group := autoGroup(14, AutoRoundRobinSentinel, "hy4-flash", "kimi-k3", "glm-5.3")
	account := accountWithMappingAndExcludes(
		[]string{"kimi-k3"},
		"hy4-flash", "hy4-flash",
		"kimi-k3", "kimi-k3",
		"glm-5.3", "glm-5.3",
	)

	pool, scoped := buildPool(group, []Account{account}, AutoSpec{Model: "auto", Strategy: AutoStrategyRoundRobin}, map[string]string{"auto": "auto"})
	require.False(t, scoped)
	require.Equal(t, []string{"glm-5.3", "hy4-flash"}, pool, "被排除的模型不得进入 auto 池")

	// 但账号仍然声明该模型 —— 点名调用依旧可路由到它。
	require.True(t, account.IsModelSupported("kimi-k3"), "排除只作用于 auto 池，不影响点名调用")
}

func TestBuildPool_OtherAccountCanStillSupplyExcludedModel(t *testing.T) {
	// A 账号把 kimi-k3 排除出 auto，B 账号没排除：模型仍须留在池里，
	// 否则 auto 会因为一个账号的偏好丢掉全组共有的能力。
	group := autoGroup(14, AutoRoundRobinSentinel, "kimi-k3", "glm-5.3")
	accountA := accountWithMappingAndExcludes([]string{"kimi-k3"}, "kimi-k3", "kimi-k3", "glm-5.3", "glm-5.3")
	accountB := accountWithMapping("kimi-k3", "kimi-k3")

	pool, _ := buildPool(group, []Account{accountA, accountB}, AutoSpec{Model: "auto", Strategy: AutoStrategyRoundRobin}, map[string]string{"auto": "auto"})
	require.Equal(t, []string{"glm-5.3", "kimi-k3"}, pool)
}

func TestBuildPool_ScopedSubPoolHonoursExcludes(t *testing.T) {
	// 圈定池（账号声明了基名 gm）同样要尊重排除表。
	group := autoGroup(14, "gm::rr", "gm", "hy4-flash", "kimi-k3")
	account := accountWithMappingAndExcludes(
		[]string{"kimi-k3"},
		"gm", "hy4-flash",
		"hy4-flash", "hy4-flash",
		"kimi-k3", "kimi-k3",
	)

	pool, scoped := buildPool(group, []Account{account}, AutoSpec{Model: "gm", Strategy: AutoStrategyRoundRobin}, map[string]string{"gm": "gm"})
	require.True(t, scoped)
	require.Equal(t, []string{"hy4-flash"}, pool, "圈定池同样要剔除被排除的模型")
}

func TestAutoRouter_ResolveNeverPicksExcludedModel(t *testing.T) {
	gid := int64(14)
	group := autoGroup(gid, AutoRoundRobinSentinel, "hy4-flash", "kimi-k3")
	account := accountWithMappingAndExcludes(
		[]string{"kimi-k3"},
		"hy4-flash", "hy4-flash",
		"kimi-k3", "kimi-k3",
	)
	router, _, _ := newAutoRouterForTest(t, group, []Account{account}, newMiniRedis(t))

	// 池里只剩一个模型，连续解析必须稳定返回它。
	for i := 0; i < 8; i++ {
		model, ok := router.Resolve(context.Background(), gid, "auto")
		require.True(t, ok)
		require.Equal(t, "hy4-flash", model)
	}
}

func TestAutoRouter_ExcludesTriggerPoolCacheRefresh(t *testing.T) {
	// 排除表变更后（账号对象重建），缓存 30s 内不会自动生效；这里验证的是
	// 新账号快照下池子立即正确 —— 即 buildPool 完全由账号状态推导，无隐藏全局态。
	gid := int64(14)
	group := autoGroup(gid, AutoRoundRobinSentinel, "hy4-flash", "kimi-k3")

	withExclude := accountWithMappingAndExcludes([]string{"kimi-k3"}, "hy4-flash", "hy4-flash", "kimi-k3", "kimi-k3")
	without := accountWithMapping("hy4-flash", "hy4-flash", "kimi-k3", "kimi-k3")

	poolA, _ := buildPool(group, []Account{withExclude}, AutoSpec{Model: "auto"}, map[string]string{"auto": "auto"})
	poolB, _ := buildPool(group, []Account{without}, AutoSpec{Model: "auto"}, map[string]string{"auto": "auto"})
	require.Equal(t, []string{"hy4-flash"}, poolA)
	require.Equal(t, []string{"hy4-flash", "kimi-k3"}, poolB)
}
