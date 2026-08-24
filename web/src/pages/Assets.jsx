import React, { useEffect, useState } from 'react'
import { Card, Row, Col, Statistic, Tabs, Table, Tag, Progress, List, Typography, Space, message, Button } from 'antd'
import {
  DatabaseOutlined, ClusterOutlined, CloudServerOutlined,
  PieChartOutlined, AppstoreOutlined,
} from '@ant-design/icons'
import { get } from '../api'

const { Text, Title } = Typography

function Distribution({ title, data, color = '#1677ff' }) {
  if (!data?.length) return <Card title={title}><Text type="secondary">暂无数据</Text></Card>
  const total = data.reduce((s, d) => s + Number(d.count || 0), 0) || 1
  return (
    <Card title={title} size="small">
      {data.map((d, i) => {
        const pct = (Number(d.count) / total) * 100
        const c = ['#1677ff', '#52c41a', '#faad14', '#f5222d', '#722ed1', '#13c2c2'][i % 6]
        return (
          <div key={d.key || i} style={{ marginBottom: 10 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 4 }}>
              <Text>{d.key || '(空)'}</Text>
              <Text type="secondary">{d.count} ({pct.toFixed(0)}%)</Text>
            </div>
            <Progress percent={pct} showInfo={false} strokeColor={c} />
          </div>
        )
      })}
    </Card>
  )
}

export default function Assets() {
  const [data, setData] = useState(null)
  const [servers, setServers] = useState([])
  const [dbs, setDbs] = useState([])
  const [clusters, setClusters] = useState([])
  const [tab, setTab] = useState('servers')
  const [loading, setLoading] = useState(false)

  async function load() {
    setLoading(true)
    try {
      const [sum, sv, db, cl] = await Promise.all([
        get('/assets/summary'),
        get('/assets/servers'),
        get('/assets/databases'),
        get('/assets/clusters'),
      ])
      setData(sum)
      setServers(sv || [])
      setDbs(db || [])
      setClusters(cl || [])
    } catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [])

  const serverCols = [
    { title: '名称', dataIndex: 'name' },
    { title: 'Provider', dataIndex: 'provider', render: v => <Tag color="blue">{v}</Tag> },
    { title: '区域', dataIndex: 'region' },
    { title: 'IP', dataIndex: 'private_ip' },
    { title: '实例类型', dataIndex: 'instance_type' },
    { title: '状态', dataIndex: 'status', render: v => <Tag color={v === 'Running' ? 'green' : 'default'}>{v}</Tag> },
    { title: 'Agent', dataIndex: 'agent_installed', render: v => v ? <Tag color="green">已装</Tag> : <Tag>未装</Tag> },
  ]

  const dbCols = [
    { title: '实例 ID', dataIndex: 'instance_id' },
    { title: 'Provider', dataIndex: 'provider', render: v => <Tag>{v}</Tag> },
    { title: '引擎', dataIndex: 'engine', render: v => <Tag color="purple">{v}</Tag> },
    { title: '版本', dataIndex: 'version' },
    { title: '区域', dataIndex: 'region' },
    { title: 'Endpoint', dataIndex: 'endpoint' },
    { title: '状态', dataIndex: 'status', render: v => <Tag>{v}</Tag> },
  ]

  const clusterCols = [
    { title: '名称', dataIndex: 'name' },
    { title: 'Provider', dataIndex: 'provider', render: v => <Tag color="cyan">{v}</Tag> },
    { title: '区域', dataIndex: 'region' },
    { title: '版本', dataIndex: 'version' },
    { title: '状态', dataIndex: 'status', render: v => <Tag color={v === 'Ready' ? 'green' : 'default'}>{v}</Tag> },
    { title: 'API Server', dataIndex: 'api_server', render: v => <code style={{ fontSize: 12 }}>{v}</code> },
  ]

  return (
    <div>
      <Card style={{ marginBottom: 16 }}>
        <Title level={4} style={{ margin: 0 }}><AppstoreOutlined /> 资产管理</Title>
        <Text type="secondary">服务器 / 数据库 / Kubernetes 集群统一视图</Text>
      </Card>

      <Row gutter={16} style={{ marginBottom: 16 }}>
        <Col span={6}><Card><Statistic title="服务器" value={data?.server_total ?? '-'} prefix={<CloudServerOutlined />} /></Card></Col>
        <Col span={6}><Card><Statistic title="数据库" value={data?.db_total ?? '-'} prefix={<DatabaseOutlined />} /></Card></Col>
        <Col span={6}><Card><Statistic title="Kubernetes 集群" value={data?.cluster_total ?? '-'} prefix={<ClusterOutlined />} /></Card></Col>
        <Col span={6}>
          <Card>
            <Statistic
              title="Agent 安装率"
              value={data?.agent_rate?.toFixed?.(1) ?? '-'}
              suffix="%"
              prefix={<PieChartOutlined />}
              valueStyle={{ color: data?.agent_rate > 80 ? '#52c41a' : '#faad14' }}
            />
          </Card>
        </Col>
      </Row>

      <Row gutter={16} style={{ marginBottom: 16 }}>
        <Col span={8}>
          <Distribution title="服务器 · Provider 分布" data={data?.server_by_provider} />
        </Col>
        <Col span={8}>
          <Distribution title="数据库 · Provider 分布" data={data?.db_by_provider} />
        </Col>
        <Col span={8}>
          <Distribution title="集群 · Provider 分布" data={data?.cluster_by_provider} />
        </Col>
      </Row>

      <Row gutter={16} style={{ marginBottom: 16 }}>
        <Col span={12}>
          <Distribution title="服务器 · 状态分布" data={data?.server_by_status} />
        </Col>
        <Col span={12}>
          <Distribution title="服务器 · 区域 Top 20" data={data?.server_by_region} />
        </Col>
      </Row>

      <Card>
        <Tabs activeKey={tab} onChange={setTab} items={[
          { key: 'servers', label: `服务器 (${servers.length})`, children: (
            <Table rowKey="id" loading={loading} dataSource={servers} columns={serverCols} pagination={{ pageSize: 10 }} />
          )},
          { key: 'dbs', label: `数据库 (${dbs.length})`, children: (
            <Table rowKey="id" loading={loading} dataSource={dbs} columns={dbCols} pagination={{ pageSize: 10 }} />
          )},
          { key: 'clusters', label: `集群 (${clusters.length})`, children: (
            <Table rowKey="id" loading={loading} dataSource={clusters} columns={clusterCols} pagination={{ pageSize: 10 }} />
          )},
        ]} />
      </Card>
    </div>
  )
}