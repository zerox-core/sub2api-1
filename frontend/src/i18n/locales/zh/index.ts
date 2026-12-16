import landing from './landing'
import common from './common'
import dashboard from './dashboard'
import channelMonitorV2 from './channelMonitorV2'
import batchImage from './batchImage'
import admin from './admin'
import misc from './misc'
import rewards from './rewards'
import portal from './portal'

export default {
  portal,
  assets: {
    market: '交易市场',
    pool: '管理自组',
    priority: '优先使用奖励卡',
    simulate: '模拟扣费测试',
    details: '明细',
    search: '搜索页面与操作',
    admin: '管理员',
    user: '普通用户',
    switch: '视角切换',
    pack: '快捷卡包 · 7 日重置',
    ledger: '钱包与流水',
    gateway: '网关扣费模拟器',
    cards: '奖励卡包',
    custom: '自定义布局',
    manage: '页面布局配置',
    full: '通栏',
    half: '半宽',
    reset: '恢复默认',
    enabled: '启用',
    visible: '显示',
    wallet: '双桶钱包',
    filters: '时间范围',
    models: '模型分布',
    trend: '用量趋势',
    recent: '近期调用记录',
    actions: '快捷操作',
    users: '用户用量趋势',
    floor: '地板价',
    today: '今日分成',
    bonus: '赠送余额',
    paid: '付费余额',
    empty: '没有匹配结果',
    explore: '权益与交易',
  },
  ...landing,
  ...common,
  ...dashboard,
  ...channelMonitorV2,
  ...batchImage,
  admin,
  ...misc,
  ...rewards,
}
