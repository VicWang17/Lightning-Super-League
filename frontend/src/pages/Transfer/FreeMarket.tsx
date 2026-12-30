import { useState, useEffect, useCallback, useRef } from 'react'
import { X } from 'lucide-react'
import { Link } from 'react-router-dom'
import {
  ChevronLeft,
  ChevronRight,
  Loader,
} from '../../components/ui/pixel-icons'
import { TransferTabs } from '../../components/transfer/TransferTabs'
import { PageHeader } from '../../components/ui/PageHeader'
import Avatar from '../../components/ui/Avatar'
import api from '../../api/client'
import type { FreeMarketPlayer, FreeMarketPreview, FreeMarketSignResult } from '../../types/free_market'
import { ORIGIN_NAMES, ORIGIN_COLORS } from '../../types/free_market'

const formatMoney = (amount: number) =>
  (amount / 10000).toLocaleString('zh-CN', { maximumFractionDigits: 6 }) + '万'

const positionOptions = [
  { value: '', label: '全部位置' },
  { value: 'FW', label: '前锋' },
  { value: 'MF', label: '中场' },
  { value: 'DF', label: '后卫' },
  { value: 'GK', label: '门将' },
]

const originOptions = [
  { value: '', label: '全部来源' },
  { value: 'contract_expired', label: '合同到期' },
  { value: 'released', label: '解约球员' },
  { value: 'academy_released', label: '青训新人' },
  { value: 'auto_generated', label: '系统兜底' },
]

const positionColors: Record<string, string> = {
  FW: 'bg-alarm text-night',
  MF: 'bg-action text-ink',
  DF: 'bg-ice text-night',
  GK: 'bg-gold text-night',
}

interface Filters {
  position: string
  min_ovr: string
  max_ovr: string
  min_age: string
  max_age: string
  origin: string
}

interface FreeMarketProps {
  embedded?: boolean
}

export default function FreeMarket({ embedded }: FreeMarketProps = {}) {
  const [players, setPlayers] = useState<FreeMarketPlayer[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [page, setPage] = useState(1)
  const [totalPages, setTotalPages] = useState(1)
  const [filters, setFilters] = useState<Filters>({
    position: '',
    min_ovr: '',
    max_ovr: '',
    min_age: '',
    max_age: '',
    origin: '',
  })
  const [showFilters, setShowFilters] = useState(false)

  const previewId = useRef(0)
  const [buyerId, setBuyerId] = useState('')
  const [selectedPlayer, setSelectedPlayer] = useState<FreeMarketPlayer | null>(null)
  const [preview, setPreview] = useState<FreeMarketPreview | null>(null)
  const [previewLoading, setPreviewLoading] = useState(false)
  const [previewError, setPreviewError] = useState<string | null>(null)
  const [signing, setSigning] = useState(false)
  const [signSuccess, setSignSuccess] = useState<FreeMarketSignResult | null>(null)

  const fetchPlayers = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const params: Record<string, string | number> = { page, page_size: 24 }
      if (filters.position) params.position = filters.position
      if (filters.min_ovr) params.min_ovr = Number(filters.min_ovr)
      if (filters.max_ovr) params.max_ovr = Number(filters.max_ovr)
      if (filters.min_age) params.min_age = Number(filters.min_age)
      if (filters.max_age) params.max_age = Number(filters.max_age)
      if (filters.origin) params.origin = filters.origin

      const res = await api.getFreeMarketList(params)
      if (res.success && res.data) {
        setPlayers(res.data.items)
        setTotalPages(res.data.total_pages)
      } else {
        setPlayers([])
        setTotalPages(1)
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '获取数据失败')
    } finally {
      setLoading(false)
    }
  }, [page, filters])

  useEffect(() => {
    fetchPlayers()
  }, [fetchPlayers])

  const handleFilterChange = (key: keyof Filters, value: string) => {
    setFilters(prev => ({ ...prev, [key]: value }))
    setPage(1)
  }

  const resetFilters = () => {
    setFilters({ position: '', min_ovr: '', max_ovr: '', min_age: '', max_age: '', origin: '' })
    setPage(1)
  }

  const openSignModal = async (player: FreeMarketPlayer) => {
    const id = ++previewId.current
    setSelectedPlayer(player)
    setPreview(null)
    setPreviewError(null)
    setSignSuccess(null)
    setPreviewLoading(true)

    try {
      const teamRes = await api.get<{ id: string }>('/teams/my-team')
      if (id !== previewId.current) return
      if (!teamRes.success || !teamRes.data) {
        setPreviewError('无法获取球队信息')
        setPreviewLoading(false)
        return
      }
      const teamId = teamRes.data.id

      const res = await api.previewFreeMarketSign(player.listing_id, {
        team_id: teamId,
        years: 2,
        wage: player.recommended_wage,
        squad_role: 'rotation',
      })
      if (id !== previewId.current) return
      if (res.success && res.data) {
        setBuyerId(teamId)
        setPreview(res.data)
      } else {
        setPreviewError(res.message || '预览失败')
      }
    } catch (err) {
      if (id === previewId.current) setPreviewError(err instanceof Error ? err.message : '预览请求失败')
    } finally {
      if (id === previewId.current) setPreviewLoading(false)
    }
  }

  const handleSign = async () => {
    if (signing || !selectedPlayer || !buyerId || !preview?.can_submit || !preview.can_pay_signing_fee) return
    setSigning(true)
    setPreviewError(null)
    try {
      const res = await api.signFreeMarketPlayer(selectedPlayer.listing_id, {
        team_id: buyerId,
        years: 2,
        wage: selectedPlayer.recommended_wage,
        squad_role: 'rotation',
      })
      if (res.success && res.data) {
        setSignSuccess(res.data)
        // 刷新列表
        fetchPlayers()
      } else {
        setPreviewError(res.message || '签约失败')
      }
    } catch (err) {
      setPreviewError(err instanceof Error ? err.message : '签约请求失败')
    } finally {
      setSigning(false)
    }
  }

  const closeModal = () => {
    if (signing) return
    previewId.current++
    setBuyerId('')
    setSelectedPlayer(null)
    setPreview(null)
    setPreviewError(null)
    setSignSuccess(null)
  }

  return (
    <div className={embedded ? 'space-y-4' : 'space-y-6 max-w-[1400px]'}>
      {!embedded && (
        <>
          <PageHeader
            title="自由市场"
            subtitle="签约自由球员"
            action={
              <button
                onClick={() => setShowFilters(!showFilters)}
                className="px-3 py-2 bg-field border border-line text-sm text-dim hover:text-ink hover:border-ice transition-colors"
              >
                筛选
              </button>
            }
          />

          <TransferTabs />
        </>
      )}

      {embedded && (
        <div className="flex items-center justify-between">
          <h3 className="text-lg font-bold text-ink">自由球员</h3>
          <button
            onClick={() => setShowFilters(!showFilters)}
            className="px-3 py-2 bg-field border border-line text-sm text-dim hover:text-ink hover:border-ice transition-colors"
          >
            筛选
          </button>
        </div>
      )}

      {/* 筛选面板 */}
      {showFilters && (
        <div className="p-4 bg-field border border-line space-y-3">
          <div className="flex flex-wrap gap-3">
            <select
              value={filters.position}
              onChange={e => handleFilterChange('position', e.target.value)}
              className="px-3 py-2 bg-panel border border-line text-sm text-ink focus:border-ice outline-none"
            >
              {positionOptions.map(o => <option key={o.value} value={o.value}>{o.label}</option>)}
            </select>
            <select
              value={filters.origin}
              onChange={e => handleFilterChange('origin', e.target.value)}
              className="px-3 py-2 bg-panel border border-line text-sm text-ink focus:border-ice outline-none"
            >
              {originOptions.map(o => <option key={o.value} value={o.value}>{o.label}</option>)}
            </select>
            <input
              type="number"
              placeholder="最低OVR"
              value={filters.min_ovr}
              onChange={e => handleFilterChange('min_ovr', e.target.value)}
              className="w-24 px-3 py-2 bg-panel border border-line text-sm text-ink placeholder:text-dim focus:border-ice outline-none"
            />
            <input
              type="number"
              placeholder="最高OVR"
              value={filters.max_ovr}
              onChange={e => handleFilterChange('max_ovr', e.target.value)}
              className="w-24 px-3 py-2 bg-panel border border-line text-sm text-ink placeholder:text-dim focus:border-ice outline-none"
            />
            <input
              type="number"
              placeholder="最低年龄"
              value={filters.min_age}
              onChange={e => handleFilterChange('min_age', e.target.value)}
              className="w-24 px-3 py-2 bg-panel border border-line text-sm text-ink placeholder:text-dim focus:border-ice outline-none"
            />
            <input
              type="number"
              placeholder="最高年龄"
              value={filters.max_age}
              onChange={e => handleFilterChange('max_age', e.target.value)}
              className="w-24 px-3 py-2 bg-panel border border-line text-sm text-ink placeholder:text-dim focus:border-ice outline-none"
            />
            <button
              onClick={resetFilters}
              className="px-3 py-2 text-sm text-dim hover:text-ink border border-line hover:border-ice transition-colors"
            >
              重置
            </button>
          </div>
        </div>
      )}

      {/* 加载 & 错误 */}
      {loading && (
        <div className="flex items-center justify-center py-12 text-sm text-dim">
          加载中...
        </div>
      )}
      {error && (
        <div className="p-4 bg-alarm/10 border border-alarm/40 text-alarm text-sm">
          {error}
        </div>
      )}

      {/* 球员列表 */}
      {!loading && !error && (
        <>
          <div className="market-list is-free">
            <div
              className="fresh-roster-row text-xs font-bold text-dim uppercase tracking-wider opacity-80 pointer-events-none"
            >
              <span className="text-center">头像</span>
              <span className="px-2">球员 / 来源</span>
              <span className="text-center">年龄</span>
              <span className="text-center">能力</span>
              <span className="text-center">潜力</span>
              <span className="text-center">签字费</span>
              <span className="text-center">建议季薪</span>
              <span className="text-center">上架</span>
              <span className="text-right px-2">操作</span>
            </div>

            {players.map((p) => (
              <div
                key={p.listing_id}
                className="fresh-roster-row group"
              >
                <Avatar src={p.avatar_url} name={p.name} size="lg" />

                <div className="min-w-0 px-2 overflow-hidden">
                  <div className="flex items-center gap-2">
                    <Link
                      to={`/players/${p.player_id}`}
                      className="truncate text-sm font-bold text-ink hover:text-mint transition-colors"
                    >
                      {p.name}
                    </Link>
                    <span className={clsx('px-1.5 py-0.5 text-xs', positionColors[p.position] || 'bg-panel text-ink')}>
                      {p.position}
                    </span>
                  </div>
                  <div className="flex items-center gap-2 text-xs">
                    <span className={clsx(ORIGIN_COLORS[p.origin as keyof typeof ORIGIN_COLORS] || 'text-dim')}>
                      {ORIGIN_NAMES[p.origin as keyof typeof ORIGIN_NAMES] || p.origin}
                    </span>
                    {p.is_rookie_protected && (
                      <span className="px-1.5 py-0.5 bg-mint/20 text-mint border border-line">
                        新人保护
                      </span>
                    )}
                  </div>
                </div>

                <div className="text-center">
                  <strong className="text-sm font-bold text-ink">{p.age}</strong>
                </div>
                <div className="text-center">
                  <strong className="text-sm font-bold text-ink">{p.ovr}</strong>
                </div>
                <div className="text-center">
                  <strong className="text-sm font-bold text-ink">{p.potential_letter}</strong>
                </div>
                <div className="text-center">
                  <strong className="text-sm font-bold text-mint">{formatMoney(p.signing_fee)}</strong>
                </div>
                <div className="text-center">
                  <strong className="text-sm font-bold text-ink">{formatMoney(p.recommended_wage)}</strong>
                </div>
                <div className="text-center">
                  <strong className="text-sm font-bold text-dim">第{p.listed_at_day}天</strong>
                </div>
                <div className="flex items-center justify-end">
                  <button
                    onClick={() => openSignModal(p)}
                    className="px-4 py-1.5 bg-action hover:bg-raised text-ink text-xs font-bold border border-line transition-colors"
                  >
                    签约
                  </button>
                </div>
              </div>
            ))}
          </div>

          {players.length === 0 && (
            <div className="text-center py-12 text-dim">
              <p className="text-sm">暂无符合条件的自由球员</p>
            </div>
          )}

          {/* 分页 */}
          {totalPages > 1 && (
            <div className="flex items-center justify-center gap-2 pt-4">
              <button
                onClick={() => setPage(p => Math.max(1, p - 1))}
                disabled={page === 1}
                className="p-2 bg-field border border-line text-dim hover:text-ink disabled:opacity-30 disabled:cursor-not-allowed transition-colors"
              >
                <ChevronLeft className="w-4 h-4" />
              </button>
              <span className="text-sm text-dim">
                第 {page} / {totalPages} 页
              </span>
              <button
                onClick={() => setPage(p => Math.min(totalPages, p + 1))}
                disabled={page === totalPages}
                className="p-2 bg-field border border-line text-dim hover:text-ink disabled:opacity-30 disabled:cursor-not-allowed transition-colors"
              >
                <ChevronRight className="w-4 h-4" />
              </button>
            </div>
          )}
        </>
      )}

      {/* 签约弹窗 */}
      {selectedPlayer && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-raised p-4">
          <div className="w-full max-w-md max-h-[90dvh] overflow-y-auto bg-field border border-line shadow-pixel-lg">
            <div className="flex items-center justify-between p-4 border-b border-line">
              <h3 className="text-lg font-bold text-ink">
                {signSuccess ? '签约成功' : `签约 ${selectedPlayer.name}`}
              </h3>
              <button disabled={signing} aria-label="关闭" onClick={closeModal} className="text-dim hover:text-ink">
                <X className="w-5 h-5" />
              </button>
            </div>

            <div className="p-4 space-y-4">
              {previewLoading && (
                <div className="flex items-center justify-center py-8">
                  <Loader className="w-6 h-6 text-mint animate-spin" />
                </div>
              )}

              {previewError && (
                <div className="p-3 bg-alarm/10 border border-alarm/40 text-alarm text-sm">
                  {previewError}
                </div>
              )}

              {signSuccess && (
                <div className="space-y-3">
                  <div className="text-mint">
                    <span className="font-bold">签约完成！</span>
                  </div>
                  <div className="space-y-2 text-sm text-dim">
                    <p>合同ID: <span className="text-ink font-mono">{signSuccess.contract_id}</span></p>
                    <p>球员ID: <span className="text-ink font-mono">{signSuccess.player_id}</span></p>
                    <p>签字费: <span className="text-mint font-bold">{formatMoney(signSuccess.signing_fee)}</span></p>
                  </div>
                  <button
                    onClick={closeModal}
                    className="w-full py-2 bg-action hover:bg-raised text-ink text-sm font-bold border border-line transition-colors"
                  >
                    确定
                  </button>
                </div>
              )}

              {preview && !signSuccess && (
                <div className="space-y-3">
                  <div className="space-y-2 text-sm">
                    <div className="flex justify-between">
                      <span className="text-dim">签字费</span>
                      <span className="text-mint font-bold">{formatMoney(preview.signing_fee)}</span>
                    </div>
                    <div className="flex justify-between">
                      <span className="text-dim">季薪</span>
                      <span className="text-ink">{formatMoney(preview.offered_wage)}</span>
                    </div>
                    <div className="flex justify-between">
                      <span className="text-dim">建议季薪</span>
                      <span className="text-ink">{formatMoney(preview.recommended_wage)}</span>
                    </div>
                    <div className="flex justify-between">
                      <span className="text-dim">报价与建议季薪之比</span>
                      <span className={preview.wage_ratio >= 1 ? 'text-mint' : preview.wage_ratio >= 0.8 ? 'text-gold' : 'text-alarm'}>
                        {Math.round(preview.wage_ratio * 100)}%
                      </span>
                    </div>
                    <div className="flex justify-between">
                      <span className="text-dim">球员反应</span>
                      <span className="text-ink">{preview.visible_reaction}</span>
                    </div>
                    <div className="flex justify-between">
                      <span className="text-dim">签约后薪资帽占比</span>
                      <span className="text-ink">{preview.wage_cap_after_pct}%</span>
                    </div>
                    <div className="flex justify-between">
                      <span className="text-dim">余额（扣签字费后）</span>
                      <span className={preview.can_submit ? 'text-mint' : 'text-alarm'}>
                        {formatMoney(preview.balance_after_fee)}
                      </span>
                    </div>
                  </div>

                  {preview.warnings.length > 0 && (
                    <div className="space-y-1">
                      {preview.warnings.map((w, i) => (
                        <p key={i} className="text-xs text-gold">
                          {w}
                        </p>
                      ))}
                    </div>
                  )}

                  <div className="flex gap-2 pt-2">
                    <button
                      onClick={closeModal}
                      disabled={signing}
                      className="flex-1 py-2 bg-panel hover:bg-raised text-ink text-sm font-bold border border-line transition-colors"
                    >
                      取消
                    </button>
                    <button
                      onClick={handleSign}
                      disabled={signing || !preview.can_submit || !preview.can_pay_signing_fee}
                      className="flex-1 py-2 bg-action hover:bg-raised disabled:opacity-40 disabled:cursor-not-allowed text-ink text-sm font-bold border border-line transition-colors"
                    >
                      {signing ? '签约中...' : '确认签约'}
                    </button>
                  </div>
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

function clsx(...args: (string | false | undefined)[]) {
  return args.filter(Boolean).join(' ')
}
