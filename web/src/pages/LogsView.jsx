import React, { useEffect, useState } from 'react'
import { Card, Select, Input, Button, Space, Table, Tag, Empty, Tabs, message } from 'antd'
import { SearchOutlined, PlayCircleOutlined, SaveOutlined, ReloadOutlined } from '@ant-design/icons'
import { get, post } from '../api'

const RANGES = [
  { value: '15m', label: '最近 15 分钟' },
  { value: '1h', label: '最近 1 小时' },
  { value: '6h', label: '最近 6 小时' },
  { value: '24h', label: '最近 24 小时' },
  { value: '7d', label: '最近 7 天' },
]

function LogQueryView({ engine }) {
  const isLoki = engine === 'loki'
  const [sources, setSources] = useState([])
  const [sourceId, setSourceId] = useState()
  const [index, setIndex] = useState('_all')
  const [indices, setIndices] = useState([])
  const [query, setQuery] = useState(isLoki ? '{job="nginx"} |= "error"' : 'level:ERROR')
  const [range, setRange] = useState('1h')
  const [limit, setLimit] = useState(100)
  const [result, setResult] = useState(null)
  const [loading, setLoading] = useState(false)
  const [saveName, setSaveName] = useState('')

  async function loadSources() {
    const list = await get('/logs/sources')
    setSources((list || []).filter(s => s.type === engine))
    if (list?.length && !sourceId) {
      const first = list.find(s => s.type === engine)
      if (first) setSourceId(first.id)
    }
  }
  useEffect(() => { loadSources() }, [engine])

  async function loadIndices() {
    if (!sourceId || !isLoki && engine === 'loki') return
    if (engine === 'elasticsearch') {
      try {
        const r = await get(`/logs/sources/${sourceId}/es/indices`)
        setIndices(r.indices || [])
      } catch {}
    }
  }
  useEffect(() => { loadIndices() }, [sourceId, engine])

  async function run() {
    if (!sourceId) { message.warning('请选择数据源'); return }
    if (!query.trim()) { message.warning('请输入查询语句'); return }
    setLoading(true)
    try {
      const body = isLoki
        ? { source_id: sourceId, query, range, limit }
        : { source_id: sourceId, index, query, range, size: limit }
      const res = await post(isLoki ? '/logs/loki/query' : '/logs/es/query', body)
      setResult(res)
    } catch (e) {
      message.error(e.message)
    } finally { setLoading(false) }
  }

  async function saveQuery() {
    if (!saveName.trim()) { message.warning('请输入保存名称'); return }
    await post('/logs/queries', {
      name: saveName,
      source_id: sourceId,
      query,
      range,
      tags: isLoki ? 'loki' : `es:${index}`,
    })
    message.success('已保存到日志库')
    setSaveName('')
  }

  const flatRows = React.useMemo(() => {
    if (!result) return []
    if (isLoki) {
      const data = result.data || {}
      const arr = data.result || []
      const out = []
      for (const stream of arr) {
        const labels = JSON.stringify(stream.stream || {})
        for (const v of stream.values || []) {
          out.push({
            ts: new Date(Number(v[0]) / 1e6).toLocaleString(),
            labels,
            line: v[1],
          })
        }
      }
      return out
    }
    const hits = result.hits?.hits || []
    return hits.map(h => ({
      ts: h._source['@timestamp'] || h._source.timestamp || '',
      labels: h._index,
      line: JSON.stringify(h._source),
    }))
  }, [result, isLoki])

  return (
    <Card>
      <Space wrap style={{ marginBottom: 12 }}>
        <Select
          value={sourceId} onChange={setSourceId} style={{ width: 220 }}
          placeholder={isLoki ? 'Loki 数据源' : 'ES 数据源'}
          options={sources.map(s => ({ value: s.id, label: s.name }))} />
        {!isLoki && (
          <Select
            value={index} onChange={setIndex} style={{ width: 240 }}
            placeholder="索引"
            options={[
              { value: '_all', label: '_all' },
              ...indices.map(i => ({ value: i, label: i })),
            ]} />
        )}
        <Select value={range} onChange={setRange} style={{ width: 140 }} options={RANGES} />
        <Input
          style={{ width: isLoki ? 520 : 360 }}
          value={query} onChange={e => setQuery(e.target.value)}
          placeholder={isLoki ? 'LogQL，如 {app="api"} |= "error"' : 'Lucene/DSL，如 level:ERROR'} />
        <Input style={{ width: 140 }} placeholder="保存名称" value={saveName} onChange={e => setSaveName(e.target.value)} />
        <Button icon={<SaveOutlined />} onClick={saveQuery}>保存</Button>
        <Button type="primary" icon={<PlayCircleOutlined />} loading={loading} onClick={run}>查询</Button>
        <Button icon={<ReloadOutlined />} onClick={loadSources} />
      </Space>

      <Table
        rowKey={(r, i) => i}
        size="small"
        dataSource={flatRows}
        pagination={{ pageSize: 50 }}
        locale={{ emptyText: <Empty description={result ? '无结果' : '请执行查询'} /> }}
        columns={[
          { title: '时间', dataIndex: 'ts', width: 170 },
          { title: '标签 / 索引', dataIndex: 'labels', width: 280, render: v => <Tag color="blue">{v}</Tag> },
          { title: '内容', dataIndex: 'line', render: v => <code style={{ whiteSpace: 'pre-wrap', wordBreak: 'break-all' }}>{v}</code> },
        ]} />
    </Card>
  )
}

export default function LogsView({ engine }) {
  return <LogQueryView engine={engine} />
}