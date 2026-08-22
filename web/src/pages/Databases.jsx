import React, { useEffect, useState } from 'react'
import { Table, Tag, Button } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import { get } from '../api'

export default function Databases() {
  const [rows, setRows] = useState([])
  const [loading, setLoading] = useState(false)
  const load = async () => { setLoading(true); try { setRows(await get('/assets/databases')) } finally { setLoading(false) } }
  useEffect(() => { load() }, [])
  const cols = [
    { title: '实例 ID', dataIndex: 'instance_id' },
    { title: '云厂商', dataIndex: 'provider', render: v => <Tag>{v}</Tag> },
    { title: '引擎', dataIndex: 'engine' },
    { title: '版本', dataIndex: 'version' },
    { title: '连接地址', render: (_, r) => `${r.endpoint || '-'}:${r.port || '-'}` },
    { title: '状态', dataIndex: 'status', render: v => <Tag color={v === 'running' ? 'green' : 'orange'}>{v}</Tag> },
  ]
  return <>
    <Button icon={<ReloadOutlined />} onClick={load} loading={loading} style={{ marginBottom: 16 }}>刷新</Button>
    <Table rowKey="id" size="middle" loading={loading} dataSource={rows} columns={cols} />
  </>
}
