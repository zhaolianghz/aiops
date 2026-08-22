import React, { useEffect, useState } from 'react'
import { Table, Input, Tag, Button, Space, Select } from 'antd'
import { ReloadOutlined, CodeOutlined } from '@ant-design/icons'
import { get } from '../api'

const statusColor = { running: 'green', stopped: 'red', pending: 'orange', shutoff: 'red', terminated: 'default' }

export default function Servers() {
  const [rows, setRows] = useState([])
  const [loading, setLoading] = useState(false)
  const [kw, setKw] = useState('')
  const [provider, setProvider] = useState()

  const load = async () => {
    setLoading(true)
    try {
      const params = new URLSearchParams()
      if (kw) params.set('keyword', kw)
      if (provider) params.set('provider', provider)
      setRows(await get('/assets/servers?' + params))
    } finally { setLoading(false) }
  }
  useEffect(() => { load() }, [])

  const cols = [
    { title: '名称', dataIndex: 'name' },
    { title: '云厂商', dataIndex: 'provider', render: v => <Tag>{v}</Tag> },
    { title: '区域', dataIndex: 'region' },
    { title: '内网 IP', dataIndex: 'private_ip' },
    { title: '公网 IP', dataIndex: 'public_ip' },
    { title: '规格', dataIndex: 'instance_type' },
    { title: '系统', dataIndex: 'os' },
    { title: '状态', dataIndex: 'status', render: v => <Tag color={statusColor[v] || 'blue'}>{v}</Tag> },
    {
      title: '操作', render: (_, r) => (
        <Button size="small" icon={<CodeOutlined />}
          onClick={() => window.open(`/terminal/server/${r.id}`, '_blank')}>终端</Button>
      )
    },
  ]
  return (
    <>
      <Space style={{ marginBottom: 16 }}>
        <Input.Search placeholder="名称 / IP 搜索" allowClear onSearch={v => { setKw(v); setTimeout(load, 0) }} style={{ width: 260 }} />
        <Select allowClear placeholder="云厂商" style={{ width: 120 }} onChange={v => { setProvider(v); setTimeout(load, 0) }}
          options={['aliyun', 'tencent', 'aws', 'azure', 'gcp'].map(p => ({ value: p, label: p }))} />
        <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>刷新</Button>
      </Space>
      <Table rowKey="id" size="middle" loading={loading} dataSource={rows} columns={cols} />
    </>
  )
}
