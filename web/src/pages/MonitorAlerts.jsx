import React, { useEffect, useState } from 'react'
import { Card, Table, Tag, Button, Space, Select, Input, message } from 'antd'
import { get, post } from '../api'

const LEVEL_COLORS = { info: 'blue', warning: 'orange', error: 'red', critical: 'magenta' }
const STATUS_COLORS = { firing: 'red', acknowledged: 'gold', resolved: 'green' }

export default function MonitorAlerts() {
  const [status, setStatus] = useState('firing')
  const [source, setSource] = useState('')
  const [level, setLevel] = useState('')
  const [keyword, setKeyword] = useState('')
  const [alerts, setAlerts] = useState([])
  const [loading, setLoading] = useState(false)

  async function load() {
    setLoading(true)
    try {
      const qs = new URLSearchParams()
      if (status) qs.set('status', status)
      if (source) qs.set('source', source)
      if (level) qs.set('level', level)
      if (keyword) qs.set('keyword', keyword)
      const r = await get('/monitoring/alerts?' + qs.toString())
      setAlerts(r || [])
    } catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [status])

  async function ack(r) { await post(`/monitoring/alerts/${r.id}/ack`, {}); message.success('已确认'); load() }
  async function resolve(r) { await post(`/monitoring/alerts/${r.id}/resolve`, {}); message.success('已恢复'); load() }

  return (
    <Card title="告警中心" extra={
      <Space>
        <Select value={status} onChange={setStatus} style={{ width: 120 }}
          options={[{ value: 'firing', label: '触发中' }, { value: 'acknowledged', label: '已确认' }, { value: 'resolved', label: '已恢复' }, { value: '', label: '全部' }]} />
        <Select value={source} onChange={setSource} placeholder="来源" style={{ width: 140 }} allowClear
          options={[{ value: 'agent', label: 'Agent' }, { value: 'zabbix', label: 'Zabbix' }, { value: 'prometheus', label: 'Prometheus' }]} />
        <Select value={level} onChange={setLevel} placeholder="级别" style={{ width: 120 }} allowClear
          options={[{ value: 'info', label: 'info' }, { value: 'warning', label: 'warning' }, { value: 'error', label: 'error' }, { value: 'critical', label: 'critical' }]} />
        <Input.Search placeholder="搜索主机/标题" value={keyword} onChange={e => setKeyword(e.target.value)} onSearch={load} style={{ width: 220 }} />
      </Space>
    }>
      <Table rowKey="id" loading={loading} dataSource={alerts}
        pagination={{ pageSize: 15 }}
        columns={[
          { title: '状态', dataIndex: 'status', width: 100, render: v => <Tag color={STATUS_COLORS[v] || 'default'}>{v}</Tag> },
          { title: '级别', dataIndex: 'level', width: 100, render: v => <Tag color={LEVEL_COLORS[v] || 'default'}>{v}</Tag> },
          { title: '来源', dataIndex: 'source', width: 110 },
          { title: '主机', dataIndex: 'host_name' },
          { title: '指标', dataIndex: 'metric' },
          { title: '标题', dataIndex: 'title' },
          { title: '当前值', dataIndex: 'value', render: v => v?.toFixed?.(2) },
          { title: '阈值', dataIndex: 'threshold' },
          { title: '触发时间', dataIndex: 'fired_at', render: v => new Date(v).toLocaleString() },
          {
            title: '操作', width: 160, render: (_, r) => (
              <Space>
                {r.status === 'firing' && <Button size="small" onClick={() => ack(r)}>确认</Button>}
                {r.status !== 'resolved' && <Button size="small" type="primary" onClick={() => resolve(r)}>恢复</Button>}
              </Space>
            ),
          },
        ]} />
    </Card>
  )
}