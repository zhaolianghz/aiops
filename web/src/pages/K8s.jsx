import React, { useEffect, useState } from 'react'
import { Card, Tabs, Table, Tag, Input, Select, Space, Progress, message } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import { get } from '../api'

function DeploymentTab() {
  const [data, setData] = useState([])
  const [keyword, setKeyword] = useState('')
  const [ns, setNs] = useState('')
  const [loading, setLoading] = useState(false)

  async function load() {
    setLoading(true)
    try {
      const qs = new URLSearchParams()
      if (keyword) qs.set('keyword', keyword)
      if (ns) qs.set('ns', ns)
      const r = await get('/k8s/deployments?' + qs.toString())
      setData(r || [])
    } catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [])

  const cols = [
    { title: '集群 ID', dataIndex: 'cluster_id', width: 100 },
    { title: '命名空间', dataIndex: 'namespace', width: 140, render: v => <Tag color="blue">{v}</Tag> },
    { title: '名称', dataIndex: 'name' },
    { title: '副本', dataIndex: 'replicas', width: 110, render: (v, r) => (
      <Progress
        percent={v ? Math.round((r.ready / v) * 100) : 0}
        format={() => `${r.ready}/${v}`}
        size="small"
        status={r.ready === v ? 'success' : 'active'}
      />
    ) },
    { title: '镜像', dataIndex: 'images', render: v => {
      try {
        const arr = JSON.parse(v || '[]')
        return <code style={{ fontSize: 12 }}>{arr.join(', ')}</code>
      } catch { return v }
    } },
    { title: '同步时间', dataIndex: 'synced_at', width: 170, render: v => new Date(v).toLocaleString() },
  ]

  return (
    <Space style={{ marginBottom: 12 }}>
      <Input.Search placeholder="搜索 Deployment" value={keyword} onChange={e => setKeyword(e.target.value)} onSearch={load} style={{ width: 220 }} />
      <Input.Search placeholder="命名空间" value={ns} onChange={e => setNs(e.target.value)} onSearch={load} style={{ width: 180 }} />
      <a onClick={load}><ReloadOutlined /> 刷新</a>
      <Table rowKey="id" loading={loading} dataSource={data} columns={cols} pagination={{ pageSize: 15 }} />
    </Space>
  )
}

function PodTab() {
  const [data, setData] = useState([])
  const [keyword, setKeyword] = useState('')
  const [ns, setNs] = useState('')
  const [loading, setLoading] = useState(false)

  async function load() {
    setLoading(true)
    try {
      const qs = new URLSearchParams()
      if (keyword) qs.set('keyword', keyword)
      if (ns) qs.set('ns', ns)
      const r = await get('/k8s/pods?' + qs.toString())
      setData(r || [])
    } catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [])

  const STATUS_COLOR = { Running: 'green', Succeeded: 'blue', Failed: 'red', Pending: 'gold', Unknown: 'default' }

  const cols = [
    { title: '集群 ID', dataIndex: 'cluster_id', width: 100 },
    { title: '命名空间', dataIndex: 'namespace', width: 140, render: v => <Tag color="blue">{v}</Tag> },
    { title: 'Pod', dataIndex: 'name' },
    { title: '节点', dataIndex: 'node' },
    { title: '状态', dataIndex: 'status', width: 110, render: v => <Tag color={STATUS_COLOR[v] || 'default'}>{v}</Tag> },
    { title: 'Pod IP', dataIndex: 'pod_ip' },
    { title: '容器', dataIndex: 'containers', render: v => {
      try {
        const arr = JSON.parse(v || '[]')
        return arr.map(c => <div key={c.name}><Tag>{c.name}</Tag> <code style={{ fontSize: 12 }}>{c.image}</code></div>)
      } catch { return v }
    } },
    { title: '同步时间', dataIndex: 'synced_at', width: 170, render: v => new Date(v).toLocaleString() },
  ]

  return (
    <Space style={{ marginBottom: 12 }}>
      <Input.Search placeholder="搜索 Pod" value={keyword} onChange={e => setKeyword(e.target.value)} onSearch={load} style={{ width: 220 }} />
      <Input.Search placeholder="命名空间" value={ns} onChange={e => setNs(e.target.value)} onSearch={load} style={{ width: 180 }} />
      <a onClick={load}><ReloadOutlined /> 刷新</a>
      <Table rowKey="id" loading={loading} dataSource={data} columns={cols} pagination={{ pageSize: 15 }} />
    </Space>
  )
}

export default function K8s() {
  return (
    <Card title="Kubernetes 工作负载">
      <Tabs items={[
        { key: 'deployments', label: 'Deployment', children: <DeploymentTab /> },
        { key: 'pods', label: 'Pod', children: <PodTab /> },
      ]} />
    </Card>
  )
}