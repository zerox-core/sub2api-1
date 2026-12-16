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
    market: 'Marketplace',
    pool: 'Manage Self-Pool',
    priority: 'Use rewards first',
    simulate: 'Simulate charge',
    details: 'Details',
    search: 'Search pages and actions',
    admin: 'Admin',
    user: 'User',
    switch: 'Switch role',
    pack: 'Cards · 7-day reset',
    ledger: 'Wallet and ledger',
    gateway: 'Gateway simulator',
    cards: 'Reward cards',
    custom: 'Customize layout',
    manage: 'Page layouts',
    full: 'Full width',
    half: 'Half width',
    reset: 'Restore defaults',
    enabled: 'Enabled',
    visible: 'Show',
    wallet: 'Wallet',
    filters: 'Date range',
    models: 'Models',
    trend: 'Usage trend',
    recent: 'Recent requests',
    actions: 'Quick actions',
    users: 'User trends',
    floor: 'Floor',
    today: 'Today’s share',
    bonus: 'Bonus',
    paid: 'Paid',
    empty: 'No results',
    explore: 'Rewards and trading',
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
