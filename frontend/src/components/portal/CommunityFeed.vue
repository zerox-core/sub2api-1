<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { money, series, stamp, usePreviewStore } from '@/mock/store'
import { person, sampleImages, topics, type Attachment, type PostImage } from '@/mock/community'
import { useAppStore, useAuthStore } from '@/stores'
import * as portalApi from '@/api/portalEcosystem'
import Icon from '@/components/icons/Icon.vue'

withDefaults(
  defineProps<{
    embedded?: boolean
  }>(),
  {
    embedded: false,
  },
)

const { t } = useI18n()
const isMock = import.meta.env.VITE_MOCK_API === '1'
const p = usePreviewStore()
const app = useAppStore()
const auth = useAuthStore()
const route = useRoute()

type Topic = (typeof topics)[number]
type SortMode = 'latest' | 'hot' | 'media' | 'saved'

const filter = ref<Topic>('all')
const sortMode = ref<SortMode>('latest')
const keyword = ref('')
const layout = ref<'grid' | 'list'>('grid')
const composerOpen = ref(false)

const topic = ref<Topic>('discussion')
const title = ref('')
const body = ref('')
const cardId = ref(0)
const draftImages = ref<PostImage[]>([])
const fileInput = ref<HTMLInputElement | null>(null)

const expanded = ref(Number(route.query.post) || 0)
const replies = ref<Record<number, string>>({})
const lightbox = ref<PostImage | null>(null)

// Real backend state when VITE_MOCK_API !== '1'
const realPosts = ref<portalApi.CommunityPost[]>([])
const realComments = ref<Record<number, portalApi.CommunityComment[]>>({})
const busy = ref(false)

async function loadRealPosts() {
  if (isMock) return
  try {
    const sortMap: Record<SortMode, 'latest' | 'hot' | 'images' | 'bookmarked'> = {
      latest: 'latest',
      hot: 'hot',
      media: 'images',
      saved: 'bookmarked',
    }
    const res = await portalApi.listCommunityPosts({
      category: filter.value === 'all' ? undefined : filter.value,
      sort: sortMap[sortMode.value],
      q: keyword.value.trim() || undefined,
      limit: 50,
    })
    realPosts.value = res.posts ?? []
  } catch (err) {
    app.showError((err as { message?: string })?.message || t('common.error'))
  }
}

async function loadRealComments(postId: number) {
  if (isMock) return
  try {
    const res = await portalApi.listCommunityComments(postId)
    realComments.value[postId] = res.comments ?? []
  } catch (err) {
    app.showError((err as { message?: string })?.message || t('common.error'))
  }
}

if (!isMock) {
  onMounted(() => {
    void loadRealPosts()
  })
  watch([filter, sortMode], () => {
    void loadRealPosts()
  })
  watch(expanded, (id) => {
    if (id && !realComments.value[id]) {
      void loadRealComments(id)
    }
  })
}

const choices = computed(() => (isMock ? [...p.sealed, ...p.listed] : []))

const displayPosts = computed(() => {
  if (isMock) return p.posts
  return realPosts.value.map((rp) => ({
    id: rp.id,
    topic: (topics.includes(rp.category as Topic) ? rp.category : 'discussion') as Topic,
    author: rp.author_id,
    authorName: rp.author_name || `#${rp.author_id}`,
    title: rp.title,
    body: rp.content,
    images: (rp.images ?? []).map((url) => ({ url, caption: '' })),
    time: Date.parse(rp.created_at) || Date.now(),
    views: rp.views_count,
    likes: rp.likes_count - (rp.liked ? 1 : 0),
    liked: rp.liked,
    bookmarked: rp.bookmarked,
    link: undefined as Attachment | undefined,
    comments: (realComments.value[rp.id] ?? []).map((c) => ({
      author: c.author_id,
      authorName: c.author_name || `#${c.author_id}`,
      body: c.content,
    })),
    commentsCount: rp.comments_count,
  }))
})

const filteredPosts = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  let list = displayPosts.value.filter((post) => {
    if (filter.value !== 'all' && post.topic !== filter.value) return false
    if (sortMode.value === 'media' && !post.images.length) return false
    if (sortMode.value === 'saved' && !post.bookmarked) return false
    if (q) {
      const hay = [post.title ?? '', post.body, author(post.author, (post as { authorName?: string }).authorName)].join(' ').toLowerCase()
      if (!hay.includes(q)) return false
    }
    return true
  })
  if (isMock && sortMode.value === 'hot') {
    list = [...list].sort(
      (a, b) =>
        b.likes + Number(b.liked) + b.comments.length * 2 - (a.likes + Number(a.liked) + a.comments.length * 2),
    )
  }
  return list
})

function onPickFiles(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files ?? [])
  const remaining = Math.max(0, 4 - draftImages.value.length)
  for (const file of files.slice(0, remaining)) {
    const reader = new FileReader()
    reader.onload = () => {
      if (typeof reader.result === 'string') {
        draftImages.value.push({ url: reader.result, caption: file.name })
      }
    }
    reader.readAsDataURL(file)
  }
  input.value = ''
}

function addSampleImage() {
  if (draftImages.value.length >= 4) return
  const next = sampleImages[draftImages.value.length % sampleImages.length]
  draftImages.value.push({ ...next })
}

function removeDraftImage(index: number) {
  draftImages.value.splice(index, 1)
}

async function publish() {
  if (!body.value.trim()) return
  if (!isMock) {
    if (busy.value) return
    busy.value = true
    try {
      await portalApi.createCommunityPost({
        category: topic.value,
        title: title.value.trim() || body.value.trim().slice(0, 32),
        content: body.value.trim(),
        images: draftImages.value.map((img) => img.url),
      })
      title.value = ''
      body.value = ''
      cardId.value = 0
      draftImages.value = []
      composerOpen.value = false
      filter.value = 'all'
      sortMode.value = 'latest'
      app.showSuccess('图文动态已发布至社区')
      await loadRealPosts()
    } catch (err) {
      app.showError((err as { message?: string })?.message || t('common.error'))
    } finally {
      busy.value = false
    }
    return
  }
  const card = choices.value.find((c) => c.id === cardId.value)
  if (cardId.value && !card) return
  let link: Attachment | undefined
  if (card) {
    link =
      card.status === 'listed'
        ? { sku: card.sku, listing: card.id }
        : { sku: card.sku, card: card.id }
  }
  p.publish(topic.value, body.value, link, p.user.id, {
    title: title.value,
    images: [...draftImages.value],
  })
  title.value = ''
  body.value = ''
  cardId.value = 0
  draftImages.value = []
  composerOpen.value = false
  filter.value = 'all'
  sortMode.value = 'latest'
  p.notify('图文动态已发布至社区')
}

async function toggleReaction(postId: number, kind: 'like' | 'bookmark') {
  if (isMock) {
    const post = p.posts.find((item) => item.id === postId)
    if (!post) return
    if (kind === 'like') post.liked = !post.liked
    else post.bookmarked = !post.bookmarked
    return
  }
  const rp = realPosts.value.find((item) => item.id === postId)
  if (!rp) return
  try {
    const res = await portalApi.toggleCommunityReaction(postId, kind)
    if (kind === 'like') {
      rp.liked = res.active
      rp.likes_count = Math.max(0, rp.likes_count + (res.active ? 1 : -1))
    } else {
      rp.bookmarked = res.active
      rp.bookmarks_count = Math.max(0, rp.bookmarks_count + (res.active ? 1 : -1))
    }
  } catch (err) {
    app.showError((err as { message?: string })?.message || t('common.error'))
  }
}

async function reply(id: number) {
  const text = replies.value[id]?.trim()
  if (!text) return
  if (!isMock) {
    try {
      const res = await portalApi.addCommunityComment(id, text)
      if (!realComments.value[id]) realComments.value[id] = []
      realComments.value[id].push(res.comment)
      const rp = realPosts.value.find((item) => item.id === id)
      if (rp) rp.comments_count += 1
      replies.value[id] = ''
    } catch (err) {
      app.showError((err as { message?: string })?.message || t('common.error'))
    }
    return
  }
  const post = p.posts.find((item) => item.id === id)
  if (!post) return
  post.comments.push({ author: p.user.id, body: text })
  replies.value[id] = ''
}

function author(id: number, explicitName?: string) {
  if (explicitName) return explicitName
  if (!isMock && auth.user?.id === id) return auth.user.username || auth.user.email
  return person(id)?.name ?? p.user.name
}

function postAuthor(post: { author: number; authorName?: string }) {
  return author(post.author, post.authorName)
}

function commentAuthor(comment: { author: number; authorName?: string }) {
  return author(comment.author, comment.authorName)
}

function commentCount(post: { comments: unknown[]; commentsCount?: number }) {
  return post.commentsCount ?? post.comments.length
}

function isOnline(id: number) {
  return isMock ? (person(id)?.online ?? true) : true
}

function topicLabel(key: Topic) {
  if (key === 'pool') return '自组分享'
  return t('portal.' + key)
}
</script>

<template>
  <div class="community-feed stack">
    <!-- Top Control Bar: Heading / Search / View Toggle -->
    <div class="community-header">
      <div>
        <div class="flex items-center gap-2.5">
          <h2 class="text-xl font-semibold tracking-tight">{{ t('portal.community') }}</h2>
          <span class="tag">{{ displayPosts.length }} 篇图文</span>
        </div>
        <p class="mt-0.5 text-xs text-[var(--muted)]">
          行情探讨、奖励卡实测晒图、自组节点经验与求购出卡交流
        </p>
      </div>

      <div class="community-controls">
        <div class="community-search">
          <Icon name="search" size="xs" />
          <input
            v-model="keyword"
            type="search"
            placeholder="搜索图文标题、正文或作者…"
            aria-label="搜索社区内容"
          />
        </div>

        <div class="segments" role="group" aria-label="视图切换">
          <button type="button" :aria-pressed="layout === 'grid'" @click="layout = 'grid'" title="双列图文画廊">
            画廊
          </button>
          <button type="button" :aria-pressed="layout === 'list'" @click="layout = 'list'" title="单列信息流">
            列表
          </button>
        </div>

        <button type="button" class="primary" @click="composerOpen = !composerOpen">
          <Icon name="plus" size="sm" />{{ composerOpen ? '收起发帖' : '发图文' }}
        </button>
      </div>
    </div>

    <!-- Rich Image+Text Composer -->
    <Transition name="composer-reveal">
      <form v-if="composerOpen" class="surface composer rich-composer" @submit.prevent="publish">
      <div class="line flex-wrap">
        <div class="segments" role="group" :aria-label="t('portal.topic')">
          <button
            v-for="key in topics.slice(1)"
            :key="key"
            type="button"
            :aria-pressed="topic === key"
            @click="topic = key"
          >
            {{ topicLabel(key) }}
          </button>
        </div>
        <span class="text-xs text-[var(--muted)]">最多上传 4 张配图</span>
      </div>

      <input
        v-model="title"
        type="text"
        maxlength="80"
        placeholder="加一个醒目的标题（选填）"
        class="composer-title"
      />

      <textarea
        v-model="body"
        :placeholder="t('portal.placeholder')"
        :aria-label="t('portal.placeholder')"
        maxlength="1200"
        required
        rows="3"
      />

      <!-- Image Upload Preview Strip -->
      <div v-if="draftImages.length" class="draft-images">
        <div v-for="(img, idx) in draftImages" :key="idx" class="draft-thumb">
          <img :src="img.url" :alt="img.caption || '配图预览'" />
          <button
            type="button"
            class="draft-remove"
            aria-label="移除图片"
            @click="removeDraftImage(idx)"
          >
            ×
          </button>
        </div>
      </div>

      <div class="line flex-wrap gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <input
            ref="fileInput"
            type="file"
            accept="image/*"
            multiple
            class="hidden"
            @change="onPickFiles"
          />
          <button
            type="button"
            class="secondary"
            :disabled="draftImages.length >= 4"
            @click="fileInput?.click()"
          >
            <Icon name="upload" size="sm" />上传图片 ({{ draftImages.length }}/4)
          </button>
          <button
            type="button"
            class="secondary"
            :disabled="draftImages.length >= 4"
            @click="addSampleImage"
          >
            <Icon name="sparkles" size="sm" />插入示例图
          </button>
          <select v-model="cardId" :aria-label="t('portal.attach')">
            <option :value="0">{{ t('portal.attach') }}</option>
            <option v-for="card in choices" :key="card.id" :value="card.id">
              {{ series[card.sku].name }} · {{ card.code }} ·
              {{ card.status === 'listed' ? money(card.price) : t('portal.sealed') }}
            </option>
          </select>
        </div>

        <button class="primary" :disabled="!body.trim()">
          <Icon name="upload" size="sm" />{{ t('portal.publish') }}
        </button>
      </div>
    </form>
    </Transition>

    <!-- Topic Tabs + Sort Pills -->
    <div class="community-filter-bar">
      <div class="tabs border-0">
        <button
          v-for="key in topics"
          :key="key"
          type="button"
          :aria-pressed="filter === key"
          @click="filter = key"
        >
          {{ topicLabel(key) }}
        </button>
      </div>

      <div class="segments" role="group" aria-label="排序筛选">
        <button type="button" :aria-pressed="sortMode === 'latest'" @click="sortMode = 'latest'">最新</button>
        <button type="button" :aria-pressed="sortMode === 'hot'" @click="sortMode = 'hot'">热门</button>
        <button type="button" :aria-pressed="sortMode === 'media'" @click="sortMode = 'media'">图文</button>
        <button type="button" :aria-pressed="sortMode === 'saved'" @click="sortMode = 'saved'">收藏</button>
      </div>
    </div>

    <!-- Posts Gallery / Feed -->
    <TransitionGroup tag="div" name="feed-card" :class="layout === 'grid' ? 'community-grid' : 'stack'">
      <article
        v-for="post in filteredPosts"
        :key="post.id"
        class="surface post-card"
        :class="{ highlight: post.id === Number(route.query.post) }"
      >
        <div class="flex items-center gap-3">
          <span class="profile-mark" :class="{ online: isOnline(post.author) }">
            {{ postAuthor(post)[0] }}
          </span>
          <div class="min-w-0 flex-1">
            <b class="block truncate text-sm">{{ postAuthor(post) }}</b>
            <small>{{ stamp(post.time) }} · {{ post.views }} 浏览</small>
          </div>
          <span class="tag">{{ topicLabel(post.topic) }}</span>
        </div>

        <h3 v-if="post.title" class="post-title">{{ post.title }}</h3>

        <p class="post-body">{{ post.body }}</p>

        <!-- Image Gallery -->
        <div
          v-if="post.images.length"
          class="post-gallery"
          :class="post.images.length === 1 ? 'single' : 'multi'"
        >
          <button
            v-for="(img, i) in post.images"
            :key="i"
            type="button"
            class="gallery-item"
            @click="lightbox = img"
          >
            <img :src="img.url" :alt="img.caption || post.title || '社区配图'" loading="lazy" />
            <span v-if="img.caption" class="gallery-caption">{{ img.caption }}</span>
          </button>
        </div>

        <!-- Attached Reward Card / Listing -->
        <RouterLink
          v-if="post.link"
          class="attachment line"
          :data-sku="post.link.sku"
          :to="{ path: '/market', query: { sku: post.link.sku, listing: post.link.listing } }"
        >
          <div>
            <b class="series-name">{{ series[post.link.sku].name }}</b>
            <small>
              {{ t(post.link.listing ? 'portal.offer' : 'portal.sealed') }} · #{{
                post.link.listing ?? post.link.card
              }}
            </small>
          </div>
          <Icon name="arrowRight" size="sm" />
        </RouterLink>

        <!-- Actions Bar -->
        <div class="post-actions">
          <button
            type="button"
            class="action-btn"
            :class="{ accent: post.liked, 'pop-active': post.liked }"
            :aria-pressed="post.liked"
            @click="toggleReaction(post.id, 'like')"
          >
            <Icon name="sparkles" size="sm" />{{ post.likes + Number(post.liked) }}
          </button>
          <button
            type="button"
            class="action-btn"
            :aria-expanded="expanded === post.id"
            @click="expanded = expanded === post.id ? 0 : post.id"
          >
            <Icon name="chatBubble" size="sm" />{{ commentCount(post) }}
          </button>
          <button
            type="button"
            class="action-btn"
            :class="{ accent: post.bookmarked, 'pop-active': post.bookmarked }"
            :aria-pressed="post.bookmarked"
            @click="toggleReaction(post.id, 'bookmark')"
          >
            <svg class="h-4 w-4" viewBox="0 0 24 24" :fill="post.bookmarked ? 'currentColor' : 'none'" stroke="currentColor" stroke-width="1.75">
              <path stroke-linecap="round" stroke-linejoin="round" d="M17.593 3.322c1.1.128 1.907 1.077 1.907 2.185V21L12 17.25 4.5 21V5.507c0-1.108.806-2.057 1.907-2.185a48.507 48.507 0 0111.186 0z" />
            </svg>
            {{ post.bookmarked ? '已收藏' : '收藏' }}
          </button>
          <div v-if="isMock && post.author !== p.user.id" class="ml-auto flex items-center gap-3">
            <button type="button" class="link" @click="p.openFriends(post.author)">
              <Icon name="chat" size="sm" />{{ t('portal.chat') }}
            </button>
            <button
              v-if="!p.friends.includes(post.author)"
              type="button"
              class="link"
              @click="p.addFriend(post.author)"
            >
              <Icon name="userPlus" size="sm" />{{ t('portal.add') }}
            </button>
          </div>
        </div>

        <!-- Comments Drawer Inline -->
        <Transition name="comments-slide">
          <div v-if="expanded === post.id" class="post-comments">
            <div v-for="(comment, i) in post.comments" :key="i" class="comment-item">
              <b>{{ commentAuthor(comment) }}</b>
              <span>{{ comment.body }}</span>
            </div>
            <p v-if="!post.comments.length" class="text-xs text-[var(--muted)]">还没有评论，来抢沙发吧</p>
            <form class="reply" @submit.prevent="reply(post.id)">
              <input
                v-model="replies[post.id]"
                placeholder="写下你的评论…"
                required
                maxlength="500"
              />
              <button class="secondary" :disabled="!replies[post.id]?.trim()">
                {{ t('portal.send') }}
              </button>
            </form>
          </div>
        </Transition>
      </article>
    </TransitionGroup>

    <p v-if="!filteredPosts.length" class="py-8 text-center text-sm text-[var(--muted)]">
      {{ sortMode === 'saved' ? '还没有收藏的图文内容' : t('assets.empty') }}
    </p>

    <!-- Fullscreen Image Lightbox -->
    <Teleport to="body">
      <Transition name="lightbox">
        <div
          v-if="lightbox"
          class="community-lightbox"
          role="dialog"
          aria-modal="true"
          @click.self="lightbox = null"
        >
          <div class="lightbox-inner">
            <button
              type="button"
              class="lightbox-close"
              aria-label="关闭预览"
              @click="lightbox = null"
            >
              ×
            </button>
            <img :src="lightbox.url" :alt="lightbox.caption || '查看大图'" />
            <p v-if="lightbox.caption" class="lightbox-caption">{{ lightbox.caption }}</p>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<style scoped>
.community-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
}

.community-controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.community-search {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 12px;
  min-height: 36px;
  border-radius: 999px;
  background: var(--surface);
  border: 1px solid var(--line);
  color: var(--muted);
}

.community-search input {
  border: 0;
  background: transparent;
  padding: 0;
  font-size: 13px;
  width: 190px;
  color: var(--text);
}

.community-search input:focus {
  outline: none;
}

.community-filter-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  border-bottom: 1px solid var(--line);
  padding-bottom: 6px;
}

.community-filter-bar .tabs {
  border-bottom: 0;
}

.rich-composer {
  display: grid;
  gap: 12px;
}

.composer-title {
  font-weight: 600;
  font-size: 15px;
}

.draft-images {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
  gap: 10px;
}

.draft-thumb {
  position: relative;
  aspect-ratio: 16 / 10;
  border-radius: 12px;
  overflow: hidden;
  border: 1px solid var(--line);
  background: var(--surface-2);
}

.draft-thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.draft-remove {
  position: absolute;
  top: 6px;
  right: 6px;
  width: 22px;
  height: 22px;
  border-radius: 999px;
  background: rgba(0, 0, 0, 0.72);
  color: #fff;
  font-size: 14px;
  line-height: 1;
  display: grid;
  place-items: center;
}

.community-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 20px;
  align-items: start;
}

.post-card {
  display: flex;
  flex-direction: column;
  gap: 14px;
  transition: transform 0.28s cubic-bezier(0.22, 1, 0.36, 1), border-color 0.24s var(--ease), box-shadow 0.28s var(--ease);
}

.post-card:hover {
  transform: translateY(-2px);
  border-color: var(--line-strong);
  box-shadow: var(--shadow-hover);
}

/* Composer Reveal Transition */
.composer-reveal-enter-active {
  transition: opacity 0.32s cubic-bezier(0.22, 1, 0.36, 1), transform 0.32s cubic-bezier(0.22, 1, 0.36, 1);
}

.composer-reveal-leave-active {
  transition: opacity 0.2s ease, transform 0.2s ease;
}

.composer-reveal-enter-from,
.composer-reveal-leave-to {
  opacity: 0;
  transform: translateY(-10px) scale(0.985);
}

/* Feed Cards TransitionGroup (New Post / Refresh / Filter / Layout Switch) */
.feed-card-enter-active {
  transition: opacity 0.42s cubic-bezier(0.22, 1, 0.36, 1), transform 0.42s cubic-bezier(0.22, 1, 0.36, 1);
}

.feed-card-leave-active {
  transition: opacity 0.22s ease, transform 0.22s ease;
}

.feed-card-move {
  transition: transform 0.42s cubic-bezier(0.22, 1, 0.36, 1);
}

.feed-card-enter-from {
  opacity: 0;
  transform: translateY(18px) scale(0.975);
}

.feed-card-leave-to {
  opacity: 0;
  transform: scale(0.96);
}

/* Tactile Micro-Bounce on Like & Bookmark */
.action-btn {
  transition: color 0.2s var(--ease), transform 0.18s var(--ease);
}

.action-btn.pop-active {
  animation: action-pop 0.34s cubic-bezier(0.34, 1.56, 0.64, 1);
}

/* Comments Drawer Reveal */
.comments-slide-enter-active {
  transition: opacity 0.28s cubic-bezier(0.22, 1, 0.36, 1), transform 0.28s cubic-bezier(0.22, 1, 0.36, 1);
}

.comments-slide-leave-active {
  transition: opacity 0.16s ease, transform 0.16s ease;
}

.comments-slide-enter-from,
.comments-slide-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}

/* Lightbox Zoom + Backdrop Fade */
.lightbox-enter-active,
.lightbox-leave-active {
  transition: opacity 0.26s cubic-bezier(0.22, 1, 0.36, 1);
}

.lightbox-enter-active .lightbox-inner,
.lightbox-leave-active .lightbox-inner {
  transition: transform 0.32s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.26s ease;
}

.lightbox-enter-from,
.lightbox-leave-to {
  opacity: 0;
}

.lightbox-enter-from .lightbox-inner,
.lightbox-leave-to .lightbox-inner {
  opacity: 0;
  transform: scale(0.92) translateY(8px);
}

@keyframes action-pop {
  0% { transform: scale(1); }
  45% { transform: scale(1.2); }
  100% { transform: scale(1); }
}

.post-title {
  font-size: 16px;
  font-weight: 600;
  color: var(--text);
  line-height: 1.4;
}

.post-body {
  color: var(--text);
  opacity: 0.9;
  font-size: 13.5px;
  line-height: 1.7;
  white-space: pre-wrap;
}

.post-gallery {
  display: grid;
  gap: 8px;
}

.post-gallery.single {
  grid-template-columns: 1fr;
}

.post-gallery.multi {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.gallery-item {
  position: relative;
  display: block;
  width: 100%;
  aspect-ratio: 16 / 9;
  border-radius: 14px;
  overflow: hidden;
  border: 1px solid var(--line);
  background: var(--surface-2);
  cursor: zoom-in;
  text-align: left;
}

.gallery-item img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  transition: transform 0.28s var(--ease);
}

.gallery-item:hover img {
  transform: scale(1.025);
}

.gallery-caption {
  position: absolute;
  left: 10px;
  bottom: 8px;
  padding: 3px 9px;
  border-radius: 999px;
  font-size: 11px;
  color: #fff;
  background: rgba(7, 8, 12, 0.72);
  backdrop-filter: blur(6px);
}

.post-comments {
  display: grid;
  gap: 10px;
  padding-top: 12px;
  border-top: 1px solid var(--line);
}

.comment-item {
  display: flex;
  gap: 8px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--text);
}

.comment-item b {
  flex: none;
  color: var(--accent);
}

.reply {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px;
}

.community-lightbox {
  position: fixed;
  inset: 0;
  z-index: 90;
  background: rgba(4, 6, 10, 0.86);
  backdrop-filter: blur(8px);
  display: grid;
  place-items: center;
  padding: 24px;
}

.lightbox-inner {
  position: relative;
  max-width: min(960px, 94vw);
  max-height: 88vh;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
}

.lightbox-inner img {
  max-width: 100%;
  max-height: 80vh;
  border-radius: 16px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  box-shadow: 0 24px 60px rgba(0, 0, 0, 0.65);
}

.lightbox-close {
  position: absolute;
  top: -14px;
  right: -14px;
  width: 34px;
  height: 34px;
  border-radius: 999px;
  background: #111318;
  color: #fff;
  border: 1px solid rgba(255, 255, 255, 0.2);
  font-size: 20px;
  line-height: 1;
  display: grid;
  place-items: center;
  cursor: pointer;
}

.lightbox-caption {
  color: #e4e4e7;
  font-size: 13px;
}

@media (max-width: 960px) {
  .community-grid {
    grid-template-columns: 1fr;
  }
}
</style>
