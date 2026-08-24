import React, { useEffect, useState } from 'react'
import { Card, Table, Tag, Progress, Select, Input, Button, Space, message } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import { get } from '../api'

function Bar({ pct }) {
  const color = pct > 80 ? '#ff4d4f' : pct > 60 ? '#faad14' : '#52c41a'
  return (
    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
      <Progress percent={Math.min(pct, 100)} showInfo={false} strokeColor={color} style={{ flex: 1, margin: 0 }} />
      <span style={{ width: 48, textAlign: 'right' }}>{pct.toFixed(1)}%</span>
    </div>
  )
}

export default function MonitorHosts() {
  const [source, setSource] = useState('agent')
  const [keyword, setKeyword] = useState('')
  const [data, setData] = useState({ agent: [], external: [], zabbix_count: 0, prom_targets: 0 })
  const [loading, setLoading] = useState(false)

  async function load() {
    setLoading(true)
    try {
      const r = await get(`/monitoring/hosts?source=${source}`)
      setData(r)
    } catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [source])

  const agentCols = [
    { title: '主机', dataIndex: 'name' },
    { title: 'IP', dataIndex: 'private_ip' },
    { title: '区域', dataIndex: 'region' },
    { title: 'Agent', dataIndex: 'agent_version' },
    { title: 'CPU', dataIndex: 'cpu_usage', render: v => <Bar pct={v || 0} /> },
    { title: '内存', dataIndex: 'mem_usage', render: v => <Bar pct={v || 0} /> },
    { title: '磁盘', dataIndex: 'disk_usage', render: v => <Bar pct={v || 0} /> },
    { title: '心跳', dataIndex: 'last_heartbeat', render: v => v ? new Date(v).toLocaleString() : '-' },
  ]

  const externalCols = [
    { title: '名称', dataIndex: 'name' },
    { title: 'ID', dataIndex: 'id' },
    { title: '状态', dataIndex: 'status', render: v => <Tag>{v}</Tag> },
    { title: '来源', dataIndex: 'source' },
  ]

  const promCols = [
    { title: '实例', dataIndex: 'instance' },
    { title: 'Job', dataIndex: 'job' },
    { title: '健康', dataIndex: 'health', render: v => <Tag color={v === 'up' ? 'green' : 'red'}>{v}</Tag> },
    { title: '抓取 URL', dataIndex: 'scrape_url' },
  ]

  return (
    <Card title="资源监控" extra={
      <Space>
        <Select value={source} onChange={setSource} style={{ width: 160 }}
          options={[
            { value: 'agent', label: 'Agent 主机' },
            { value: 'zabbix', label: 'Zabbix' },
            { value: 'prometheus', label: 'Prometheus' },
          ]} />
        <Input.Search placeholder="搜索" value={keyword} onChange={e => setKeyword(e.target.value)} style={{ width: 200 }} />
        <Button icon={<ReloadOutlined />} onClick={load}>刷新</Button>
      </Space>
    }>
      {source === 'agent' && (
        <Table rowKey="id" loading={loading} dataSource={(data.agent || []).filter(h => !keyword || h.name.includes(keyword))} columns={agentCols} pagination={{ pageSize: 20 }} />
      )}
      {source === 'zabbix' && (
        <>
          <p style={{ color: '#8c8c8c' }}>从已启用 Zabbix 数据源聚合主机数：{data.zabbix_count}</p>
          <Table rowKey={(r) => r.id || r.name} loading={loading} dataSource={data.external} columns={externalCols} pagination={{ pageSize: 20 }} />
        </>
      )}
      {source === 'prometheus' && (
        <>
          <p style={{ color: '#8c8c8c' }}>Prometheus active targets：{data.prom_targets}</p>
          <Table rowKey={(r) => r.scrape_url} loading={loading} dataSource={data.external} columns={promCols} pagination={{ pageSize: 20 }} />
        </>
      )}
    </Card>
  )
}