import { computed, ref } from 'vue'

export const people = [
  { id: 1002, name: '夏禾', email: 'xiahe@example.test', online: true },
  { id: 1003, name: '周屿', email: 'zhouyu@example.test', online: true },
  { id: 1004, name: 'Mika', email: 'mika@example.test', online: false },
  { id: 1005, name: '陈沐', email: 'chenmu@example.test', online: true },
  { id: 1006, name: '安然', email: 'anran@example.test', online: false },
  { id: 1007, name: 'Kiddo', email: 'kiddo@example.test', online: true },
  { id: 1008, name: '北辰', email: 'beichen@example.test', online: false },
  { id: 1009, name: '莱恩', email: 'ryan@example.test', online: true },
]
export function findPerson(query: string) {
  const key = query.trim().toLowerCase()
  return people.find((p) => p.email === key || String(p.id) === key)
}
export function person(id: number) {
  return people.find((p) => p.id === id)
}
export function masked(email: string) {
  return email.slice(0, 2) + '***' + email.slice(email.indexOf('@'))
}
export const topics = ['all', 'discussion', 'trading', 'pool', 'tips'] as const

export interface Attachment {
  sku: number
  listing?: number
  card?: number
}

export interface PostImage {
  url: string
  caption?: string
}

interface Message {
  peer: number
  incoming: boolean
  text?: string
  link?: Attachment
  transferId?: number
}

export interface Post {
  id: number
  topic: (typeof topics)[number]
  author: number
  title?: string
  body: string
  images: PostImage[]
  time: number
  link?: Attachment
  likes: number
  liked: boolean
  bookmarked: boolean
  views: number
  comments: { author: number; body: string }[]
}

function svgCard(svg: string) {
  return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg.trim())
}

export const sampleImages: PostImage[] = [
  {
    caption: 'GPT-6.3 缓存命中实测消耗曲线',
    url: svgCard(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 440">
        <defs>
          <linearGradient id="bg1" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stop-color="#0b0d14"/>
            <stop offset="100%" stop-color="#17140f"/>
          </linearGradient>
          <linearGradient id="gold1" x1="0" y1="0" x2="1" y2="0">
            <stop offset="0%" stop-color="#f5c76b"/>
            <stop offset="100%" stop-color="#fde6a8"/>
          </linearGradient>
          <linearGradient id="area1" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="#f5c76b" stop-opacity="0.32"/>
            <stop offset="100%" stop-color="#f5c76b" stop-opacity="0"/>
          </linearGradient>
        </defs>
        <rect width="800" height="440" fill="url(#bg1)"/>
        <g stroke="rgba(255,255,255,0.06)" stroke-width="1">
          <line x1="60" y1="110" x2="740" y2="110"/>
          <line x1="60" y1="190" x2="740" y2="190"/>
          <line x1="60" y1="270" x2="740" y2="270"/>
          <line x1="60" y1="350" x2="740" y2="350"/>
        </g>
        <text x="60" y="58" fill="#f5c76b" font-family="system-ui,sans-serif" font-size="14" font-weight="600" letter-spacing="2">ETOKEN CACHE EFFICIENCY</text>
        <text x="60" y="92" fill="#ffffff" font-family="system-ui,sans-serif" font-size="28" font-weight="700">长上下文高缓存命中 · 耐用度翻倍</text>
        <path d="M60 320 C160 290, 240 245, 340 220 C440 195, 560 150, 740 120 L740 350 L60 350 Z" fill="url(#area1)"/>
        <path d="M60 320 C160 290, 240 245, 340 220 C440 195, 560 150, 740 120" fill="none" stroke="url(#gold1)" stroke-width="3.5"/>
        <path d="M60 340 C180 328, 300 315, 440 302 C560 290, 650 282, 740 274" fill="none" stroke="#38bdf8" stroke-width="2.5" stroke-dasharray="6 6"/>
        <circle cx="740" cy="120" r="6" fill="#f5c76b"/>
        <circle cx="740" cy="274" r="5" fill="#38bdf8"/>
        <text x="610" y="108" fill="#fde6a8" font-family="monospace" font-size="13">常规 Token 消耗</text>
        <text x="610" y="262" fill="#7dd3fc" font-family="monospace" font-size="13">实际 eToken 扣减</text>
        <text x="60" y="396" fill="#949ba8" font-family="monospace" font-size="13">GPT-6.3 · 平均缓存命中率 84% · 缓存越高越耐用</text>
      </svg>
    `),
  },
  {
    caption: '东京自组节点 24h 延迟监控',
    url: svgCard(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 440">
        <defs>
          <linearGradient id="bg2" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stop-color="#090c12"/>
            <stop offset="100%" stop-color="#111622"/>
          </linearGradient>
        </defs>
        <rect width="800" height="440" fill="url(#bg2)"/>
        <g stroke="rgba(255,255,255,0.05)" stroke-width="1">
          <line x1="60" y1="140" x2="740" y2="140"/>
          <line x1="60" y1="220" x2="740" y2="220"/>
          <line x1="60" y1="300" x2="740" y2="300"/>
        </g>
        <text x="60" y="56" fill="#34d399" font-family="monospace" font-size="14" font-weight="600">TOKYO-NODE-01 · ONLINE 99.94%</text>
        <text x="60" y="94" fill="#ffffff" font-family="system-ui,sans-serif" font-size="28" font-weight="700">平均首字延迟 126 ms</text>
        <polyline points="60,260 120,252 180,266 240,248 300,240 360,258 420,235 480,224 540,210 600,230 660,245 740,238" fill="none" stroke="#34d399" stroke-width="3"/>
        <rect x="60" y="340" width="180" height="58" rx="12" fill="rgba(255,255,255,0.04)" stroke="rgba(255,255,255,0.08)"/>
        <text x="80" y="365" fill="#949ba8" font-family="system-ui,sans-serif" font-size="12">P50 延迟</text>
        <text x="80" y="388" fill="#ffffff" font-family="monospace" font-size="18" font-weight="700">112 ms</text>
        <rect x="260" y="340" width="180" height="58" rx="12" fill="rgba(255,255,255,0.04)" stroke="rgba(255,255,255,0.08)"/>
        <text x="280" y="365" fill="#949ba8" font-family="system-ui,sans-serif" font-size="12">晚高峰 P95</text>
        <text x="280" y="388" fill="#f5c76b" font-family="monospace" font-size="18" font-weight="700">168 ms</text>
        <rect x="460" y="340" width="280" height="58" rx="12" fill="rgba(245,199,107,0.08)" stroke="rgba(245,199,107,0.28)"/>
        <text x="480" y="365" fill="#f5c76b" font-family="system-ui,sans-serif" font-size="12">本周自组分成 (T+7)</text>
        <text x="480" y="388" fill="#ffffff" font-family="monospace" font-size="18" font-weight="700">$19.20 · 20% 比例</text>
      </svg>
    `),
  },
  {
    caption: '曜石金奖励卡 · RC-2612-000001',
    url: svgCard(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 440">
        <defs>
          <radialGradient id="g3" cx="85%" cy="30%" r="65%">
            <stop offset="0%" stop-color="#855824" stop-opacity="0.72"/>
            <stop offset="100%" stop-color="#0b0c12"/>
          </radialGradient>
          <linearGradient id="bar3" x1="0" y1="0" x2="1" y2="0">
            <stop offset="0%" stop-color="#f5c76b"/>
            <stop offset="100%" stop-color="#fff4cc"/>
          </linearGradient>
        </defs>
        <rect width="800" height="440" fill="url(#g3)"/>
        <rect x="28" y="28" width="744" height="384" rx="28" fill="none" stroke="#f5c76b" stroke-opacity="0.45" stroke-width="2"/>
        <circle cx="620" cy="180" r="120" fill="none" stroke="#f5c76b" stroke-opacity="0.22" stroke-width="1.5" stroke-dasharray="4 6"/>
        <circle cx="620" cy="180" r="82" fill="none" stroke="#f5c76b" stroke-opacity="0.32" stroke-width="1"/>
        <text x="68" y="96" fill="#ffffff" font-family="system-ui,sans-serif" font-size="28" font-weight="700">Claude Sonnet 百万奖励卡</text>
        <rect x="68" y="118" width="112" height="30" rx="8" fill="rgba(0,0,0,0.45)" stroke="rgba(255,255,255,0.18)"/>
        <text x="86" y="138" fill="#f5f5f7" font-family="monospace" font-size="14">Anthropic</text>
        <text x="68" y="220" fill="#d4d4d8" font-family="system-ui,sans-serif" font-size="16">剩余等效额度 · eToken</text>
        <text x="68" y="284" fill="#ffffff" font-family="system-ui,sans-serif" font-size="52" font-weight="700">1,000,000</text>
        <rect x="68" y="308" width="460" height="10" rx="5" fill="rgba(255,255,255,0.16)"/>
        <rect x="68" y="308" width="460" height="10" rx="5" fill="url(#bar3)"/>
        <text x="68" y="372" fill="#e4e4e7" font-family="system-ui,sans-serif" font-size="15">长期有效 · 封存可交易</text>
        <text x="580" y="372" fill="#f5c76b" font-family="monospace" font-size="16" letter-spacing="2">RC-2612-000001</text>
      </svg>
    `),
  },
  {
    caption: '多卡全局顺位扣费链路图解',
    url: svgCard(`
      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 440">
        <rect width="800" height="440" fill="#0b0d13"/>
        <text x="56" y="64" fill="#f5c76b" font-family="system-ui,sans-serif" font-size="14" font-weight="600" letter-spacing="2">PRIORITY ROUTING GUIDE</text>
        <text x="56" y="102" fill="#ffffff" font-family="system-ui,sans-serif" font-size="26" font-weight="700">推荐卡包排序：专用卡置顶 → Flex 兜底</text>
        <rect x="56" y="156" width="190" height="150" rx="18" fill="rgba(245,199,107,0.12)" stroke="#f5c76b"/>
        <text x="78" y="196" fill="#f5c76b" font-family="monospace" font-size="14">#1 首扣</text>
        <text x="78" y="232" fill="#ffffff" font-family="system-ui,sans-serif" font-size="20" font-weight="700">单模型专用卡</text>
        <text x="78" y="268" fill="#a1a1aa" font-family="system-ui,sans-serif" font-size="13">GPT-6.3 / Claude</text>
        <text x="266" y="238" fill="#f5c76b" font-size="26">→</text>
        <rect x="306" y="156" width="190" height="150" rx="18" fill="rgba(255,255,255,0.04)" stroke="rgba(255,255,255,0.16)"/>
        <text x="328" y="196" fill="#94a3b8" font-family="monospace" font-size="14">#2 续扣</text>
        <text x="328" y="232" fill="#ffffff" font-family="system-ui,sans-serif" font-size="20" font-weight="700">Flex 通用卡</text>
        <text x="328" y="268" fill="#a1a1aa" font-family="system-ui,sans-serif" font-size="13">多模型共享兜底</text>
        <text x="516" y="238" fill="#94a3b8" font-size="26">→</text>
        <rect x="556" y="156" width="190" height="150" rx="18" fill="rgba(255,255,255,0.04)" stroke="rgba(255,255,255,0.12)"/>
        <text x="578" y="196" fill="#94a3b8" font-family="monospace" font-size="14">#3 余额</text>
        <text x="578" y="232" fill="#ffffff" font-family="system-ui,sans-serif" font-size="20" font-weight="700">赠送 → 付费</text>
        <text x="578" y="268" fill="#a1a1aa" font-family="system-ui,sans-serif" font-size="13">自动顺延无中断</text>
        <text x="56" y="370" fill="#949ba8" font-family="system-ui,sans-serif" font-size="14">在「奖励卡包」里拖拽调整顺位，可实时在上方透视链路预览命中顺序。</text>
      </svg>
    `),
  },
]

export function useCommunity(me: number) {
  const portalSection = ref<'portal' | 'community'>('portal')
  const friends = ref([1002, 1003, 1004])
  const requests = ref([1005])
  const contacts = computed(() => people.filter((p) => friends.value.includes(p.id)))
  const drawer = ref(false)
  const peer = ref<number>()
  const messages = ref<Message[]>([
    { peer: 1002, incoming: true, text: '这张通用卡你先用，记得接收。' },
    { peer: 1002, incoming: true, transferId: 1 },
    { peer: 1003, incoming: true, text: '这批价格不错，看看这张？', link: { sku: 1, listing: 101 } },
  ])
  function openFriends(id?: number) {
    peer.value = id
    drawer.value = true
  }
  function resolveRequest(id: number, accept: boolean) {
    if (!requests.value.includes(id)) return
    requests.value = requests.value.filter((item) => item !== id)
    if (accept) addFriend(id)
  }
  function addFriend(id: number) {
    if (!person(id) || friends.value.includes(id)) return
    requests.value = requests.value.filter((item) => item !== id)
    friends.value.push(id)
  }
  function send(id: number, message: Omit<Message, 'peer' | 'incoming'>) {
    if (!person(id) || !(message.text?.trim() || message.link || message.transferId)) return
    messages.value.push({ ...message, peer: id, incoming: false })
  }
  const posts = ref<Post[]>([])
  function publish(
    topic: Post['topic'],
    body: string,
    link?: Attachment,
    author = me,
    extra?: { title?: string; images?: PostImage[] },
  ) {
    if (!body.trim() || topic === 'all') return
    const id = posts.value.length + 1
    posts.value.unshift({
      id,
      topic,
      author,
      title: extra?.title?.trim() || undefined,
      body: body.trim(),
      images: extra?.images ?? [],
      link,
      time: Date.now(),
      likes: 0,
      liked: false,
      bookmarked: false,
      views: 1,
      comments: [],
    })
  }

  publish(
    'tips',
    '长上下文任务强烈建议把单模型专用卡拖到卡包最前面，Flex 通用卡排在后面兜底。实测这样既能吃满专用卡折扣，又不会把通用卡提前耗空。',
    undefined,
    1004,
    {
      title: '多卡顺位排布技巧：如何最大化利用专用卡与 Flex 卡',
      images: [sampleImages[3]],
    },
  )
  publish(
    'pool',
    '我的东京节点本周平均首字延迟稳定在 126 ms，晚高峰 P95 也没超过 170 ms，分成已经累积了 $19.20。大家晚高峰的延迟通常是多少？欢迎晒图对比。',
    undefined,
    1007,
    {
      title: '东京自组节点一周延迟实测 & T+7 分成记录',
      images: [sampleImages[1]],
    },
  )
  publish(
    'trading',
    '手里多出 3 张封存的 Claude Sonnet 百万 eToken 奖励卡（曜石金卡面，RC-2612 系列），可单出也可打包，价格走市场托管，有需要的直接点下方挂单或私聊。',
    { sku: 0, listing: 1 },
    1006,
    {
      title: '出 3 张封存 Claude Sonnet 百万 eToken 卡',
      images: [sampleImages[2]],
    },
  )
  publish(
    'discussion',
    'GPT-6.3 今天的地板价回到了 $12.80。刚跑完一轮大型代码库分析，缓存命中率拉到 84% 后 eToken 扣得比预期少很多，非常耐用！跑批处理的朋友会分批买入，还是一次备够一周？',
    { sku: 1, listing: 101 },
    1002,
    {
      title: 'GPT-6.3 地板价 $12.80 + 高缓存命中实测分享',
      images: [sampleImages[0]],
    },
  )
  posts.value.forEach((post, i) => {
    post.time -= (i + 1) * 720000
    post.likes = 24 - 4 * i
    post.views = 320 - 48 * i
  })
  posts.value[0].comments.push(
    { author: 1003, body: '我按项目拆开买，先看两天用量，配合缓存命中确实太顶了。' },
    { author: 1007, body: '刚扫了两张 GPT-6.3，配合 Prompt Cache 感觉能用大半个月。' },
  )
  posts.value[1].comments.push({ author: 1002, body: '已拍一张，秒到封存金库。' })

  const freshPool: {
    topic: Post['topic']
    author: number
    title: string
    body: string
    images: PostImage[]
    link?: Attachment
  }[] = [
    {
      topic: 'discussion',
      author: 1009,
      title: '实测长对话 Prompt Cache 命中率 91%，一张 2M 卡跑了一整周',
      body: '把系统提示词和项目上下文固定在最前面后，缓存命中率直接拉到 91%。长对话跑了一整周，eToken 耐用度直接等效于好几倍常规额度。',
      images: [sampleImages[0]],
    },
    {
      topic: 'trading',
      author: 1008,
      title: '收两张 Flex 通用卡，走市场直拍或好友转卡都可以',
      body: '这周要同时跑 Claude 和 GPT-6.3，手里的专用卡快见底了，有封存 Flex 通用卡的朋友欢迎直接挂市场或者私聊我。',
      images: [sampleImages[2]],
      link: { sku: 3, listing: 301 },
    },
    {
      topic: 'pool',
      author: 1003,
      title: '新加了一组新加坡自组节点，欢迎大家测试晚高峰延迟',
      body: '刚在「管理自组」里投喂了一组新凭证并验活通过，目前 P50 延迟 108 ms，欢迎反馈实测体验。',
      images: [sampleImages[1]],
    },
  ]
  let freshCursor = 0

  function refreshPosts() {
    for (const post of posts.value) {
      post.views += Math.floor(2 + Math.random() * 9)
    }
    if (freshCursor < freshPool.length) {
      const next = freshPool[freshCursor++]
      publish(next.topic, next.body, next.link, next.author, {
        title: next.title,
        images: next.images,
      })
      return true
    }
    return false
  }

  return {
    portalSection,
    friends,
    contacts,
    requests,
    resolveRequest,
    addFriend,
    drawer,
    peer,
    openFriends,
    messages,
    send,
    posts,
    publish,
    refreshPosts,
  }
}
