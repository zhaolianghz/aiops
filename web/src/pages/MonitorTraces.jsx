import React, { useEffect, useState } from 'react'
import { Card, Table, Tag, Typography } from 'antd'
import { get } from '../api'

const { Text } = Typography

export default function MonitorTraces() {
  const [traces, setTraces] = useState([])
  const [detail, setDetail] = useState(null)
  const [loading, setLoading] = useState(false)

  async function load() {
    setLoading(true)
    try {
      const r = await get('/monitoring/traces')
      setTraces(r || [])
    } catch (e) {} finally { setLoading(false) }
  }
  async function open(t) {
    const spans = await get('/monitoring/traces/' + t.trace_id)
    setDetail({ trace: t, spans })
  }
  useEffect(() => { load() }, [])

  return (
    <Card title="链路追踪" extra={<Text type="secondary">OTLP-like JSON 上报到 /api/v1/monitoring/traces/ingest</Text>}>
      <Table rowKey="trace_id" loading={loading} dataSource={traces}
        pagination={{ pageSize: 15 }}
        onRow={(r) => ({ onClick: () => open(r) })}
        columns={[
          { title: 'Trace ID', dataIndex: 'trace_id', render: v => <Tag>{v.slice(0, 16)}</Tag> },
          { title: '服务', dataIndex: 'service' },
          { title: 'Span 数', dataIndex: 'span_count' },
          { title: '开始时间', dataIndex: 'start_time', render: v => new Date(v).toLocaleString() },
          { title: '耗时 (ms)', dataIndex: 'duration_ms' },
          { title: '错误', dataIndex: 'error_count', render: v => v > 0 ? <Tag color="red">{v}</Tag> : <Tag color="green">0</Tag> },
        ]} />
      {detail && (
        <Card type="inner" title={`Trace ${detail.trace.trace_id}`} style={{ marginTop: 16 }}
          extra={<a onClick={() => setDetail(null)}>关闭</a>}>
          <Table rowKey="span_id" size="small" pagination={false}
            dataSource={detail.spans}
            columns={[
              { title: 'Span', dataIndex: 'span_id', render: v => <code>{v.slice(0, 8)}</code> },
              { title: 'Parent', dataIndex: 'parent_id', render: v => v ? <code>{v.slice(0, 8)}</code> : '-' },
              { title: 'Name', dataIndex: 'name' },
              { title: 'Service', dataIndex: 'service' },
              { title: 'Status', dataIndex: 'status', render: v => <Tag color={v === 'error' ? 'red' : 'green'}>{v}</Tag> },
              { title: 'Start', dataIndex: 'start_time', render: v => new Date(v).toLocaleString() },
              { title: 'Duration(ms)', dataIndex: 'duration' },
            ]} />
        </Card>
      )}
    </Card>
  )
}