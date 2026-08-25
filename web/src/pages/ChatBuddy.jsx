import React, { useEffect, useRef, useState } from 'react'
import {
  Card, Button, Input, Space, Tag, List, message, Avatar,
  Dropdown, Spin, Empty, Select,
} from 'antd'
import {
  SendOutlined, MessageOutlined, PlusOutlined, DeleteOutlined,
  RobotOutlined, UserOutlined, MoreOutlined,
} from '@ant-design/icons'
import { get, post, del, patch } from '../api'

const SUGGESTIONS = [
  '帮我排查 c-ops-jumperserver 内存持续上涨的原因',
  '最近 24 小时有几次失败的发布？请总结',
  'K8s 集群有 Pending 的 Pod 吗？',
  '给一个针对 RocketMQ 集群的巡检脚本',
  '今天最严重的告警是什么？建议如何处置？',
]

function parseSSE(text) {
  // 解析一行行 "event: x\ndata: y\n\n"
  const events = []
  const lines = text.split('\n')
  let cur = {}
  for (const line of lines) {
    if (!line) {
      if (cur.event || cur.data) {
        events.push(cur)
        cur = {}
      }
      continue
    }
    if (line.startsWith('event:')) cur.event = line.slice(6).trim()
    else if (line.startsWith('data:')) cur.data = (cur.data || '') + line.slice(5).trim()
  }
  if (cur.event || cur.data) events.push(cur)
  return events
}

export default function ChatBuddy() {
  const [sessions, setSessions] = useState([])
  const [active, setActive] = useState(null)
  const [messages, setMessages] = useState([])
  const [input, setInput] = useState('')
  const [streaming, setStreaming] = useState(false)
  const [providers, setProviders] = useState([])
  const [currentProvider, setCurrentProvider] = useState(null)
  const [loading, setLoading] = useState(false)
  const messagesEndRef = useRef(null)

  async function loadSessions() {
    const list = await get('/chat/sessions')
    setSessions(list || [])
    if (list?.length && !active) setActive(list[0])
  }
  async function loadProviders() {
    const list = await get('/providers')
    const enabled = (list || []).filter(p => p.enabled)
    setProviders(enabled)
    const def = enabled.find(p => p.is_default) || enabled[0]
    if (def) setCurrentProvider(def)
  }
  useEffect(() => { loadSessions(); loadProviders() }, [])

  useEffect(() => {
    if (!active) { setMessages([]); return }
    setLoading(true)
    get(`/chat/sessions/${active.id}`).then(r => setMessages(r?.messages || [])).finally(() => setLoading(false))
  }, [active?.id])

  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [messages])

  async function newSession() {
    const r = await post('/chat/sessions', { title: '新会话 ' + new Date().toLocaleString() })
    await loadSessions()
    setActive(r)
  }
  async function deleteSession(s) {
    await del('/chat/sessions/' + s.id)
    if (active?.id === s.id) setActive(null)
    loadSessions()
  }
  async function renameSession(s) {
    const t = prompt('新标题', s.title)
    if (!t) return
    await patch('/chat/sessions/' + s.id, { title: t })
    loadSessions()
  }

  async function send() {
    const text = input.trim()
    if (!text || streaming) return
    if (!active) {
      message.warning('请先新建会话')
      return
    }
    if (!currentProvider) {
      message.warning('请先在「服务商」页面配置并启用一个 AI 服务商')
      return
    }
    setInput('')
    const userMsg = { role: 'user', content: text, created_at: new Date().toISOString() }
    setMessages(m => [...m, userMsg, { role: 'assistant', content: '', streaming: true }])
    setStreaming(true)

    try {
      const token = localStorage.getItem('token')
      const res = await fetch('/api/v1/chat/send/stream', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + token },
        body: JSON.stringify({
          session_id: active.id,
          content: text,
          provider_id: currentProvider.id,
        }),
      })
      if (!res.ok || !res.body) {
        const errText = await res.text()
        throw new Error(errText || '请求失败')
      }
      const reader = res.body.getReader()
      const decoder = new TextDecoder()
      let buf = ''
      while (true) {
        const { done, value } = await reader.read()
        if (done) break
        buf += decoder.decode(value, { stream: true })
        const events = parseSSE(buf)
        // 取最后一个完整 event
        buf = ''
        for (const ev of events) {
          if (ev.event === 'chunk') {
            setMessages(m => {
              const copy = [...m]
              const last = copy[copy.length - 1]
              if (last?.streaming) {
                copy[copy.length - 1] = { ...last, content: (last.content || '') + ev.data }
              }
              return copy
            })
          } else if (ev.event === 'error') {
            setMessages(m => {
              const copy = [...m]
              const last = copy[copy.length - 1]
              if (last?.streaming) copy[copy.length - 1] = { ...last, error: ev.data, content: last.content + '\n[错误] ' + ev.data, streaming: false }
              return copy
            })
          } else if (ev.event === 'done') {
            setMessages(m => {
              const copy = [...m]
              const last = copy[copy.length - 1]
              if (last?.streaming) {
                let info = {}
              try { info = JSON.parse(ev.data) } catch {}
              copy[copy.length - 1] = { ...last, streaming: false, tokens: info.tokens }
              }
              return copy
            })
          }
        }
      }
    } catch (e) {
      message.error(e.message)
      setMessages(m => {
        const last = m[m.length - 1]
        if (last?.streaming) {
          const copy = [...m]
          copy[copy.length - 1] = { ...last, content: (last.content || '') + '\n[错误] ' + e.message, streaming: false, error: true }
          return copy
        }
        return m
      })
    } finally {
      setStreaming(false)
      try {
        const r = await get(`/chat/sessions/${active.id}`)
        if (r?.messages) setMessages(r.messages)
      } catch {}
    }
  }

  return (
    <div style={{ display: 'flex', gap: 12, height: 'calc(100vh - 180px)' }}>
      <Card style={{ width: 260, flexShrink: 0 }} bodyStyle={{ padding: 0, height: '100%', display: 'flex', flexDirection: 'column' }}
        title={<Space><MessageOutlined /> 会话</Space>}
        extra={<Button size="small" type="text" icon={<PlusOutlined />} onClick={newSession}>新会话</Button>}>
        <div style={{ flex: 1, overflow: 'auto' }}>
          {sessions.length === 0 ? <Empty description="还没有会话" style={{ marginTop: 40 }} /> :
            <List size="small" dataSource={sessions} renderItem={s => (
              <List.Item style={{ padding: '8px 12px', cursor: 'pointer', background: active?.id === s.id ? '#e6f4ff' : 'transparent' }}
                onClick={() => setActive(s)}
                actions={[
                  <Dropdown key="m" menu={{ items: [
                    { key: 'rn', label: '重命名', icon: <span>✎</span>, onClick: () => renameSession(s) },
                    { key: 'del', icon: <DeleteOutlined />, label: '删除', danger: true, onClick: () => deleteSession(s) },
                  ] }} trigger={['click']}>
                    <MoreOutlined onClick={e => e.stopPropagation()} />
                  </Dropdown>,
                ]}>
                <div style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                  {s.title || '未命名'}
                </div>
              </List.Item>
            )} />}
        </div>
        <div style={{ borderTop: '1px solid #f0f0f0', padding: 8 }}>
          <div style={{ fontSize: 12, color: '#8c8c8c', marginBottom: 4 }}>服务商</div>
          <Select size="small" value={currentProvider?.id} onChange={(v) => setCurrentProvider(providers.find(p => p.id === v))}
            style={{ width: '100%' }} options={providers.map(p => ({ value: p.id, label: `${p.name} (${p.model})` }))} />
        </div>
      </Card>

      <Card style={{ flex: 1, minWidth: 0 }} bodyStyle={{ padding: 0, height: '100%', display: 'flex', flexDirection: 'column' }}>
        <div style={{ flex: 1, overflow: 'auto', padding: 16, background: '#fafafa' }}>
          {loading ? <div style={{ textAlign: 'center', paddingTop: 80 }}><Spin /></div> :
            messages.length === 0 ? (
            <div style={{ textAlign: 'center', marginTop: 60 }}>
              <RobotOutlined style={{ fontSize: 48, color: '#1677ff' }} />
              <h3 style={{ marginTop: 12 }}>AIOps 智能助手</h3>
              <div style={{ color: '#8c8c8c' }}>可以试试这些问题：</div>
              <div style={{ marginTop: 16, maxWidth: 600, margin: '16px auto 0' }}>
                {SUGGESTIONS.map((s, i) => (
                  <Tag key={i} style={{ cursor: 'pointer', padding: '6px 12px', marginBottom: 8 }}
                    color="blue"
                    onClick={() => setInput(s)}>{s}</Tag>
                ))}
              </div>
            </div>
          ) : (
            messages.map((m, i) => <Bubble key={i} msg={m} />)
          )}
          <div ref={messagesEndRef} />
        </div>
        <div style={{ padding: 12, borderTop: '1px solid #f0f0f0', display: 'flex', gap: 8 }}>
          <Input.TextArea
            value={input}
            onChange={e => setInput(e.target.value)}
            onPressEnter={e => { if (e.shiftKey) return; e.preventDefault(); send() }}
            placeholder="输入问题，Enter 发送 / Shift+Enter 换行"
            autoSize={{ minRows: 1, maxRows: 6 }}
            disabled={streaming}
          />
          <Button type="primary" icon={<SendOutlined />} onClick={send} loading={streaming}>发送</Button>
        </div>
      </Card>
    </div>
  )
}

function Bubble({ msg }) {
  const isUser = msg.role === 'user'
  return (
    <div style={{ display: 'flex', justifyContent: isUser ? 'flex-end' : 'flex-start', marginBottom: 16 }}>
      {!isUser && <Avatar style={{ background: '#1677ff', marginRight: 8 }} icon={<RobotOutlined />} />}
      <div style={{
        maxWidth: '70%',
        background: isUser ? '#1677ff' : '#fff',
        color: isUser ? '#fff' : '#000',
        padding: '10px 14px',
        borderRadius: 8,
        boxShadow: '0 1px 2px rgba(0,0,0,0.06)',
        whiteSpace: 'pre-wrap',
        wordBreak: 'break-word',
      }}>
        <div style={{ fontSize: 12, opacity: 0.7, marginBottom: 4 }}>
          {isUser ? '我' : 'AIOps 助手'}
          {msg.streaming && <Spin size="small" style={{ marginLeft: 8 }} />}
          {msg.tokens > 0 && <span style={{ marginLeft: 8 }}>· {msg.tokens} tokens</span>}
          {msg.error && <span style={{ marginLeft: 8, color: '#ff4d4f' }}>· 出错</span>}
        </div>
        <div>{msg.content || (msg.streaming ? '正在思考...' : '')}{msg.streaming && <span style={{ opacity: 0.5 }}>▍</span>}</div>
      </div>
      {isUser && <Avatar style={{ background: '#52c41a', marginLeft: 8 }} icon={<UserOutlined />} />}
    </div>
  )
}