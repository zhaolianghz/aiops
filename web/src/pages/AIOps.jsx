import React, { useEffect, useState } from 'react'
import { Card, Row, Col, Tabs, Table, Tag, Button, Space, message, Statistic, Progress, List, Empty, Typography } from 'antd'
import { ThunderboltOutlined, BranchesOutlined, AlertOutlined, BulbOutlined } from '@ant-design/icons'
import { get, post, del } from '../api'

const { Text } = Typography

const SEV_COLORS = { info: 'blue', warning: 'orange', error: 'red', critical: 'magenta' }

export default function AIOps() {
  const [summary, setSummary] = useState({ insights: [], anomalies: [], clusters: [] })
  const [insights, setInsights] = useState([])
  const [anomalies, setAnomalies] = useState([])
  const [clusters, setClusters] = useState([])
  const [loading, setLoading] = useState(false)

  async function load() {
    setLoading(true)
    try {
      const [sm, is, an, cl] = await Promise.all([
        get('/aiops/summary'),
        get('/aiops/insights'),
        get('/aiops/anomalies'),
        get('/aiops/clusters'),
      ])
      setSummary(sm || {})
      setInsights(is || [])
      setAnomalies(an || [])
      setClusters(cl || [])
    } catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [])

  async function detect() {
    const r = await post('/aiops/detect', {})
    message.success(`扫描完成，生成 ${r.created} 条异常（扫描 ${r.scanned} 台主机）`)
    load()
  }
  async function correlate() {
    const r = await post('/aiops/correlate', {})
    message.success(`收敛完成，新建 ${r.clusters_created} 个 cluster（扫描 ${r.scanned_alerts} 条告警）`)
    load()
  }

  return (
    <div>
      <Row gutter={16} style={{ marginBottom: 16 }}>
        <Col span={6}><Card><Statistic title="近 20 条洞察" value={summary.insights?.length || 0} prefix={<BulbOutlined />} /></Card></Col>
        <Col span={6}><Card><Statistic title="近 20 条异常" value={summary.anomalies?.length || 0} prefix={<AlertOutlined />} valueStyle={{ color: '#fa8c16' }} /></Card></Col>
        <Col span={6}><Card><Statistic title="告警 cluster" value={summary.clusters?.length || 0} prefix={<BranchesOutlined />} valueStyle={{ color: '#722ed1' }} /></Card></Col>
        <Col span={6}>
          <Card>
            <Space direction="vertical" style={{ width: '100%' }}>
              <Button block icon={<ThunderboltOutlined />} type="primary" onClick={detect}>运行异常检测</Button>
              <Button block icon={<BranchesOutlined />} onClick={correlate}>运行告警收敛</Button>
            </Space>
          </Card>
        </Col>
      </Row>

      <Card>
        <Tabs items={[
          {
            key: 'insights', label: '智能洞察',
            children: <Table rowKey="id" loading={loading} dataSource={insights} pagination={{ pageSize: 10 }}
              columns={[
                { title: '时间', dataIndex: 'created_at', width: 170, render: v => new Date(v).toLocaleString() },
                { title: '类型', dataIndex: 'type', render: v => <Tag color="blue">{v}</Tag> },
                { title: '范围', dataIndex: 'scope' },
                { title: '目标', dataIndex: 'target' },
                { title: '标题', dataIndex: 'title' },
                { title: '级别', dataIndex: 'severity', width: 100, render: v => <Tag color={SEV_COLORS[v]}>{v}</Tag> },
                {
                  title: '置信度', dataIndex: 'confidence', width: 140, render: v => (
                    <Progress percent={Math.round((v || 0) * 100)} size="small" />
                  ),
                },
                {
                  title: '操作', width: 100, render: (_, r) => (
                    <Button size="small" danger onClick={async () => { await del('/aiops/insights/' + r.id); load() }}>删除</Button>
                  ),
                },
              ]} />,
          },
          {
            key: 'anomalies', label: '异常事件',
            children: <Table rowKey="id" loading={loading} dataSource={anomalies} pagination={{ pageSize: 10 }}
              columns={[
                { title: '时间', dataIndex: 'created_at', width: 170, render: v => new Date(v).toLocaleString() },
                { title: '主机', dataIndex: 'host_name' },
                { title: '指标', dataIndex: 'metric', render: v => <Tag>{v}</Tag> },
                { title: '类型', dataIndex: 'kind' },
                { title: '基线', dataIndex: 'baseline', render: v => v?.toFixed?.(1) },
                { title: '当前', dataIndex: 'value', render: v => v?.toFixed?.(1) },
                { title: '偏离(%)', dataIndex: 'delta', render: v => v?.toFixed?.(1) },
                { title: '级别', dataIndex: 'severity', render: v => <Tag color={SEV_COLORS[v]}>{v}</Tag> },
              ]} />,
          },
          {
            key: 'clusters', label: '告警收敛',
            children: <Table rowKey="id" loading={loading} dataSource={clusters} pagination={{ pageSize: 10 }}
              columns={[
                { title: '标题', dataIndex: 'title' },
                { title: 'Pattern', dataIndex: 'pattern' },
                { title: '数量', dataIndex: 'count', width: 80 },
                { title: '级别', dataIndex: 'severity', render: v => <Tag color={SEV_COLORS[v]}>{v}</Tag> },
                { title: '状态', dataIndex: 'status', render: v => <Tag color={v === 'open' ? 'red' : 'green'}>{v}</Tag> },
                { title: '首次', dataIndex: 'first_seen', width: 170, render: v => new Date(v).toLocaleString() },
                { title: '最近', dataIndex: 'last_seen', width: 170, render: v => new Date(v).toLocaleString() },
              ]} />,
          },
        ]} />
      </Card>
    </div>
  )
}