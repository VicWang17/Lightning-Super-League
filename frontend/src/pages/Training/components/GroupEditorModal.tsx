import { useState, useMemo, useEffect } from 'react'
import { Dialog } from '@headlessui/react'
import { Cancel as X } from '../../../components/ui/pixel-icons'
import { FatigueStatus } from '../../../components/ui/FatigueStatus'
import type { PlanGroup, PlayerFatigueItem, TrainingMode } from '../../../types/training'

interface Props {
  isOpen: boolean
  onClose: () => void
  groups: PlanGroup[] | null
  fatigue: PlayerFatigueItem[]
  mode: TrainingMode
  onSave: (groups: PlanGroup[]) => void
}

export default function GroupEditorModal({ isOpen, onClose, groups, fatigue, mode, onSave }: Props) {
  const [localGroups, setLocalGroups] = useState<PlanGroup[]>([])

  useEffect(() => {
    if (isOpen && groups && groups.length > 0) {
      setLocalGroups(groups.map(g => ({ ...g, player_ids: [...g.player_ids] })))
    } else if (isOpen) {
      setLocalGroups([])
    }
  }, [isOpen, groups])

  const playerMap = useMemo(() => {
    const map = new Map<string, PlayerFatigueItem>()
    for (const p of fatigue) map.set(p.player_id, p)
    return map
  }, [fatigue])

  const allPlayerIds = useMemo(() => {
    const set = new Set<string>()
    for (const g of localGroups) {
      for (const pid of g.player_ids) set.add(pid)
    }
    return Array.from(set)
  }, [localGroups])

  const findPlayerGroup = (playerId: string) => {
    return localGroups.find(g => g.player_ids.includes(playerId)) || null
  }

  const movePlayer = (playerId: string, fromGroupId: string | null, toGroupId: string) => {
    setLocalGroups(prev => {
      const next = prev.map(g => ({ ...g, player_ids: [...g.player_ids] }))
      if (fromGroupId) {
        const fromGroup = next.find(g => g.group_id === fromGroupId)
        if (fromGroup) {
          fromGroup.player_ids = fromGroup.player_ids.filter(pid => pid !== playerId)
        }
      }
      const toGroup = next.find(g => g.group_id === toGroupId)
      if (toGroup && !toGroup.player_ids.includes(playerId)) {
        toGroup.player_ids.push(playerId)
      }
      return next
    })
  }

  const removePlayer = (playerId: string, groupId: string) => {
    setLocalGroups(prev =>
      prev.map(g =>
        g.group_id === groupId
          ? { ...g, player_ids: g.player_ids.filter(pid => pid !== playerId) }
          : { ...g, player_ids: [...g.player_ids] }
      )
    )
  }

  const getAvailablePlayersForGroup = (groupId: string) => {
    const targetGroup = localGroups.find(g => g.group_id === groupId)
    const targetIds = new Set(targetGroup?.player_ids || [])
    return fatigue.filter(p => !targetIds.has(p.player_id))
  }

  const modeLabel = mode === 'groups_2' ? '双组训练' : mode === 'groups_3' ? '三组专项' : '全队统一'

  function fatigueLabel(fatigue: number) {
    if (fatigue <= 35) return '精神'
    if (fatigue <= 70) return '正常'
    return '疲劳'
  }

  if (!isOpen) return null

  return (
    <Dialog as="div" className="relative z-[90]" open={isOpen} onClose={onClose}>
      <div className="fixed inset-0 bg-night/80" style={{ zIndex: 50 }} />
      <div className="fixed inset-0 overflow-y-auto" style={{ zIndex: 50 }}>
        <div className="flex min-h-full items-center justify-center p-4">
          <Dialog.Panel className="ls-panel w-full max-w-3xl p-3 sm:p-5">
            <div style={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', marginBottom: 16 }}>
              <div>
                <Dialog.Title style={{ color: '#f1f6fb', fontSize: 18, fontWeight: 700, margin: 0 }}>
                  调整分组 · {modeLabel}
                </Dialog.Title>
                <Dialog.Description style={{ color: '#a8bdd2', fontSize: 13, marginTop: 4 }}>
                  分配球员后，还需在周计划中保存修改。
                </Dialog.Description>
              </div>
              <button
                onClick={onClose}
                style={{ background: 'none', border: 'none', color: '#a8bdd2', cursor: 'pointer', padding: 4 }}
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {localGroups.length === 0 ? (
              <div style={{ color: '#a8bdd2', textAlign: 'center', padding: 40, fontSize: 14 }}>
                暂无分组数据，请先切换分组模式
              </div>
            ) : (
              <>
                <div className="training-groups">
                  {localGroups.map(group => {
                    const available = getAvailablePlayersForGroup(group.group_id)
                    return (
                      <div
                        key={group.group_id}
                        style={{
                          border: '1px solid var(--line)',
                          background: 'var(--tr-panel)',
                          padding: 12,
                          display: 'flex',
                          flexDirection: 'column',
                          gap: 8,
                          minHeight: 240,
                        }}
                      >
                        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                          <strong style={{ color: '#f1f6fb', fontSize: 15, fontWeight: 700 }}>
                            {group.name}
                          </strong>
                          <span style={{ color: '#a8bdd2', fontSize: 11, fontWeight: 650 }}>
                            {group.player_ids.length} 人
                          </span>
                        </div>

                        <div style={{ display: 'flex', flexDirection: 'column', gap: 6, flex: 1 }}>
                          {group.player_ids.map(pid => {
                            const p = playerMap.get(pid)
                            return (
                              <div
                                key={pid}
                                style={{
                                  display: 'flex',
                                  alignItems: 'center',
                                  justifyContent: 'space-between',
                                  gap: 8,
                                  padding: '6px 8px',
                                  background: 'var(--raised)',
                                  border: '1px solid rgba(31,95,67,0.15)',
                                }}
                              >
                                <div style={{ minWidth: 0, flex: 1 }}>
                                  <div style={{ color: '#f1f6fb', fontSize: 13, fontWeight: 600, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                                    {p?.player_name || pid.slice(0, 6)}
                                  </div>
                                  {p && (
                                    <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginTop: 2 }}>
                                      <FatigueStatus fatigue={p.fatigue} size={14} />
                                      {!p.can_high_intensity && (
                                        <span style={{ color: '#ff907f', fontSize: 10, fontWeight: 650 }}>
                                          不宜高强度
                                        </span>
                                      )}
                                    </div>
                                  )}
                                </div>
                                <button
                                  onClick={() => removePlayer(pid, group.group_id)}
                                  style={{ background: 'none', border: 'none', color: '#a8bdd2', cursor: 'pointer', padding: 2, flexShrink: 0 }}
                                  title="移出该组"
                                >
                                  <X className="h-3 w-3" />
                                </button>
                              </div>
                            )
                          })}

                          {group.player_ids.length === 0 && (
                            <div style={{ color: '#a8bdd2', fontSize: 12, fontWeight: 600, textAlign: 'center', padding: 16 }}>
                              暂无球员
                            </div>
                          )}
                        </div>

                        <div style={{ position: 'relative' }}>
                          <select
                            value=""
                            onChange={e => {
                              if (!e.target.value) return
                              const fromGroup = findPlayerGroup(e.target.value)
                              movePlayer(e.target.value, fromGroup?.group_id || null, group.group_id)
                              e.target.value = ''
                            }}
                            style={{
                              width: '100%',
                              border: '1px solid var(--line)',
                              background: 'var(--tr-panel)',
                              padding: '8px 10px',
                              color: '#f1f6fb',
                              fontSize: 12,
                              fontWeight: 700,
                              cursor: 'pointer',
                              outline: 'none',
                            }}
                          >
                            <option value="">＋ 添加球员到该组</option>
                            {available.map(p => (
                              <option key={p.player_id} value={p.player_id}>
                                {p.player_name}（{fatigueLabel(p.fatigue)}）
                              </option>
                            ))}
                          </select>
                        </div>
                      </div>
                    )
                  })}
                </div>

                {allPlayerIds.length > 0 && (
                  <div style={{ marginTop: 12, padding: 10, background: 'rgba(89,199,238,0.08)', border: '1px solid rgba(89,199,238,0.3)' }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 6, color: '#70dfbc', fontSize: 12, fontWeight: 700 }}>
                      已分配 {allPlayerIds.length} / {fatigue.length} 名球员
                    </div>
                  </div>
                )}
              </>
            )}

            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10, marginTop: 20, borderTop: '1px solid var(--line)', paddingTop: 16 }}>
              <button className="btn-secondary" onClick={onClose}>取消</button>
              <button className="btn-primary" onClick={() => {
                onSave(localGroups.filter(group=>group.player_ids.length>0))
                onClose()
              }}>应用分组</button>
            </div>
          </Dialog.Panel>
        </div>
      </div>
    </Dialog>
  )
}
