import { useEffect, useMemo, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import WebRTCPlayer from '@/components/WebRTCPlayer'

const API_BASE = '/api/v1'

type Policy = {
  autoSwitch: boolean
  autoFailback: boolean
  retryScheduleSec: number[]
  maxRecoverySec: number
}

type WebRTCInfo = {
  whepUrl: string
  app?: string
  stream?: string
}

type Source = {
  id: string
  name: string
  inputUrl: string
  streamName: string
  priority: number
  status: string
  retryCount: number
  lastError?: string
  webrtc: WebRTCInfo
}

type Output = {
  id: string
  name: string
  activeSourceId: string
  status: string
  rtmpUrl: string
  preview: WebRTCInfo
}

type Session = {
  id: string
  name: string
  status: string
  policy: Policy
  sources: Source[]
  outputs: Output[]
}

type CreateSource = {
  name: string
  inputUrl: string
  streamName: string
  priority: number
}

type CreateOutput = {
  name: string
}

async function fetchSessions(): Promise<Session[]> {
  const res = await fetch(`${API_BASE}/switch-tests`)
  if (!res.ok) throw new Error('fetch sessions failed')
  return res.json()
}

async function createSession(payload: {
  name: string
  policy: Policy
  sources: CreateSource[]
  outputs: CreateOutput[]
}): Promise<Session> {
  const res = await fetch(`${API_BASE}/switch-tests`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload)
  })
  if (!res.ok) throw new Error('create session failed')
  return res.json()
}

async function switchOutput(sessionId: string, outputId: string, sourceId: string) {
  const res = await fetch(`${API_BASE}/switch-tests/${sessionId}/switch`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ outputId, sourceId, reason: 'manual' })
  })
  if (!res.ok) throw new Error('switch failed')
}

async function updateSourceStatus(sessionId: string, sourceId: string, status: string) {
  const res = await fetch(`${API_BASE}/switch-tests/${sessionId}/sources/${sourceId}/status`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status })
  })
  if (!res.ok) throw new Error('update status failed')
}

function statusVariant(status: string) {
  if (status === 'up' || status === 'active') return 'success'
  if (status === 'recovering') return 'warning'
  if (status === 'down' || status === 'failed') return 'danger'
  return 'muted'
}

export default function App() {
  const [sessions, setSessions] = useState<Session[]>([])
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const [newName, setNewName] = useState('Switch Demo')
  const [newSources, setNewSources] = useState<CreateSource[]>([
    { name: 'src1', inputUrl: 'rtmp://localhost/live/src1', streamName: 'src1', priority: 1 },
    { name: 'src2', inputUrl: 'rtmp://localhost/live/src2', streamName: 'src2', priority: 2 }
  ])
  const [newOutputs, setNewOutputs] = useState<CreateOutput[]>([
    { name: 'Output-1' },
    { name: 'Output-2' }
  ])

  const policy: Policy = useMemo(
    () => ({
      autoSwitch: true,
      autoFailback: true,
      retryScheduleSec: [10, 20, 40],
      maxRecoverySec: 60
    }),
    []
  )

  useEffect(() => {
    setLoading(true)
    fetchSessions()
      .then((data) => {
        setSessions(data)
        if (!selectedId && data[0]) setSelectedId(data[0].id)
      })
      .catch((err) => setError(err.message))
      .finally(() => setLoading(false))
  }, [])

  useEffect(() => {
    const wsProto = window.location.protocol === 'https:' ? 'wss' : 'ws'
    const ws = new WebSocket(`${wsProto}://${window.location.host}/ws/switch-tests`)
    ws.onmessage = () => {
      fetchSessions()
        .then((data) => {
          setSessions(data)
          if (selectedId && !data.find((s) => s.id === selectedId)) {
            setSelectedId(data[0]?.id ?? null)
          }
        })
        .catch(() => {})
    }
    return () => ws.close()
  }, [selectedId])

  async function handleCreate() {
    setLoading(true)
    setError(null)
    try {
      const session = await createSession({
        name: newName,
        policy,
        sources: newSources,
        outputs: newOutputs
      })
      const data = await fetchSessions()
      setSessions(data)
      setSelectedId(session.id)
    } catch (err: any) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }

  const selected = sessions.find((s) => s.id === selectedId) || sessions[0]

  return (
    <div className="min-h-screen px-8 py-8 text-white">
      <header className="mb-6 flex flex-col gap-4">
        <div className="flex items-center justify-between">
          <div>
            <h1 className="font-display text-3xl">Switch Demo</h1>
            <p className="text-white/60">FFmpeg streamselect + FIFO fanout + SRS WebRTC</p>
          </div>
          <Badge variant={selected ? 'success' : 'muted'}>{selected ? 'ACTIVE' : 'NO SESSION'}</Badge>
        </div>
      </header>

      <div className="grid gap-6 lg:grid-cols-[360px_1fr]">
        <Card>
          <CardHeader>
            <CardTitle>创建测试会话</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <div>
              <label className="text-xs text-white/60">名称</label>
              <Input value={newName} onChange={(e) => setNewName(e.target.value)} />
            </div>

            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <span className="text-xs text-white/60">信源</span>
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() =>
                    setNewSources((prev) => [
                      ...prev,
                      { name: `src${prev.length + 1}`, inputUrl: '', streamName: '', priority: prev.length + 1 }
                    ])
                  }
                >
                  Add
                </Button>
              </div>
              {newSources.map((src, idx) => (
                <div key={idx} className="grid grid-cols-4 gap-2">
                  <Input
                    placeholder="name"
                    value={src.name}
                    onChange={(e) => {
                      const val = e.target.value
                      setNewSources((prev) => prev.map((s, i) => (i === idx ? { ...s, name: val } : s)))
                    }}
                  />
                  <Input
                    placeholder="inputUrl"
                    value={src.inputUrl}
                    onChange={(e) => {
                      const val = e.target.value
                      setNewSources((prev) => prev.map((s, i) => (i === idx ? { ...s, inputUrl: val } : s)))
                    }}
                  />
                  <Input
                    placeholder="streamName"
                    value={src.streamName}
                    onChange={(e) => {
                      const val = e.target.value
                      setNewSources((prev) => prev.map((s, i) => (i === idx ? { ...s, streamName: val } : s)))
                    }}
                  />
                  <Input
                    placeholder="priority"
                    value={src.priority}
                    onChange={(e) => {
                      const val = Number(e.target.value)
                      setNewSources((prev) => prev.map((s, i) => (i === idx ? { ...s, priority: val } : s)))
                    }}
                  />
                </div>
              ))}
            </div>

            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <span className="text-xs text-white/60">输出</span>
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => setNewOutputs((prev) => [...prev, { name: `Output-${prev.length + 1}` }])}
                >
                  Add
                </Button>
              </div>
              {newOutputs.map((out, idx) => (
                <div key={idx} className="grid grid-cols-[1fr_auto] gap-2">
                  <Input
                    placeholder="output name"
                    value={out.name}
                    onChange={(e) => {
                      const val = e.target.value
                      setNewOutputs((prev) => prev.map((o, i) => (i === idx ? { ...o, name: val } : o)))
                    }}
                  />
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => setNewOutputs((prev) => prev.filter((_, i) => i !== idx))}
                  >
                    Remove
                  </Button>
                </div>
              ))}
            </div>

            <Button className="w-full" onClick={handleCreate} disabled={loading}>
              {loading ? 'Creating...' : 'Create Session'}
            </Button>
            {error && <div className="text-sm text-danger">{error}</div>}

            <div className="mt-4 border-t border-white/10 pt-4">
              <h3 className="text-xs text-white/60">Sessions</h3>
              <div className="mt-2 space-y-2">
                {sessions.map((s) => (
                  <button
                    key={s.id}
                    onClick={() => setSelectedId(s.id)}
                    className={`w-full rounded-md border border-white/10 px-3 py-2 text-left text-sm ${
                      selectedId === s.id ? 'bg-white/10' : 'hover:bg-white/5'
                    }`}
                  >
                    <div className="flex items-center justify-between">
                      <span className="font-medium">{s.name || s.id}</span>
                      <Badge variant={statusVariant(s.status) as any}>{s.status}</Badge>
                    </div>
                    <div className="text-xs text-white/50">{s.id}</div>
                  </button>
                ))}
                {sessions.length === 0 && <div className="text-xs text-white/40">No sessions yet.</div>}
              </div>
            </div>
          </CardContent>
        </Card>

        <div className="space-y-6">
          {!selected && <Card>请选择或创建会话</Card>}
          {selected && (
            <>
              <Card>
                <CardHeader>
                  <CardTitle>Outputs</CardTitle>
                </CardHeader>
                <CardContent className="grid gap-4 lg:grid-cols-2">
                  {selected.outputs.map((out) => (
                    <div key={out.id} className="rounded-lg border border-white/10 p-3">
                      <div className="flex items-center justify-between mb-2">
                        <div>
                          <div className="text-sm font-medium">{out.name}</div>
                          <div className="text-xs text-white/50">{out.rtmpUrl}</div>
                        </div>
                        <Badge variant={statusVariant(out.status) as any}>{out.status}</Badge>
                      </div>
                      <WebRTCPlayer whepUrl={out.preview.whepUrl} label="Output" />
                      <div className="mt-3 space-y-2">
                        <div className="text-xs text-white/60">切换源</div>
                        <div className="flex flex-wrap gap-2">
                          {selected.sources.map((src) => (
                            <Button
                              key={src.id}
                              size="sm"
                              variant={src.id === out.activeSourceId ? 'default' : 'secondary'}
                              onClick={() => switchOutput(selected.id, out.id, src.id)}
                            >
                              {src.name}
                            </Button>
                          ))}
                        </div>
                        <div className="text-xs text-white/50">Active: {selected.sources.find((s) => s.id === out.activeSourceId)?.name}</div>
                      </div>
                    </div>
                  ))}
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardTitle>Sources</CardTitle>
                </CardHeader>
                <CardContent className="grid gap-4 lg:grid-cols-2">
                  {selected.sources.map((src) => (
                    <div key={src.id} className="rounded-lg border border-white/10 p-3">
                      <div className="flex items-center justify-between mb-2">
                        <div>
                          <div className="text-sm font-medium">{src.name}</div>
                          <div className="text-xs text-white/50">{src.inputUrl}</div>
                          <div className="text-xs text-white/40">priority {src.priority || '-'}</div>
                        </div>
                        <Badge variant={statusVariant(src.status) as any}>{src.status}</Badge>
                      </div>
                      <WebRTCPlayer whepUrl={src.webrtc.whepUrl} label="Source" />
                      <div className="mt-3 flex gap-2">
                        <Button size="sm" variant="secondary" onClick={() => updateSourceStatus(selected.id, src.id, 'down')}>
                          Mark Down
                        </Button>
                        <Button size="sm" variant="secondary" onClick={() => updateSourceStatus(selected.id, src.id, 'up')}>
                          Mark Up
                        </Button>
                      </div>
                    </div>
                  ))}
                </CardContent>
              </Card>
            </>
          )}
        </div>
      </div>
    </div>
  )
}
