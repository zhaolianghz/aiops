import React, { useEffect, useState } from 'react'
import { Card, Table, Tag, Button, Space, Input, Modal, Form, Select, InputNumber, Switch, message } from 'antd'
import { PlusOutlined, DeleteOutlined, ThunderboltOutlined } from '@ant-design/icons'
import { get, post, del, patch } from '../api'

export default function LogAlerts() {
  const [data, setData] = useState([])
  const [sources, setSources] = useState([])
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()
  const [loading, setLoading] = useState(false)

  async function load() {
    setLoading(true)
    try {
      const [rs, ss] = await Promise.all([get('/logs/alerts'), get('/logs/sources')])
      setData(rs || [])
      setSources(ss || [])
    } catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [])

  async function onCreate() {
    const v = await form.validateFields()
    await post('/logs/alerts', v)
    message.success('已创建')
    setOpen(false); form.resetFields(); load()
  }

  async function onEval(r) {
    try {
      const res = await post(`/logs/alerts/${r.id}/evaluate`, {})
      message.info(`匹配 ${res.matched} 条 / 阈值 ${res.threshold} → ${res.fired ? '触发' : '未触发'}`)
      load()
    } catch (e) { message.error(e.message) }
  }

  async function onToggle(r) {
    await patch(`/logs/alerts/${r.id}`, { enabled: !r.enabled })
    load()
  }

  return (
    <Card title="日志告警" extra={
      <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建规则</Button>
    }>
      <Table rowKey="id" loading={loading} dataSource={data} pagination={{ pageSize: 15 }}
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '类型', dataIndex: 'source_type', width: 110, render: v => <Tag color={v === 'loki' ? 'orange' : 'green'}>{v}</Tag> },
          { title: '查询', dataIndex: 'query', render: v => <code style={{ whiteSpace: 'pre-wrap', wordBreak: 'break-all' }}>{v}</code> },
          { title: '阈值', dataIndex: 'threshold', width: 80 },
          { title: '窗口', dataIndex: 'window', width: 80 },
          { title: '级别', dataIndex: 'level', width: 100, render: v => <Tag color={v === 'critical' ? 'red' : v === 'error' ? 'volcano' : 'orange'}>{v}</Tag> },
          { title: '启用', dataIndex: 'enabled', width: 80, render: (v, r) => <Switch checked={v} onChange={() => onToggle(r)} /> },
          { title: '最近触发', dataIndex: 'last_fire', width: 170, render: v => v ? new Date(v).toLocaleString() : '-' },
          {
            title: '操作', width: 160, render: (_, r) => (
              <Space>
                <Button size="small" icon={<ThunderboltOutlined />} onClick={() => onEval(r)}>评估</Button>
                <Button size="small" danger icon={<DeleteOutlined />} onClick={async () => { await del('/logs/alerts/' + r.id); load() }} />
              </Space>
            ),
          },
        ]} />
      <Modal title="新建日志告警规则" open={open} onCancel={() => setOpen(false)} onOk={onCreate} okText="保存" width={560}>
        <Form form={form} layout="vertical" initialValues={{ window: '5m', level: 'warning', threshold: 10 }}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="source_id" label="数据源" rules={[{ required: true }]}>
            <Select options={sources.map(s => ({ value: s.id, label: `${s.name} (${s.type})` }))} />
          </Form.Item>
          <Form.Item name="query" label="查询语句" rules={[{ required: true }]}><Input.TextArea rows={3} placeholder="LogQL 或 ES DSL" /></Form.Item>
          <Space>
            <Form.Item name="threshold" label="阈值（条）" rules={[{ required: true }]}><InputNumber min={1} /></Form.Item>
            <Form.Item name="window" label="窗口">
              <Select style={{ width: 120 }} options={[{ value: '5m' }, { value: '15m' }, { value: '1h' }, { value: '24h' }].map(o => ({ ...o, label: o.value }))} />
            </Form.Item>
            <Form.Item name="level" label="级别">
              <Select style={{ width: 140 }} options={[{ value: 'warning', label: 'warning' }, { value: 'error', label: 'error' }, { value: 'critical', label: 'critical' }]} />
            </Form.Item>
          </Space>
        </Form>
      </Modal>
    </Card>
  )
}