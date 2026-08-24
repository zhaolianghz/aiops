import React, { useState, useEffect } from 'react'
import { Card, Row, Col, Statistic, Tabs, Table, Button, Progress, Tag, Space, message, Modal, Input, Form } from 'antd'
import { useNavigate } from 'react-router-dom'
import {
  DatabaseOutlined, WifiOutlined, DisconnectOutlined, InboxOutlined,
  RocketOutlined, ReloadOutlined, FullscreenOutlined, MonitorOutlined,
  LineChartOutlined,
} from '@ant-design/icons'
import { get, post } from '../api'

function StatusTag({ installed, lastHb }) {
  const cutoff = Date.now() - 90 * 1000
  if (!installed) return <Tag color="default">未安装</Tag>
  if (!lastHb || new Date(lastHb).getTime() < cutoff) return <Tag icon={<DisconnectOutlined />} color="red">离线</Tag>
  return <Tag icon={<WifiOutlined />} color="green">在线</Tag>
}

function Bar({ pct }) {
  const color = pct > 80 ? '#ff4d4f' : pct > 60 ? '#faad14' : '#52c41a'
  return (
    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
      <Progress percent={Math.min(pct, 100)} showInfo={false} strokeColor={color} style={{ flex: 1, margin: 0 }} />
      <span style={{ width: 48, textAlign: 'right' }}>{pct.toFixed(1)}%</span>
    </div>
  )
}

export default function MonitorOverview() {
  const [tab, setTab] = useState('agent')
  const [summary, setSummary] = useState(null)
  const [hosts, setHosts] = useState([])
  const [loading, setLoading] = useState(false)
  const [installOpen, setInstallOpen] = useState(false)
  const [installCmd, setInstallCmd] = useState('')
  const [form] = Form.useForm()
  const nav = useNavigate()

  async function fetchAll() {
    setLoading(true)
    try {
      const s = await get('/monitoring/dashboard/summary')
      setSummary(s)
      const params = tab === 'agent' ? '?source=agent' : tab === 'zabbix' ? '?source=zabbix' : '?source=prometheus'
      const list = await get('/monitoring/hosts' + params)
      setHosts(list.agent || list.external || [])
    } catch (e) {
      message.error(e.message)
    } finally {
      setLoading(false)
    }
  }
  useEffect(() => { fetchAll() }, [tab])
  useEffect(() => {
    const t = setInterval(fetchAll, 15000)
    return () => clearInterval(t)
  }, [tab])

  async function onInstall() {
    const vals = await form.validateFields()
    const res = await post('/monitoring/agents/install', vals)
    setInstallCmd(res.command + '\n\n# ' + (res.script_hint || ''))
  }
  async function onRefresh() {
    await post('/monitoring/agents/refresh', {})
    message.success('已刷新')
    fetchAll()
  }

  const cols = [
    { title: '主机名', dataIndex: 'name', sorter: (a, b) => a.name.localeCompare(b.name) },
    { title: 'AGENT 版本', dataIndex: 'agent_version', width: 110 },
    {
      title: '状态', dataIndex: 'status', width: 100, render: (_, r) => (
        <StatusTag installed={r.agent_installed} lastHb={r.last_heartbeat} />
      ),
    },
    { title: 'CPU', dataIndex: 'cpu_usage', sorter: (a, b) => a.cpu_usage - b.cpu_usage, render: v => <Bar pct={v || 0} /> },
    { title: '内存', dataIndex: 'mem_usage', sorter: (a, b) => a.mem_usage - b.mem_usage, render: v => <Bar pct={v || 0} /> },
    { title: '磁盘', dataIndex: 'disk_usage', sorter: (a, b) => a.disk_usage - b.disk_usage, render: v => <Bar pct={v || 0} /> },
    { title: '区域', dataIndex: 'region' },
    { title: 'IP', dataIndex: 'private_ip' },
    { title: '操作', width: 80, render: (_, r) => <a onClick={() => nav('/monitoring/host/' + r.id)}>图表</a> },
  ]

  return (
    <div>
      <Card style={{ marginBottom: 16 }} bodyStyle={{ paddingBottom: 8 }}>
        <Space style={{ width: '100%', justifyContent: 'space-between' }}>
          <Space><MonitorOutlined style={{ fontSize: 20 }} /><span style={{ fontSize: 18, fontWeight: 600 }}>监控大屏</span>
            <span style={{ color: '#8c8c8c' }}>Agent 主机、Zabbix 与 Prometheus 统一监控</span>
          </Space>
          <Button icon={<FullscreenOutlined />} type="text" />
        </Space>
      </Card>

      <Row gutter={16} style={{ marginBottom: 16 }}>
        <Col span={4}><Card><Statistic title="主机总数" value={summary?.total_hosts ?? '-'} prefix={<DatabaseOutlined />} /></Card></Col>
        <Col span={4}><Card><Statistic title="在线" value={summary?.online_hosts ?? '-'} valueStyle={{ color: '#52c41a' }} prefix={<WifiOutlined />} /></Card></Col>
        <Col span={4}><Card><Statistic title="离线" value={summary?.offline_hosts ?? '-'} valueStyle={{ color: '#ff4d4f' }} prefix={<DisconnectOutlined />} /></Card></Col>
        <Col span={4}><Card><Statistic title="未安装" value={summary?.uninstalled ?? '-'} prefix={<InboxOutlined />} /></Card></Col>
        <Col span={4}><Card><Statistic title="平均 CPU" value={summary?.avg_cpu ?? '-'} suffix="%" prefix={<LineChartOutlined />} /></Card></Col>
        <Col span={4}><Card><Statistic title="平均内存" value={summary?.avg_memory ?? '-'} suffix="%" /></Card></Col>
      </Row>

      <Card>
        <Tabs activeKey={tab} onChange={setTab} tabBarExtraContent={
          <Space>
            <Button icon={<RocketOutlined />} type="primary" onClick={() => setInstallOpen(true)}>安装 Agent</Button>
            <Button icon={<ReloadOutlined />} onClick={onRefresh}>刷新</Button>
          </Space>
        } items={[
          { key: 'agent', label: 'Agent 主机' },
          { key: 'zabbix', label: 'Zabbix' },
          { key: 'prometheus', label: 'Prometheus' },
        ]} />

        {tab === 'agent' ? (
          <Table rowKey="id" loading={loading} columns={cols} dataSource={hosts} pagination={{ pageSize: 20 }} />
        ) : tab === 'zabbix' ? (
          <Table rowKey={(r) => r.id || r.name} loading={loading}
            columns={[
              { title: '主机', dataIndex: 'name' },
              { title: '主机 ID', dataIndex: 'id' },
              { title: '状态', dataIndex: 'status', render: v => <Tag color={v === 'enabled' ? 'green' : 'default'}>{v}</Tag> },
              { title: '来源', dataIndex: 'source' },
            ]}
            dataSource={hosts} pagination={{ pageSize: 20 }} />
        ) : (
          <Table rowKey={(r) => r.instance || r.scrape_url} loading={loading}
            columns={[
              { title: '实例', dataIndex: 'instance' },
              { title: 'Job', dataIndex: 'job' },
              { title: '健康', dataIndex: 'health', render: v => <Tag color={v === 'up' ? 'green' : 'red'}>{v}</Tag> },
              { title: '最近抓取', dataIndex: 'last_scrape' },
            ]}
            dataSource={hosts} pagination={{ pageSize: 20 }} />
        )}
      </Card>

      <Modal title="安装 Agent" open={installOpen} onCancel={() => setInstallOpen(false)} footer={null} width={720}>
        <Form form={form} layout="vertical" onFinish={onInstall} initialValues={{ os: 'linux' }}>
          <Form.Item name="os" label="操作系统">
            <Input placeholder="linux / darwin / windows" />
          </Form.Item>
          <Form.Item>
            <Button type="primary" htmlType="submit">生成命令</Button>
          </Form.Item>
        </Form>
        {installCmd && <pre style={{ background: '#f5f5f5', padding: 12, borderRadius: 4, overflow: 'auto' }}>{installCmd}</pre>}
      </Modal>
    </div>
  )
}