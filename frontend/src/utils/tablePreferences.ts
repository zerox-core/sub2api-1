const MIN_TABLE_PAGE_SIZE = 5
const MAX_TABLE_PAGE_SIZE = 1000

export const DEFAULT_TABLE_PAGE_SIZE = 20
export const DEFAULT_TABLE_PAGE_SIZE_OPTIONS = [10, 20, 50, 100]

const sanitizePageSize = (value: unknown): number | null => {
  const size = Number(value)
  if (!Number.isInteger(size)) return null
  if (size < MIN_TABLE_PAGE_SIZE || size > MAX_TABLE_PAGE_SIZE) return null
  return size
}

const parsePageSizeForSelection = (value: unknown): number | null => {
  const size = Number(value)
  if (!Number.isInteger(size)) return null
  if (size < MIN_TABLE_PAGE_SIZE) return null
  return size
}

const getInjectedAppConfig = () => {
  if (typeof window === 'undefined') return null
  return window.__APP_CONFIG__ ?? null
}

const getSanitizedConfiguredOptions = (): number[] => {
  const configured = getInjectedAppConfig()?.table_page_size_options
  if (!Array.isArray(configured)) return []

  return Array.from(
    new Set(
      configured
        .map((value) => sanitizePageSize(value))
        .filter((value): value is number => value !== null)
    )
  ).sort((a, b) => a - b)
}

const normalizePageSizeToOptions = (value: number, options: number[]): number => {
  for (const option of options) {
    if (option >= value) {
      return option
    }
  }
  return options[options.length - 1]
}

export const getConfiguredTableDefaultPageSize = (): number => {
  const configured = sanitizePageSize(getInjectedAppConfig()?.table_default_page_size)
  if (configured === null) {
    return DEFAULT_TABLE_PAGE_SIZE
  }
  return configured
}

export const getConfiguredTablePageSizeOptions = (): number[] => {
  const unique = getSanitizedConfiguredOptions()
  if (unique.length === 0) {
    return [...DEFAULT_TABLE_PAGE_SIZE_OPTIONS]
  }

  return unique.length > 0 ? unique : [...DEFAULT_TABLE_PAGE_SIZE_OPTIONS]
}

export const normalizeTablePageSize = (value: unknown): number => {
  const normalized = parsePageSizeForSelection(value)
  const defaultSize = getConfiguredTableDefaultPageSize()
  const options = getConfiguredTablePageSizeOptions()
  if (normalized !== null) {
    return normalizePageSizeToOptions(normalized, options)
  }
  return normalizePageSizeToOptions(defaultSize, options)
}

export interface TableColumnLayoutPrefs {
  widths: Record<string, number>
  order: string[]
}

const TABLE_LAYOUT_STORAGE_PREFIX = 'sub2api_table_layout_v1:'
const MIN_COL_WIDTH = 64
const MAX_COL_WIDTH = 900

export const readTableColumnLayoutPrefs = (key: string): TableColumnLayoutPrefs => {
  if (typeof window === 'undefined' || !key) {
    return { widths: {}, order: [] }
  }
  try {
    const raw = window.localStorage.getItem(TABLE_LAYOUT_STORAGE_PREFIX + key)
    if (!raw) return { widths: {}, order: [] }
    const parsed = JSON.parse(raw) as Partial<TableColumnLayoutPrefs>
    const widths: Record<string, number> = {}
    if (parsed.widths && typeof parsed.widths === 'object') {
      for (const [k, v] of Object.entries(parsed.widths)) {
        const n = Number(v)
        if (Number.isFinite(n) && n >= MIN_COL_WIDTH && n <= MAX_COL_WIDTH) {
          widths[k] = Math.round(n)
        }
      }
    }
    const order = Array.isArray(parsed.order)
      ? parsed.order.filter((item): item is string => typeof item === 'string' && item.length > 0)
      : []
    return { widths, order }
  } catch {
    return { widths: {}, order: [] }
  }
}

export const writeTableColumnLayoutPrefs = (key: string, prefs: TableColumnLayoutPrefs): void => {
  if (typeof window === 'undefined' || !key) return
  try {
    window.localStorage.setItem(TABLE_LAYOUT_STORAGE_PREFIX + key, JSON.stringify(prefs))
  } catch {
    // Ignore storage quota errors
  }
}

export const clearTableColumnLayoutPrefs = (key: string): void => {
  if (typeof window === 'undefined' || !key) return
  try {
    window.localStorage.removeItem(TABLE_LAYOUT_STORAGE_PREFIX + key)
  } catch {
    // Ignore storage errors
  }
}

