import { useEffect, useMemo, useRef, useState } from 'react'
import { expandGrammarPoints, loadGrammarPoints, type GrammarPoint } from '../api'
import { t, type Lang } from '../i18n'
import { grammarStrings } from '../grammarStrings'
import { audioObjectUrl, textAudio } from '../ttsApi'

type Props = {
  lang: Lang
  language: string
  online: boolean
  onTotal: (n: number) => void
}

function parseDetail(raw: string | null | undefined): Record<string, unknown> {
  if (!raw) return {}
  try {
    const parsed: unknown = JSON.parse(raw)
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? (parsed as Record<string, unknown>) : {}
  } catch {
    return {}
  }
}

function formatValue(value: unknown): string {
  if (value === null || value === undefined) return ''
  if (typeof value === 'string') return value
  if (typeof value === 'number' || typeof value === 'boolean') return String(value)
  if (Array.isArray(value)) {
    return value.map((item) => formatValue(item)).filter(Boolean).join('\n')
  }
  if (typeof value === 'object') {
    return Object.entries(value as Record<string, unknown>)
      .map(([key, item]) => key + ': ' + formatValue(item))
      .filter((line) => !line.endsWith(': '))
      .join('\n')
  }
  return String(value)
}

function errText(e: unknown): string {
  return e instanceof Error ? e.message : String(e)
}

export default function GrammarPanel({ lang, language, online, onTotal }: Props) {
  const s = grammarStrings(lang)
  const [points, setPoints] = useState<GrammarPoint[]>([])
  const [total, setTotal] = useState(0)
  const [query, setQuery] = useState('')
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [expanding, setExpanding] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const [playing, setPlaying] = useState(false)

  const autoTried = useRef(false)
  const pollBase = useRef(0)
  const audioRef = useRef<HTMLAudioElement | null>(null)
  const audioUrlRef = useRef<string>('')

  useEffect(() => {
    audioRef.current = null
    return () => {
      audioRef.current?.pause()
      if (audioUrlRef.current) URL.revokeObjectURL(audioUrlRef.current)
    }
  }, [])

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError('')
    loadGrammarPoints(language, 100)
      .then((res) => {
        if (cancelled) return
        const list = res.grammar_points ?? []
        setPoints(list)
        setTotal(res.total ?? list.length)
        onTotal(res.total ?? list.length)
        setLoading(false)
        setSelectedId((current) => current ?? list[0]?.id ?? null)
        if ((res.total ?? list.length) === 0 && online && !autoTried.current) {
          autoTried.current = true
          pollBase.current = 0
          void requestGeneration()
        }
      })
      .catch((e: unknown) => {
        if (cancelled) return
        setLoading(false)
        setError(s.loadFailed(errText(e)))
      })
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [language, reloadKey])

  useEffect(() => {
    if (!expanding) return
    let cancelled = false
    let tries = 0
    const timer = window.setInterval(() => {
      tries += 1
      loadGrammarPoints(language, 100)
        .then((res) => {
          if (cancelled) return
          const list = res.grammar_points ?? []
          setPoints(list)
          setTotal(res.total ?? list.length)
          onTotal(res.total ?? list.length)
          const grew = (res.total ?? list.length) > pollBase.current
          if (grew) {
            setExpanding(false)
            setNotice('')
            setSelectedId((current) => current ?? list[0]?.id ?? null)
          } else if (tries >= 24) {
            setExpanding(false)
            setNotice('')
          }
        })
        .catch(() => {
          if (!cancelled && tries >= 24) setExpanding(false)
        })
    }, 2500)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [expanding, language])

  async function requestGeneration() {
    if (!online || expanding) return
    setExpanding(true)
    setError('')
    setNotice('')
    try {
      const res = await expandGrammarPoints()
      setNotice(res.started ? s.generateQueued : s.generating)
      pollBase.current = total
    } catch (e: unknown) {
      setExpanding(false)
      setError(s.generateFailed(errText(e)))
    }
  }

  const rows = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return points
    return points.filter((gp) => {
      const detail = parseDetail(gp.detail)
      const hay = [
        gp.title,
        gp.explanation ?? '',
        gp.example ?? '',
        ...Object.values(detail).map((v) => formatValue(v))
      ]
        .join(' ')
        .toLowerCase()
      return hay.includes(q)
    })
  }, [points, query])

  const selected = rows.find((gp) => gp.id === selectedId) ?? rows[0] ?? null
  const detail = useMemo(() => parseDetail(selected?.detail), [selected])
  const explanation = selected?.explanation || formatValue(detail['explanation'])
  const example = selected?.example || formatValue(detail['example'])
  const pattern = formatValue(detail['pattern'])
  const usage = formatValue(detail['usage_notes'] ?? detail['usage'])
  const formality = formatValue(detail['formality_level'] ?? detail['formality'])
  const mistakes = formatValue(detail['common_mistakes'] ?? detail['mistakes'])
  const related = formatValue(detail['related_points'] ?? detail['related'])
  const conjugation = formatValue(detail['conjugation_table'] ?? detail['conjugation'])
  const position = formatValue(detail['sentence_position'] ?? detail['position'])

  async function playExample() {
    if (!example || playing) return
    setPlaying(true)
    try {
      const res = await textAudio(example)
      if (!res.url) throw new Error('no audio')
      const url = await audioObjectUrl(res.url)
      if (audioUrlRef.current) URL.revokeObjectURL(audioUrlRef.current)
      audioUrlRef.current = url
      audioRef.current?.pause()
      const audio = new Audio(url)
      audioRef.current = audio
      audio.onended = () => setPlaying(false)
      audio.onerror = () => setPlaying(false)
      await audio.play()
    } catch (e: unknown) {
      setPlaying(false)
      setNotice(s.loadFailed(errText(e)))
    }
  }

  function section(label: string, value: string) {
    if (!value) return null
    return (
      <div className="dsec" key={label}>
        <div className="dlabel">{label}</div>
        <div className="val gval">{value}</div>
      </div>
    )
  }

  return (
    <>
      <section className="card gcard">
        <div className="gtoolbar">
          <div className="search gsearch">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
              <circle cx="11" cy="11" r="7" />
              <path d="M20 20l-3.5-3.5" />
            </svg>
            <input value={query} onChange={(e) => setQuery(e.target.value)} placeholder={s.search} />
          </div>
          <span className="muted">{s.grammarCount(total)}</span>
          <div style={{ flex: 1 }} />
          <button className="btn ghost" onClick={() => void requestGeneration()} disabled={!online || expanding}>
            {expanding ? s.generating : s.generate}
          </button>
        </div>

        {notice ? <div className="gnotice">{notice}</div> : null}
        {error ? (
          <div className="gnotice err">
            {error}
            <button className="btn ghost" onClick={() => setReloadKey((n) => n + 1)}>
              {s.retry}
            </button>
          </div>
        ) : null}

        <div className="glist">
          {loading ? <div className="emptystate">{t(lang, 'lib.loading') || '…'}</div> : null}
          {!loading && rows.length === 0 ? (
            <div className="gempty">
              <div className="gemptyTitle">{s.empty}</div>
              <div className="muted">{s.emptyHint}</div>
              {online ? (
                <button className="btn" onClick={() => void requestGeneration()} disabled={expanding}>
                  {expanding ? s.generating : s.generate}
                </button>
              ) : null}
            </div>
          ) : null}
          {rows.map((gp) => (
            <button
              key={gp.id}
              className={'gitem' + (selected?.id === gp.id ? ' sel' : '')}
              onClick={() => setSelectedId(gp.id)}
            >
              <div className="gitemHead">
                <span className="gtitle">{gp.title}</span>
                {gp.source === 'ai_expansion' ? <span className="gai">{s.aiSource}</span> : null}
              </div>
              {gp.explanation ? <div className="gexp">{gp.explanation}</div> : null}
              {gp.example ? <div className="gex">{gp.example}</div> : null}
              {formatValue(parseDetail(gp.detail)['pattern']) ? (
                <div className="gpattern">{formatValue(parseDetail(gp.detail)['pattern'])}</div>
              ) : null}
            </button>
          ))}
        </div>
      </section>

      <aside className="card detail gdetail">
        {selected ? (
          <>
            <div className="dhead">
              <div>
                <div className="word">{selected.title}</div>
                <div className="phon">
                  {selected.language ?? language}
                  {selected.source === 'ai_expansion' ? ' · ' + s.aiSource : ''}
                </div>
              </div>
            </div>
            {explanation ? section(s.detail.explanation, explanation) : null}
            {pattern ? section(s.detail.pattern, pattern) : null}
            {example ? (
              <div className="dsec">
                <div className="dlabel gexampleLabel">
                  {s.detail.example}
                  <button className="btn ghost gplay" onClick={() => void playExample()} disabled={playing}>
                    {playing ? s.detail.playing : s.detail.play}
                  </button>
                </div>
                <div className="val gval gexample">{example}</div>
              </div>
            ) : null}
            {usage ? section(s.detail.usage, usage) : null}
            {formality ? section(s.detail.formality, formality) : null}
            {mistakes ? section(s.detail.mistakes, mistakes) : null}
            {related ? section(s.detail.related, related) : null}
            {conjugation ? section(s.detail.conjugation, conjugation) : null}
            {position ? section(s.detail.position, position) : null}
            {!explanation && !pattern && !example && !usage && !formality && !mistakes && !related && !conjugation && !position ? (
              <div className="muted">{s.detail.empty}</div>
            ) : null}
          </>
        ) : (
          <div className="emptystate">{s.empty}</div>
        )}
      </aside>
    </>
  )
}
