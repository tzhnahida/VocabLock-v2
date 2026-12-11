import type { Lang } from './i18n'

/** Grammar shelf copy. Kept beside the screen so all three locales stay typed
 *  and the library can share the tab labels without a second translation path. */
export type GrammarStrings = {
  wordsTab: string
  grammarTab: string
  grammarCount: (n: number) => string
  search: string
  empty: string
  emptyHint: string
  generate: string
  generating: string
  generateQueued: string
  retry: string
  loadFailed: (e: string) => string
  generateFailed: (e: string) => string
  aiSource: string
  detail: {
    explanation: string
    example: string
    pattern: string
    usage: string
    formality: string
    mistakes: string
    related: string
    conjugation: string
    position: string
    empty: string
    play: string
    playing: string
  }
}

const zh: GrammarStrings = {
  wordsTab: '单词',
  grammarTab: '语法',
  grammarCount: (n) => n + ' 条',
  search: '搜索语法点、解释或例句',
  empty: '语法库还是空的',
  emptyHint: 'AI 会按当前学习阶段生成语法点；生成后这里会出现讲解、例句和句型。',
  generate: '生成语法点',
  generating: '正在生成语法点…',
  generateQueued: '已开始生成，完成后会自动刷新',
  retry: '重试',
  loadFailed: (e) => '加载语法失败：' + e,
  generateFailed: (e) => '生成失败：' + e,
  aiSource: 'AI 生成',
  detail: {
    explanation: '解释',
    example: '例句',
    pattern: '句型公式',
    usage: '使用要点',
    formality: '语体层级',
    mistakes: '常见错误',
    related: '关联语法',
    conjugation: '活用表',
    position: '句中位置',
    empty: '暂无内容',
    play: '朗读例句',
    playing: '播放中'
  }
}

const en: GrammarStrings = {
  wordsTab: 'Words',
  grammarTab: 'Grammar',
  grammarCount: (n) => n + (n === 1 ? ' point' : ' points'),
  search: 'Search grammar, explanations or examples',
  empty: 'No grammar yet',
  emptyHint: 'The AI generates grammar for your current stage; explanations, examples and patterns will appear here.',
  generate: 'Generate grammar',
  generating: 'Generating grammar…',
  generateQueued: 'Generation started — this list refreshes when it finishes',
  retry: 'Retry',
  loadFailed: (e) => 'Could not load grammar: ' + e,
  generateFailed: (e) => 'Generation failed: ' + e,
  aiSource: 'AI generated',
  detail: {
    explanation: 'Explanation',
    example: 'Example',
    pattern: 'Pattern',
    usage: 'Usage notes',
    formality: 'Register',
    mistakes: 'Common mistakes',
    related: 'Related grammar',
    conjugation: 'Conjugation',
    position: 'Sentence position',
    empty: 'Nothing here yet',
    play: 'Play example',
    playing: 'Playing'
  }
}

const ja: GrammarStrings = {
  wordsTab: '単語',
  grammarTab: '文法',
  grammarCount: (n) => n + ' 件',
  search: '文法・説明・例文を検索',
  empty: '文法ライブラリはまだ空です',
  emptyHint: '現在の学習段階に合わせて AI が文法を生成します。解説・例文・文型がここに表示されます。',
  generate: '文法を生成',
  generating: '文法を生成中…',
  generateQueued: '生成を開始しました。完了すると自動で更新されます',
  retry: '再試行',
  loadFailed: (e) => '文法の読み込みに失敗：' + e,
  generateFailed: (e) => '生成に失敗：' + e,
  aiSource: 'AI 生成',
  detail: {
    explanation: '解説',
    example: '例文',
    pattern: '文型',
    usage: '使い方',
    formality: '文体',
    mistakes: 'よくある間違い',
    related: '関連文法',
    conjugation: '活用表',
    position: '文中の位置',
    empty: 'まだ内容がありません',
    play: '例文を再生',
    playing: '再生中'
  }
}

const TABLES: Record<Lang, GrammarStrings> = { zh, en, ja }

export function grammarStrings(lang: Lang): GrammarStrings {
  return TABLES[lang] ?? zh
}
