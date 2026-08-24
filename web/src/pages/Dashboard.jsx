import React, { useEffect, useState } from 'react'
import { Card, Row, Col, Statistic, List, Tag, Typography, Space, Button } from 'antd'
import {
  CloudServerOutlined, DatabaseOutlined, ClusterOutlined,
  AlertOutlined, FileTextOutlined, CloudUploadOutlined,
  FileDoneOutlined, LineChartOutlined,
} from '@ant-design/icons'
import { get } from '../api'
import { useNavigate } from 'react-router-dom'

const { Text, Title } = Typography

const LEVEL_COLORS = { info: 'blue', warning: 'orange', error: 'red', critical: 'magenta' }
const STATUS_COLORS = { pending: 'gold', approved: 'green', rejected: 'red', done: 'blue' }

function StatCard({ title, value, icon, color = '#1677ff', extra, onClick }) {
  return (
    <Card hoverable={!!onClick} onClick={onClick}>
      <Statistic
        title={title} value={value ?? '-'}
        prefix={React.cloneElement(icon, { style: { color } })}
      />
      {extra && <div style={{ marginTop: 8 }}><Text type="secondary">{extra}</Text></div>}
    </Card>
  )
}

export default function Dashboard() {
  const [data, setData] = useState(null)
  const nav = useNavigate()

  async function load() {
    const r = await get('/dashboard/summary')
    setData(r || {})
  }
  useEffect(() => {
    load()
    const t = setInterval(load, 20000)
    return () => clearInterval(t)
  }, [])

  if (!data) return <Card loading />

  return (
    <div>
      <Card style={{ marginBottom: 16 }}>
        <Space style={{ width: '100%', justifyContent: 'space-between' }}>
          <Space direction="vertical" size={0}>
            <Title level={4} style={{ margin: 0 }}>仪表盘</Title>
            <Text type="secondary">平台资源、监控与工单总览</Text>
          </Space>
          <Button onClick={load}>刷新</Button>
        </Space>
      </Card>

      <Row gutter={[16, 16]}>
        <Col span={6}>
          <StatCard
            title="服务器总数" value={data.server_total}
            icon={<CloudServerOutlined />} color="#1677ff"
            extra={`Agent 已装 ${data.agent_installed} 台`}
            onClick={() => nav('/assets')}
          />
        </Col>
        <Col span={6}>
          <StatCard
            title="数据库实例" value={data.db_total}
            icon={<DatabaseOutlined />} color="#722ed1"
            onClick={() => nav('/assets')}
          />
        </Col>
        <Col span={6}>
          <StatCard
            title="Kubernetes 集群" value={data.cluster_total}
            icon={<ClusterOutlined />} color="#13c2c2"
            onClick={() => nav('/clusters')}
          />
        </Col>
        <Col span={6}>
          <StatCard
            title="数据源（监控/日志）"
            value={`${data.monitor_sources} / ${data.log_sources}`}
            icon={<CloudUploadOutlined />} color="#fa8c16"
            onClick={() => nav('/datasources')}
          />
        </Col>

        <Col span={6}>
          <StatCard
            title="Firing 告警" value={data.firing_alerts}
            icon={<AlertOutlined />} color="#f5222d"
            onClick={() => nav('/monitoring/alerts')}
          />
        </Col>
        <Col span={6}>
          <StatCard
            title="待审批工单" value={data.pending_tickets}
            icon={<FileDoneOutlined />} color="#faad14"
            onClick={() => nav('/request')}
          />
        </Col>
        <Col span={6}>
          <Card>
            <Statistic title="平均 CPU" value={data.avg_cpu ?? '-'} suffix="%"
              prefix={<LineChartOutlined style={{ color: '#52c41a' }} />}
              valueStyle={{ color: data.avg_cpu > 60 ? '#faad14' : '#52c41a' }}
              onClick={() => nav('/monitoring/overview')}
            />
          </Card>
        </Col>
        <Col span={6}>
          <Card>
            <Statistic title="平均内存" value={data.avg_memory ?? '-'} suffix="%"
              prefix={<LineChartOutlined style={{ color: '#1890ff' }} />}
              onClick={() => nav('/monitoring/overview')}
            />
          </Card>
        </Col>
      </Row>

      <Row gutter={16} style={{ marginTop: 16 }}>
        <Col span={12}>
          <Card title={<><AlertOutlined /> 最近告警</>} extra={<a onClick={() => nav('/monitoring/alerts')}>查看全部</a>}>
            {data.recent_alerts?.length ? (
              <List size="small" dataSource={data.recent_alerts} renderItem={a => (
                <List.Item>
                  <Space>
                    <Tag color={LEVEL_COLORS[a.level]}>{a.level}</Tag>
                    <Text>{a.title}</Text>
                  </Space>
                  <Text type="secondary">{a.host_name} · {a.fired_at}</Text>
                </List.Item>
              )} />
            ) : <Text type="secondary">暂无告警</Text>}
          </Card>
        </Col>
        <Col span={12}>
          <Card title={<><FileTextOutlined /> 最近工单</>} extra={<a onClick={() => nav('/request')}>查看全部</a>}>
            {data.recent_tickets?.length ? (
              <List size="small" dataSource={data.recent_tickets} renderItem={t => (
                <List.Item>
                  <Space>
                    <Tag color={STATUS_COLORS[t.status]}>{t.status}</Tag>
                    <Text>{t.title}</Text>
                  </Space>
                  <Text type="secondary">{t.applicant} · {t.created_at}</Text>
                </List.Item>
              )} />
            ) : <Text type="secondary">暂无工单</Text>}
          </Card>
        </Col>
      </Row>
    </div>
  )
}