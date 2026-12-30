import { useCallback, useEffect, useMemo, useState } from 'react'
import { ClubScreen, type Briefing, opponent } from '../../hooks/useBriefing'
import { useGameClock } from '../../hooks/useGameClock'
import { MoreHorizontal } from '../../components/ui/pixel-icons'
import { FatigueStatus } from '../../components/ui/FatigueStatus'
import { api } from '../../api/client'
import type { PlayerFatigueItem, TrainingItem, TrainingMode, PlanGroup, PlanSlotData } from '../../types/training'
import { getTemplateItemId, TRAINING_TEMPLATES, type TrainingTemplateDetail } from '../../types/training'
import { checkSlotConflicts } from './components/ConflictEngine'
import type { TrainingConflict } from './components/ConflictEngine'
import TrainingPickerModal from './components/TrainingPickerModal'
import GroupEditorModal from './components/GroupEditorModal'
import { SegmentedTabs } from './components/SegmentedTabs'
import '../../styles/training-system.css'

const DAYS = ['周一', '周二', '周三', '周四', '周五', '周六', '周日']
const PERIODS = [
  { key: 'morning' as const, label: '上午', index: 0 },
  { key: 'afternoon' as const, label: '下午', index: 1 },
  { key: 'evening' as const, label: '晚上', index: 2 },
]

const PERIOD_KEY_INDEX: Record<string, number> = {
  morning: 0,
  afternoon: 1,
  evening: 2,
}

function isSlotLocked(day: number, period: number, currentDay: number, hour: number) {
  return day < currentDay || (day === currentDay && period <= (hour < 12 ? 0 : hour < 18 ? 1 : 2))
}

const DEFAULT_TEMPLATE = TRAINING_TEMPLATES[0]

const ATTR_NAMES: Record<string, string> = {
  sho: '射门', pas: '传球', dri: '盘带', spd: '速度', str_: '力量',
  sta: '体能', acc: '加速', hea: '头球', bal: '平衡', defe: '防守',
  tkl: '抢断', vis: '视野', cro: '传中', con: '控球', fin: '终结',
  com: '镇定', sav: '扑救', ref: '反应', pos: '站位', rus: '出击',
  dec: '决策', fk: '任意球', pk: '点球',
}

const POSITION_NAMES: Record<string, string> = {
  FW: '前锋',
  MF: '中场',
  DF: '后卫',
  GK: '门将',
}

const CATEGORY_LABELS: Record<string, string> = {
  finishing: '终结',
  passing: '传控',
  technical: '技术',
  defending: '防守',
  set_piece: '定位球',
  physical: '身体',
  tactical: '战术',
  goalkeeper: '门将',
  match: '比赛',
  recovery: '恢复',
  analysis: '分析',
  战术: '战术',
  技术: '技术',
  恢复: '恢复',
}

const INTENSITY_LABELS: Record<string, string> = {
  light: '低',
  medium: '中', normal: '中', high: '高', low:'低', heavy: '高',
  hard: '高',
}

// PlanGroup 和 PlanSlotData 已从 ../../types/training 导入

interface MatchDayInfo {
  season_day: number
  hasMatch: boolean
  opponentName?: string
  isHome?: boolean
}

const MODE_LABELS: Record<TrainingMode, { label: string; detail: string }> = {
  team: { label: '全队统一', detail: '同一时段所有球员执行同一训练' },
  groups_2: { label: '双组训练', detail: '分成两组微调课程，切换会重排计划' },
  groups_3: { label: '三组专项', detail: '进攻、防守、门将分别安排，切换会重排计划' },
}

function getTopAttributes(item: TrainingItem, limit = 4) {
  return Object.entries(item.attribute_weights || {})
    .filter(([, weight]) => weight > 0)
    .sort((a, b) => b[1] - a[1])
    .slice(0, limit)
    .map(([attr, weight]) => ({ label: ATTR_NAMES[attr] || attr, weight }))
}

function getBestPositions(item: TrainingItem) {
  return Object.entries(item.position_fit || {})
    .filter(([, fit]) => fit >= 1)
    .sort((a, b) => b[1] - a[1])
    .map(([pos]) => POSITION_NAMES[pos] || pos)
}

function getCategoryLabel(category: string) {
  return CATEGORY_LABELS[category] || category
}

function getCategoryTone(category: string) {
  if (['finishing', 'technical', '技术'].includes(category)) return 'red'
  if (['passing', 'tactical', '战术'].includes(category)) return 'blue'
  if (['defending', 'physical'].includes(category)) return 'green'
  if (['set_piece', 'goalkeeper'].includes(category)) return 'gold'
  if (['recovery', 'analysis', '恢复'].includes(category)) return 'cyan'
  return 'neutral'
}

function getTrainingEffectDesc(item: TrainingItem) {
  if (item.is_recovery) return '恢复体能并控制疲劳，适合比赛后或密集赛程。'
  const attrs = getTopAttributes(item, 3).map(attr => attr.label)
  const positions = getBestPositions(item).slice(0, 3)
  return `${attrs.length ? `重点提升 ${attrs.join('、')}` : '综合训练'}${positions.length ? `，适合 ${positions.join('、')}` : ''}。`
}

export default function WeeklyTraining() {
  return <ClubScreen>{data=><TrainingWeek key={data.season.id} data={data}/>}</ClubScreen>
}

function TrainingWeek({data}: {data: Briefing}) {
  const {virtualNow, loading: syncing, error: timeError} = useGameClock()
  const [error, setError] = useState('')
  const [retries, setRetries] = useState(0)
  const [switching, setSwitching] = useState(false)
  const [currentDay] = useState(data.season.day)
  const weekLength = Math.min(7, data.season.total + 1 - currentDay)
  const startWeekday = (new Date(data.season.starts).getDay()+6)%7
  const teamId = data.club.id
  const seasonId = data.season.id
  const hour = virtualNow.getHours()
  const stale = currentDay !== data.season.day

  const [items, setItems] = useState<TrainingItem[]>([])
  const [fatigue, setFatigue] = useState<PlayerFatigueItem[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [saveMsg, setSaveMsg] = useState('')
  const [selectedCell, setSelectedCell] = useState<{ dayOffset: number; periodIndex: number } | null>(null)
  const [localPlan, setLocalPlan] = useState<Map<string, PlanSlotData>>(new Map())
  const [matchDays, setMatchDays] = useState<Map<number, MatchDayInfo>>(new Map())
  const [activeTemplate, setActiveTemplate] = useState<TrainingTemplateDetail>(DEFAULT_TEMPLATE)
  const [hasUserChanges, setHasUserChanges] = useState(false)
  const [globalMode, setGlobalMode] = useState<TrainingMode>('team')
  const [slotGroupSelection, setSlotGroupSelection] = useState<Map<string, string>>(new Map())
  const [groupConfig, setGroupConfig] = useState<PlanGroup[] | null>(null)
  const [brushItemId, setBrushItemId] = useState<string | null>(null)
  const [isPickerOpen, setIsPickerOpen] = useState(false)
  const [pickerMode, setPickerMode] = useState<'replace' | 'brush'>('replace')
  const [isGroupEditorOpen, setIsGroupEditorOpen] = useState(false)

  const startDay = currentDay

  const getSlotLocked = useCallback((dayOffset: number, periodIndex: number) => {
    return stale || isSlotLocked(startDay + dayOffset, periodIndex, currentDay, hour)
  }, [currentDay, startDay, hour, stale])

  const getCellKey = useCallback((dayOffset: number, slot: string) => `${startDay + dayOffset}-${slot}`, [startDay])
  const getCell = useCallback((dayOffset: number, slot: string) => localPlan.get(getCellKey(dayOffset, slot)), [getCellKey, localPlan])
  const isToday = useCallback((dayOffset: number) => startDay + dayOffset === currentDay, [currentDay, startDay])

  const getItemById = useCallback((id: string | null) => {
    if (!id) return null
    return items.find(item => item.id === id) || null
  }, [items])

  useEffect(() => {
    let cancelled = false

    async function fetchData() {
      setLoading(true)
      setError('')
      try {
        const tid = teamId
        const cDay = currentDay
        const [planRes, fatigueRes, itemsRes, clock] = await Promise.all([
          api.getTeamTrainingPlan(tid, seasonId, cDay, weekLength),
          api.getTeamFatigue(tid), api.getTrainingItems(), api.getClock(),
        ])
        if (cancelled) return
        if (!planRes.success || !itemsRes.success || !fatigueRes.success || !itemsRes.data?.length)
          throw new Error('无法载入完整的训练计划')
        setItems(itemsRes.data)
        const serverHour = new Date(clock.data.virtual_now).getHours()
        const matchMap = new Map<number, MatchDayInfo>()
        for (const fixture of data.fixtures) {
          if (fixture.day < cDay || fixture.day >= cDay+weekLength) continue
          matchMap.set(fixture.day, { season_day: fixture.day, hasMatch:true, isHome:fixture.home.id===tid,
            opponentName:opponent(fixture,tid).name })
        }
        setMatchDays(matchMap)
        if (fatigueRes.success) setFatigue(fatigueRes.data?.players || [])

        const fetchedPlans = planRes.success && Array.isArray(planRes.data) ? planRes.data : []
        const planMap = new Map<string, PlanSlotData>()
        let inferredMode: TrainingMode = 'team'
        for (const plan of fetchedPlans) {
          if (plan.mode && plan.mode !== 'team') {
            inferredMode = plan.mode as TrainingMode
            break
          }
        }
        setGlobalMode(inferredMode)

        for (const plan of fetchedPlans) {
          const groups = plan.groups
            ? plan.groups.map(group => ({
                group_id: group.group_id,
                name: group.name,
                player_ids: group.player_ids,
                training_item_id: group.training_item_id || null,
              }))
            : null

          planMap.set(`${plan.season_day}-${plan.slot}`, {
            mode: (plan.mode as TrainingMode) || 'team',
            training_item_id: plan.training_item_id || null,
            groups,
            isAutoSuggested: false,
            isUserModified: false,
            isMatchDay: false,
          })
        }

        for (let dayOffset = 0; dayOffset < weekLength; dayOffset++) {
          const seasonDay = cDay + dayOffset
          for (const period of PERIODS) {
            const key = `${seasonDay}-${period.key}`
            if (planMap.has(key)) continue

            if (matchMap.has(seasonDay) && period.key === 'evening') {
              planMap.set(key, {
                mode: inferredMode,
                training_item_id: null,
                groups: null,
                isAutoSuggested: false,
                isUserModified: false,
                isMatchDay: true,
              })
              continue
            }

            planMap.set(key, {
              mode: inferredMode,
              training_item_id: inferredMode === 'team' ? getTemplateItemId(DEFAULT_TEMPLATE, dayOffset, period.index) : null,
              groups: null,
              isAutoSuggested: true,
              isUserModified: false,
              isMatchDay: false,
            })
          }
        }

        setLocalPlan(planMap)

        // 默认选中第一个仍可编辑的时段（跳过早于当前时间的已锁定时段）
        let firstEditable: { dayOffset: number; periodIndex: number } | null = null
        for (let d = 0; d < weekLength; d++) {
          for (let p = 0; p < PERIODS.length; p++) {
            const key = `${cDay + d}-${PERIODS[p].key}`
            const cell = planMap.get(key)
            if (!cell?.isMatchDay && !isSlotLocked(cDay + d, p, cDay, serverHour)) {
              firstEditable = { dayOffset: d, periodIndex: p }
              break
            }
          }
          if (firstEditable) break
        }
        setSelectedCell(firstEditable)

        if (inferredMode !== 'team') {
          const prior = fetchedPlans.find(p=>p.mode === inferredMode && p.groups?.length)?.groups
          const autoGroupRes = prior?.length ? {success:true,data:{groups:prior}} : await api.autoGroupPlayers(tid, inferredMode)
          if (cancelled) return
          if (autoGroupRes.success && autoGroupRes.data) {
            const backendGroups = autoGroupRes.data.groups.map(group => ({
              group_id: group.group_id,
              name: group.name,
              player_ids: group.player_ids,
              training_item_id: null as string | null,
            }))
            setGroupConfig(backendGroups)
            setLocalPlan(prev => {
              const next = new Map(prev)
              for (let dayOffset = 0; dayOffset < weekLength; dayOffset++) {
                const seasonDay = cDay + dayOffset
                for (const period of PERIODS) {
                  const key = `${seasonDay}-${period.key}`
                  const cell = next.get(key)
                  if (!cell || cell.mode === "team" || cell.isMatchDay || cell.groups) continue
                  const templateItemId = getTemplateItemId(DEFAULT_TEMPLATE, dayOffset, period.index)
                  next.set(key, {
                    ...cell,
                    groups: backendGroups.map(group => ({ ...group, training_item_id: templateItemId })),
                  })
                }
              }
              return next
            })
          }
        }
      } catch (cause) {
        if (!cancelled) setError(cause instanceof Error ? cause.message : '读取训练计划失败')
      } finally {
        if (!cancelled) setLoading(false)
      }
    }

    fetchData()
    return () => {
      cancelled = true
    }
  }, [teamId,seasonId,currentDay,weekLength,retries])

  const selectedSlot = selectedCell ? PERIODS[selectedCell.periodIndex] : null
  const selectedCellData = selectedCell && selectedSlot ? getCell(selectedCell.dayOffset, selectedSlot.key) : undefined
  const selectedLocked = selectedCell ? getSlotLocked(selectedCell.dayOffset, selectedCell.periodIndex) : false
  const selectedGroupId = useMemo(() => {
    if (!selectedCell || !selectedCellData?.groups?.length) return null
    const key = `${selectedCell.dayOffset}-${selectedCell.periodIndex}`
    return slotGroupSelection.get(key) || selectedCellData.groups[0]?.group_id || null
  }, [selectedCell, selectedCellData, slotGroupSelection])

  const activeGroup = useMemo(() => {
    if (!selectedCellData?.groups?.length) return null
    return selectedCellData.groups.find(group => group.group_id === selectedGroupId) || selectedCellData.groups[0] || null
  }, [selectedCellData, selectedGroupId])
  const focusedTrainingItem = selectedCellData?.mode === 'team'
    ? getItemById(selectedCellData.training_item_id)
    : getItemById(activeGroup?.training_item_id || null)

  const categories = useMemo(() => {
    const seen = new Set(items.map(item => item.category))
    return ['all', ...Array.from(seen)]
  }, [items])

  // visibleItems 已迁移至 TrainingPickerModal 内部管理

  const stats = useMemo(() => {
    let planned = 0
    let modified = 0
    let matchSlots = 0
    for (let dayOffset = 0; dayOffset < weekLength; dayOffset++) {
      for (const period of PERIODS) {
        const cell = getCell(dayOffset, period.key)
        if (!cell) continue
        if (cell.isMatchDay) {
          matchSlots += 1
        } else if (cell.mode === 'team' ? cell.training_item_id : cell.groups?.some(group => group.training_item_id)) {
          planned += 1
        }
        if (cell.isUserModified) modified += 1
      }
    }
    return { planned, modified, matchSlots }
  }, [getCell])

  const conflictsMap = useMemo(() => {
    const map = new Map<string, TrainingConflict[]>()
    for (let dayOffset = 0; dayOffset < weekLength; dayOffset++) {
      for (let periodIndex = 0; periodIndex < PERIODS.length; periodIndex++) {
        const slot = PERIODS[periodIndex]
        const cell = getCell(dayOffset, slot.key)
        const list = checkSlotConflicts(dayOffset, periodIndex, cell, matchDays, fatigue, items, startDay, getCell)
        if (list.length) map.set(`${dayOffset}-${periodIndex}`, list)
      }
    }
    return map
  }, [getCell, matchDays, fatigue, items, startDay])

  // dailyOverloadDays 已移除（UI 中不再显示过载标记）

  const switchMode = useCallback(async (newMode: TrainingMode) => {
    if (newMode === globalMode || !teamId) return
    if (hasUserChanges && !confirm('切换分组方式会重新整理当前训练计划，未保存的手动微调可能失效。确定继续吗？')) return

    if (switching || saving || stale) return
    const selectMode = () => {
      setGlobalMode(newMode)
      setSlotGroupSelection(new Map())
      setHasUserChanges(true)
      setSaveMsg('')
    }

    if (newMode === 'team') {
      selectMode()
      setGroupConfig(null)
      setLocalPlan(prev => {
        const next = new Map(prev)
        for (let dayOffset = 0; dayOffset < weekLength; dayOffset++) {
          for (const period of PERIODS) {
            if (getSlotLocked(dayOffset, period.index)) continue
            const key = getCellKey(dayOffset, period.key)
            const cell = next.get(key)
            if (!cell || cell.isMatchDay) continue
            next.set(key, {
              ...cell,
              mode: 'team',
              training_item_id: cell.groups?.find(group => group.training_item_id)?.training_item_id || cell.training_item_id || getTemplateItemId(activeTemplate, dayOffset, period.index),
              groups: null,
              isUserModified: true,
            })
          }
        }
        return next
      })
      return
    }

    setSwitching(true)
    const autoGroupRes = await api.autoGroupPlayers(teamId, newMode).catch(()=>null)
    setSwitching(false)
    if (!autoGroupRes?.success || !autoGroupRes.data?.groups?.length) {
      setSaveMsg('无法生成分组，原计划已保留')
      return
    }
    selectMode()
    const backendGroups = autoGroupRes.data.groups.map(group => ({
      group_id: group.group_id,
      name: group.name,
      player_ids: group.player_ids,
      training_item_id: null as string | null,
    }))
    setGroupConfig(backendGroups)
    setLocalPlan(prev => {
      const next = new Map(prev)
      for (let dayOffset = 0; dayOffset < weekLength; dayOffset++) {
        for (const period of PERIODS) {
          if (getSlotLocked(dayOffset, period.index)) continue
          const key = getCellKey(dayOffset, period.key)
          const cell = next.get(key)
          if (!cell || cell.isMatchDay) continue
          const itemId = cell.training_item_id || getTemplateItemId(activeTemplate, dayOffset, period.index)
          next.set(key, {
            ...cell,
            mode: newMode,
            training_item_id: null,
            groups: backendGroups.map(group => ({ ...group, training_item_id: itemId })),
            isUserModified: true,
          })
        }
      }
      return next
    })
  }, [activeTemplate, getCellKey, getSlotLocked, globalMode, hasUserChanges, teamId, weekLength, saving, switching, stale])

  const applyTrainingItemToSlot = useCallback((trainingId: string, dayOffset: number, periodKey: string, groupId?: string | null) => {
    const periodIndex = PERIOD_KEY_INDEX[periodKey]
    if (getSlotLocked(dayOffset, periodIndex)) return false
    const key = getCellKey(dayOffset, periodKey)
    const cell = localPlan.get(key)
    if (!cell || cell.isMatchDay) return false

    const next = new Map(localPlan)
    if (cell.mode === 'team') {
      next.set(key, { ...cell, training_item_id: trainingId, isAutoSuggested: false, isUserModified: true })
    } else {
      const targetGroupId = groupId || cell.groups?.[0]?.group_id
      if (!targetGroupId || !cell.groups) return false
      next.set(key, {
        ...cell,
        groups: cell.groups.map(group => group.group_id === targetGroupId ? { ...group, training_item_id: trainingId } : group),
        isAutoSuggested: false,
        isUserModified: true,
      })
    }
    setLocalPlan(next)
    setHasUserChanges(true)
    return true
  }, [getCellKey, getSlotLocked, localPlan])

  const applyTrainingItem = useCallback((trainingId: string) => {
    if (!selectedCell || !selectedSlot) return
    applyTrainingItemToSlot(trainingId, selectedCell.dayOffset, selectedSlot.key, selectedGroupId)
  }, [applyTrainingItemToSlot, selectedCell, selectedGroupId, selectedSlot])

  const handleSlotClick = useCallback((dayOffset: number, periodIndex: number) => {
    if (brushItemId) {
      const period = PERIODS[periodIndex]
      const didApply = applyTrainingItemToSlot(brushItemId, dayOffset, period.key)
      if (didApply) return
    }
    setSelectedCell({ dayOffset, periodIndex })
    if (window.matchMedia('(max-width:850px)').matches) {
      if (selectedCell?.dayOffset === dayOffset && selectedCell.periodIndex === periodIndex) {
        setPickerMode('replace')
        setIsPickerOpen(true)
      } else document.querySelector('.training-library')?.scrollIntoView({block:'center'})
    }
    const cell = getCell(dayOffset, PERIODS[periodIndex].key)
    const firstGroup = cell?.groups?.[0]?.group_id || null
    if (firstGroup) {
      setSlotGroupSelection(prev => {
        const next = new Map(prev)
        next.set(`${dayOffset}-${periodIndex}`, firstGroup)
        return next
      })
    }
  }, [brushItemId, applyTrainingItemToSlot, getCell, selectedCell])

  const clearSelectedCell = useCallback(() => {
    if (!selectedCell || !selectedSlot) return
    if (getSlotLocked(selectedCell.dayOffset, selectedCell.periodIndex)) return
    const key = getCellKey(selectedCell.dayOffset, selectedSlot.key)
    const cell = localPlan.get(key)
    if (!cell || cell.isMatchDay) return
    const next = new Map(localPlan)
    next.set(key, cell.mode === 'team'
      ? { ...cell, training_item_id: null, isAutoSuggested: false, isUserModified: true }
      : { ...cell, groups: cell.groups?.map(group => ({ ...group, training_item_id: null })) || null, isAutoSuggested: false, isUserModified: true })
    setLocalPlan(next)
    setHasUserChanges(true)
  }, [getCellKey, getSlotLocked, localPlan, selectedCell, selectedSlot])

  const applyTemplate = useCallback((template: TrainingTemplateDetail, force = false) => {
    setActiveTemplate(template)
    setLocalPlan(prev => {
      const next = new Map(prev)
      for (let dayOffset = 0; dayOffset < weekLength; dayOffset++) {
        for (const period of PERIODS) {
          if (getSlotLocked(dayOffset, period.index)) continue
          const key = getCellKey(dayOffset, period.key)
          const cell = next.get(key)
          if (!cell || cell.isMatchDay || (!force && cell.isUserModified)) continue
          const itemId = getTemplateItemId(template, dayOffset, period.index)
          next.set(key, cell.mode === 'team'
            ? { ...cell, training_item_id: itemId, isAutoSuggested: true, isUserModified: false }
            : { ...cell, groups: (cell.groups || groupConfig || []).map(group => ({ ...group, training_item_id: itemId })), isAutoSuggested: true, isUserModified: false })
        }
      }
      return next
    })
    setHasUserChanges(true)
  }, [getCellKey, getSlotLocked, groupConfig])

  const savePlan = async () => {
    if (!teamId || !seasonId || saving || switching || stale) return
    setSaving(true)
    setSaveMsg('')
    try {
      const saveItems: Array<{
        season_day: number
        slot: string
        mode: string
        training_item_id?: string
        groups?: Array<{ group_id: string; name: string; player_ids: string[]; training_item_id: string }>
      }> = []

      for (let dayOffset = 0; dayOffset < weekLength; dayOffset++) {
        for (const period of PERIODS) {
          if (getSlotLocked(dayOffset, period.index)) continue
          const cell = getCell(dayOffset, period.key)
          if (!cell || cell.isMatchDay) continue
          const base = { season_day: startDay + dayOffset, slot: period.key, mode: cell.mode }
          if (cell.mode === 'team') {
            saveItems.push(cell.training_item_id ? { ...base, training_item_id: cell.training_item_id } : base)
          } else {
            const groups = (cell.groups || [])
              .filter(group => group.training_item_id)
              .map(group => ({
                group_id: group.group_id,
                name: group.name,
                player_ids: group.player_ids,
                training_item_id: group.training_item_id!,
              }))
            saveItems.push(groups.length ? { ...base, groups } : base)
          }
        }
      }

      if (!saveItems.length) { setSaveMsg('没有可保存的时段'); return }
      const res = await api.saveTeamTrainingPlan(teamId, seasonId, saveItems)
      if (res.success && (!Array.isArray(res.data) || res.data.length !== saveItems.length))
        throw new Error('赛程或训练安排发生变化，请刷新核对后再保存')
      if (res.success) {
        setSaveMsg('保存成功')
        setHasUserChanges(false)
        setLocalPlan(prev => {
          const next = new Map(prev)
          for (const [key, cell] of next) next.set(key, { ...cell, isAutoSuggested: false, isUserModified: false })
          return next
        })
      } else {
        setSaveMsg(res.message || '保存失败')
      }
    } catch (cause) {
      setSaveMsg(cause instanceof Error ? cause.message : '保存失败')
    } finally {
      setSaving(false)
      window.setTimeout(() => setSaveMsg(msg=>msg === '保存成功' ? '' : msg), 2500)
    }
  }

  if (loading || syncing) return <div className="ls-state" role="status">正在读取训练计划…</div>
  if (error || timeError || stale) return <div className="ls-panel ls-state" role="alert">
    {stale ? '游戏日期已改变，请重新载入今天的训练计划。' : error || timeError}
    <button className="ls-button" onClick={()=>stale ? window.location.reload() : setRetries(v=>v+1)}>重新载入</button>
  </div>
  return (
    <div className="training-console-page">
      <h1 className="sr-only">训练场</h1>
      <SegmentedTabs />
      <div className="plan-controls"><section className="training-mode-panel" aria-label="训练方式">
        {(['team', 'groups_2', 'groups_3'] as TrainingMode[]).map(mode => {
          const config = MODE_LABELS[mode]
          return (
            <button
              key={mode}
              aria-pressed={globalMode===mode} disabled={switching || saving} title={config.detail} onClick={() => switchMode(mode)}
              className={`training-mode-card ${globalMode === mode ? 'is-active' : ''}`}
            >
              <strong>{config.label}</strong>

            </button>
          )
        })}
      </section>

      <div className="plan-actions">
        {globalMode !== 'team' && (
          <button onClick={() => setIsGroupEditorOpen(true)} className="training-ghost-btn">
            调整分组
          </button>
        )}
        <button onClick={() => applyTemplate(activeTemplate, true)} className="training-ghost-btn">
          重置模板
        </button>
        <button onClick={savePlan} disabled={saving || switching} className="training-save-btn">
          {saving ? '保存中…' : hasUserChanges ? '保存修改' : '保存计划'}
        </button>
      </div>
      </div>
      {saveMsg && <div className={saveMsg.includes('成功') ? 'text-mint' : 'text-alarm'} role="status">{saveMsg}</div>}
      <div className="training-workbench">
        <section className="training-board">
          <div className="training-week-grid">
            <div className="training-week-head">
              <div>日期</div>{PERIODS.map(p=><div key={p.key}>{p.label}</div>)}
            </div>
            {Array.from({ length: weekLength }, (_,dayOffset)=>{
              const seasonDay=startDay+dayOffset
              return <div key={seasonDay} className="training-day-row">
                <div className="training-day-header" data-today={isToday(dayOffset)}>
                  <strong>{isToday(dayOffset) ? '今天' : DAYS[(startWeekday+seasonDay-1)%7]}</strong>
                  <span>第 {seasonDay} 天</span>
                </div>
                {PERIODS.map((period,periodIndex)=>{
                  const matchInfo = matchDays.get(seasonDay)
                  const cell = getCell(dayOffset, period.key)
                  const selected = selectedCell?.dayOffset === dayOffset && selectedCell.periodIndex === periodIndex
                  const slotConflicts = conflictsMap.get(`${dayOffset}-${periodIndex}`) || []
                  const topConflict = slotConflicts[0]
                  const isBrushTarget = brushItemId && !cell?.isMatchDay
                  const locked = getSlotLocked(dayOffset, periodIndex)
                  return (
                    <button
                      key={`${seasonDay}-${period.key}`}
                      disabled={cell?.isMatchDay || locked || saving || switching}
                      aria-pressed={selected} aria-label={'第'+seasonDay+'天'+period.label+' '+(cell?.isMatchDay ? '比赛 '+matchInfo?.opponentName : getItemById(cell?.training_item_id||null)?.name || '训练分组')}
                      onClick={() => handleSlotClick(dayOffset, periodIndex)}
                      title={locked ? '该时段已开始或进行中，不能修改' : topConflict?.message || undefined}
                      className={`training-slot-block ${selected ? 'is-selected' : ''} ${cell?.isMatchDay ? 'is-match' : ''} ${cell?.isUserModified ? 'is-edited' : ''} ${isBrushTarget ? 'is-brush-preview' : ''} ${locked ? 'is-locked' : ''}`}
                    >
                      {topConflict && !locked && (
                        <div className={`slot-warning ${topConflict.level}`}>
                          {topConflict.level === 'error' ? '!' : '▲'}
                        </div>
                      )}
                      {cell?.isMatchDay ? (
                        <MatchBlock match={matchInfo} />
                      ) : cell?.mode === 'team' ? (
                        <TeamBlock cell={cell} getItemById={getItemById} />
                      ) : cell ? (
                        <GroupBlock cell={cell} getItemById={getItemById} />
                      ) : (
                        <span className="slot-empty">未安排</span>
                      )}
                    </button>
                  )
                })}
              </div>
            })}
          </div>
          <p className="training-note">带省略号的是模板建议。保存后按表执行，比赛占用晚间时段。</p>
        </section>

        <aside className="training-library">
          <section className="training-editor-panel">
            {selectedCell && <h2>第 {currentDay+selectedCell.dayOffset} 天 · {selectedSlot?.label}</h2>}
            {selectedCellData?.isMatchDay ? (
              <div className="training-match-lock">
                <strong>比赛日程已锁定</strong>
                <span>比赛时段由赛程决定，不能修改训练内容。</span>
              </div>
            ) : selectedLocked ? (
              <div className="training-match-lock">
                <strong>该时段已锁定</strong>
                <span>当前时间已开始或正在进行中，不能修改训练内容。</span>
              </div>
            ) : (
              <>
                {selectedCellData?.mode !== 'team' && selectedCellData?.groups && (
                  <div className="training-group-tabs">
                    {selectedCellData.groups.map(group => (
                      <button
                        key={group.group_id}
                        onClick={() => {
                          if (!selectedCell) return
                          const key = `${selectedCell.dayOffset}-${selectedCell.periodIndex}`
                          setSlotGroupSelection(prev => {
                            const next = new Map(prev)
                            next.set(key, group.group_id)
                            return next
                          })
                        }}
                        className={selectedGroupId === group.group_id ? 'is-active' : ''}
                        title={`${group.name} · ${group.player_ids.length}人`}
                      >
                        {group.name}
                      </button>
                    ))}
                  </div>
                )}

                <button
                  onClick={() => {
                    if (!selectedCellData || selectedCellData.isMatchDay) return
                    setPickerMode('replace')
                    setIsPickerOpen(true)
                  }}
                  className={`training-focus-card tone-${focusedTrainingItem ? getCategoryTone(focusedTrainingItem.category) : 'neutral'}`}
                  style={{ width: '100%', cursor: selectedCellData && !selectedCellData.isMatchDay ? 'pointer' : 'default' }}
                  disabled={!selectedCellData || selectedCellData.isMatchDay}
                  title={selectedCellData && !selectedCellData.isMatchDay ? '点击更换训练' : undefined}
                >
                  {focusedTrainingItem ? (
                    <>
                      <div className="training-focus-head">
                        <div>
                          <strong>{focusedTrainingItem.name}</strong>
                          <span>{getCategoryLabel(focusedTrainingItem.category)} · 强度 {INTENSITY_LABELS[focusedTrainingItem.intensity] || focusedTrainingItem.intensity}</span>
                        </div>
                        <em>{selectedCellData?.mode === 'team' ? '全队' : activeGroup?.name || '分组'}</em>
                      </div>
                      <p>{getTrainingEffectDesc(focusedTrainingItem)}</p>
                      <div className="training-focus-bars">
                        {getTopAttributes(focusedTrainingItem, 5).map(attr => (
                          <div key={attr.label}>
                            <span>{attr.label}</span>
                            <i><b style={{ width: `${Math.min(100, attr.weight * 100)}%` }} /></i>
                          </div>
                        ))}
                      </div>
                      <div style={{ marginTop: 8, color: 'var(--tr-accent)', fontSize: 12, fontWeight: 700 }}>更换课程</div>
                    </>
                  ) : (
                    <div className="training-empty-focus">
                      <strong>未安排训练</strong>
                      <span>点击此处从训练库中选择项目。</span>
                    </div>
                  )}
                </button>

              </>
            )}
          </section>

          <div style={{ display: 'flex', gap: 8 }}>
            <button
              onClick={() => {
                if (brushItemId) {
                  setBrushItemId(null)
                } else {
                  setPickerMode('brush')
                  setIsPickerOpen(true)
                }
              }}
              className={`training-ghost-btn ${brushItemId ? 'is-active' : ''}`}
              style={brushItemId ? { borderColor: 'var(--tr-accent)', color: 'var(--tr-accent)', flex: 1, padding: '7px 8px', fontSize: 12 } : { flex: 1, padding: '7px 8px', fontSize: 12 }}
              title={brushItemId ? '点击取消画笔' : '选择训练后批量填入格子'}
            >
              {brushItemId ? `画笔: ${items.find(i => i.id === brushItemId)?.name?.slice(0, 8) || ''}` : '画笔'}
            </button>
            {selectedCellData && !selectedCellData.isMatchDay && (
              <button onClick={clearSelectedCell} className="training-ghost-btn" style={{ flex: 1, padding: '7px 8px', fontSize: 12 }}>
                清空
              </button>
            )}
          </div>
        </aside>
      </div>

      {/* 球员负荷横向条 */}
      <section className="training-fatigue-strip">
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 10, color: 'var(--tr-accent)' }}>
          <h3 style={{ fontSize: 14, fontWeight: 700, margin: 0 }}>球员负荷</h3>
        </div>
        {fatigue.length === 0 ? (
          <p style={{ color: 'var(--tr-muted)', fontSize: 12, fontWeight: 600 }}>暂无疲劳数据。</p>
        ) : (
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(160px, 1fr))', gap: 8 }}>
            {fatigue.map(player => (
              <div
                key={player.player_id}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 8,
                  padding: '6px 10px',
                  background: 'var(--tr-panel)',
                  border: '1px solid var(--tr-border)',
                }}
              >
                <span style={{ color: 'var(--tr-text)', fontSize: 12, fontWeight: 600, flex: 1, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                  {player.player_name}
                </span>
                <FatigueStatus fatigue={player.fatigue} size={18} />
              </div>
            ))}
          </div>
        )}
      </section>

      <TrainingPickerModal
        isOpen={isPickerOpen}
        onClose={() => setIsPickerOpen(false)}
        items={items}
        categories={categories}
        onSelect={(itemId: string) => {
          if (pickerMode === 'brush') {
            setBrushItemId(itemId)
          } else {
            applyTrainingItem(itemId)
          }
          setIsPickerOpen(false)
        }}
        cellMode={selectedCellData?.mode}
        activeGroupName={activeGroup?.name}
        fatigue={fatigue}
      />

      <GroupEditorModal
        isOpen={isGroupEditorOpen}
        onClose={() => setIsGroupEditorOpen(false)}
        groups={groupConfig}
        fatigue={fatigue}
        mode={globalMode}
        onSave={(newGroups: PlanGroup[]) => {
          setGroupConfig(newGroups)
          setHasUserChanges(true)
          // 同步更新所有已有 plan 中的 groups
          setLocalPlan(prev => {
            const next = new Map(prev)
            for (const [key, cell] of next) {
              if (cell.isMatchDay || cell.mode === 'team') continue
              const [dayStr, slotKey] = key.split('-')
              const seasonDay = parseInt(dayStr, 10)
              const pIndex = PERIOD_KEY_INDEX[slotKey]
              if (getSlotLocked(seasonDay - currentDay, pIndex)) continue
              const templateItemId = cell.groups?.find(g => g.training_item_id)?.training_item_id || cell.training_item_id
              next.set(key, {
                ...cell,
                groups: newGroups.map(g => ({
                  ...g,
                  training_item_id: cell.groups?.find(cg => cg.group_id === g.group_id)?.training_item_id || templateItemId || null,
                })),
                isUserModified: true,
              })
            }
            return next
          })
        }}
      />

      {hasUserChanges && (
        <div className="training-unsaved-bar">
          <span>已修改 {stats.modified} 个时段，尚未保存</span>
          <button className="btn-primary" onClick={savePlan} disabled={saving}>
            {saving ? '保存中…' : '保存修改'}
          </button>
          <button
            className="btn-secondary"
            onClick={() => {
              if (confirm('放弃所有未保存的修改？')) {
                window.location.reload()
              }
            }}
          >
            放弃更改
          </button>
        </div>
      )}
    </div>
  )
}

function MatchBlock({ match }: { match?: MatchDayInfo }) {
  return (
    <div className="training-match-block">
      <strong>{match?.isHome ? "主场" : "客场"}</strong>
      <span>{match?.opponentName || '赛程已确定'}</span>
    </div>
  )
}

function TeamBlock({ cell, getItemById }: { cell: PlanSlotData; getItemById: (id: string | null) => TrainingItem | null }) {
  const item = getItemById(cell.training_item_id)
  if (!item) return <span className="slot-empty">未安排</span>
  return <TrainingBlock item={item} auto={cell.isAutoSuggested} edited={cell.isUserModified} />
}

function GroupBlock({ cell, getItemById }: { cell: PlanSlotData; getItemById: (id: string | null) => TrainingItem | null }) {
  if (!cell.groups?.length) return <span className="slot-empty">未分组</span>
  if (cell.groups.every(g=>g.training_item_id === cell.groups?.[0]?.training_item_id))
    return <TeamBlock cell={{...cell,training_item_id:cell.groups[0].training_item_id}} getItemById={getItemById}/>
  return (
    <div className="training-group-block">
      {cell.groups.map(group => {
        const item = getItemById(group.training_item_id)
        return (
          <div key={group.group_id}>
            <strong>{group.name} · {item?.name || '未安排'}</strong>
          </div>
        )
      })}
      <div className="slot-markers">
        {cell.isAutoSuggested && <MoreHorizontal className="h-3 w-3" />}
        {cell.isUserModified && <i />}
      </div>
    </div>
  )
}

function TrainingBlock({ item, auto, edited }: { item: TrainingItem; auto: boolean; edited: boolean }) {
  return (
    <div className={`training-block-content tone-${getCategoryTone(item.category)}`}>
      <strong>{item.name}</strong>
      <div className="slot-markers">
        {auto && <MoreHorizontal className="h-3 w-3" />}
        {edited && <i />}
      </div>
    </div>
  )
}

// TrainingItemCard 已迁移至 TrainingPickerModal 内部渲染
