import type { TacticsSetup } from '../types/tactics'

export const tacticFields: Array<{
  key: keyof TacticsSetup
  label: string
  left: string
  right: string
  max: number
  group: '进攻组织' | '防守结构'
}> = [
  { key: 'passing_style', label: '传球倾向', left: '直塞', right: '短传', max: 4, group: '进攻组织' },
  { key: 'attack_width', label: '进攻宽度', left: '收窄', right: '拉边', max: 4, group: '进攻组织' },
  { key: 'attack_tempo', label: '进攻节奏', left: '控速', right: '快打', max: 4, group: '进攻组织' },
  { key: 'crossing_strategy', label: '传中策略', left: '少传', right: '频繁', max: 4, group: '进攻组织' },
  { key: 'shooting_mentality', label: '射门心态', left: '耐心', right: '果断', max: 4, group: '进攻组织' },
  { key: 'playmaker_focus', label: '核心组织', left: '自由', right: '集中', max: 4, group: '进攻组织' },
  { key: 'defensive_line_height', label: '防线高度', left: '低位', right: '压上', max: 4, group: '防守结构' },
  { key: 'pressing_intensity', label: '逼抢强度', left: '回收', right: '压迫', max: 4, group: '防守结构' },
  { key: 'defensive_compactness', label: '防线收缩', left: '展开', right: '密集', max: 2, group: '防守结构' },
  { key: 'marking_strategy', label: '盯防策略', left: '区域', right: '盯人', max: 2, group: '防守结构' },
  { key: 'offside_trap', label: '越位陷阱', left: '保守', right: '主动', max: 2, group: '防守结构' },
  { key: 'tackling_aggression', label: '对抗强度', left: '克制', right: '凶狠', max: 3, group: '防守结构' },
]
